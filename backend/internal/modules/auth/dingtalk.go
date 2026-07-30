package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// DingTalkClient 钉钉 OAuth 客户端。
//
// 钉钉扫码登录分两步：
//  1. 浏览器跳转到 https://oapi.dingtalk.com/connect/qrconnect?...，用户扫码后回调 `redirect` 携带 `code` 与 `state`。
//  2. 后端用 `appKey`(原 appid) / `appSecret` 调 `sns/getuserinfo_bycode` 换取 `nick` / `unionid`。
//
// AppKey 是钉钉开放平台对「应用」的标识，CorpID 是「企业」的标识；扫码登录需要二者配合：
// 前端用 `appid=AppKey&corp_id=CorpID` 跳转到授权页。
type DingTalkClient struct {
	AppKey    string // 原 appid，开放平台应用 key
	AppSecret string // 应用 secret
	CorpID    string // 企业 corpId
	Redirect  string // 扫码回调地址
	HTTP      *http.Client

	mu           sync.Mutex
	cachedToken  string
	cachedExpire time.Time
}

// NewDingTalkClient 创建客户端。
func NewDingTalkClient(appKey, appSecret, corpID, redirect string) *DingTalkClient {
	return &DingTalkClient{
		AppKey:    appKey,
		AppSecret: appSecret,
		CorpID:    corpID,
		Redirect:  redirect,
		HTTP:      &http.Client{Timeout: 30 * time.Second},
	}
}

// AccessTokenResp 钉钉 access_token 响应。
// 字段命名沿用钉钉返回格式，避免在反序列化时映射出错。
type AccessTokenResp struct {
	ErrCode     int    `json:"errcode"`
	ErrMsg      string `json:"errmsg"`
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

// UserInfoResp 通过 sns/getuserinfo_bycode 拿到的用户信息。
type UserInfoResp struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	Nick    string `json:"nick"`
	UnionID string `json:"unionid"`
	OpenID  string `json:"openid"`
}

// UserByMobileResp 通过 topapi/v2/user/getbymobile 查到的用户。
type UserByMobileResp struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	Result  struct {
		UserID string `json:"userid"`
		// UnionID 可能为空，老版开放平台不一定返回
		UnionID string `json:"unionid"`
		Name    string `json:"name"`
		Avatar  string `json:"avatar"`
		Mobile  string `json:"mobile"`
	} `json:"result"`
}

// AccessTokenInternalResp 调用企业内部 access_token。
type AccessTokenInternalResp struct {
	ErrCode     int    `json:"errcode"`
	ErrMsg      string `json:"errmsg"`
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

// UserMobileInfo 钉钉按手机号查到的精简用户信息（用于回填）。
type UserMobileInfo struct {
	UserID  string
	UnionID string
	Name    string
	Avatar  string
	Mobile  string
}

// DingDept 钉钉部门精简信息。
type DingDept struct {
	ID       int64
	ParentID int64
	Name     string
	Order    int
}

// DingUser 钉钉用户（用于组织架构同步）。
type DingUser struct {
	UserID  string
	Name    string
	Mobile  string
	Avatar  string
	DeptIDs []int64
}

// DepartmentListResp 部门列表响应。
type DepartmentListResp struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	Result  []struct {
		DeptID   int64  `json:"dept_id"`
		Name     string `json:"name"`
		ParentID int64  `json:"parentid"`
		Order    int    `json:"order"`
	} `json:"result"`
}

// UserListResp 部门用户列表响应。
type UserListResp struct {
	ErrCode  int    `json:"errcode"`
	ErrMsg   string `json:"errmsg"`
	HasMore  bool   `json:"has_more"`
	NextPage int    `json:"next_page"`
	Result   []struct {
		UserID string `json:"userid"`
		Name   string `json:"name"`
		Mobile string `json:"mobile"`
		Avatar string `json:"avatar"`
		DeptIDList []int64 `json:"dept_id_list"`
	} `json:"result"`
}

// UserDetailResp 钉钉用户详情响应。
type UserDetailResp struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	Result  struct {
		UserID string `json:"userid"`
		Name   string `json:"name"`
		Mobile string `json:"mobile"`
		Avatar string `json:"avatar"`
		DeptIDList []int64 `json:"dept_id_list"`
	} `json:"result"`
}

// BuildAuthorizeURL 生成扫码登录授权页 URL（前端跳转用）。
//
// 官方格式：https://oapi.dingtalk.com/connect/qrconnect?appid=APPKEY&response_type=code&scope=snsapi_login&state=STATE&redirect_uri=REDIRECT
func (c *DingTalkClient) BuildAuthorizeURL(state string) string {
	q := url.Values{}
	q.Set("appid", c.AppKey)
	q.Set("response_type", "code")
	q.Set("scope", "snsapi_login")
	q.Set("state", state)
	if c.Redirect != "" {
		q.Set("redirect_uri", c.Redirect)
	}
	return "https://oapi.dingtalk.com/connect/qrconnect?" + q.Encode()
}

// FetchUserAccessToken 通过用户授权码换取 unionid / nick。
func (c *DingTalkClient) FetchUserAccessToken(ctx context.Context, code string) (*UserInfoResp, error) {
	form := url.Values{}
	form.Set("appid", c.AppKey)
	form.Set("appsecret", c.AppSecret)
	form.Set("code", code)
	form.Set("grant_type", "authorization_code")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://oapi.dingtalk.com/sns/getuserinfo_bycode", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("dingtalk request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var out UserInfoResp
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("decode dingtalk response: %w (raw=%s)", err, string(body))
	}
	if out.ErrCode != 0 {
		return nil, fmt.Errorf("dingtalk error %d: %s", out.ErrCode, out.ErrMsg)
	}
	if out.UnionID == "" {
		return nil, fmt.Errorf("dingtalk empty unionid: %s", string(body))
	}
	return &out, nil
}

// GetByPhone 按手机号查询钉钉用户（开放平台内部接口）。
//
// 实现方式：先用 AppKey/AppSecret 换企业内部 access_token，再调用
// /topapi/v2/user/getbyunionid（先按手机号查 unionid）或 /topapi/v2/user/getbymobile。
//
// 这里为简化处理直接走 getbymobile；失败返回 ErrDingTalkUserNotFound。
func (c *DingTalkClient) GetByPhone(ctx context.Context, mobile string) (*UserMobileInfo, error) {
	if c.AppKey == "" || c.AppSecret == "" {
		return nil, ErrDingTalkNotConfigured
	}
	token, err := c.getAccessToken(ctx)
	if err != nil {
		return nil, err
	}

	body := map[string]any{"mobile": mobile}
	buf, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://oapi.dingtalk.com/topapi/v2/user/getbymobile?access_token="+url.QueryEscape(token),
		strings.NewReader(string(buf)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("dingtalk request: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var out UserByMobileResp
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode dingtalk response: %w (raw=%s)", err, string(raw))
	}
	if out.ErrCode == 60111 || out.ErrCode == 33012 {
		return nil, ErrDingTalkUserNotFound
	}
	if out.ErrCode != 0 {
		// errcode 40004 也可能是手机号不存在
		if strings.Contains(out.ErrMsg, "不存在") || strings.Contains(strings.ToLower(out.ErrMsg), "not exist") || strings.Contains(strings.ToLower(out.ErrMsg), "not found") {
			return nil, ErrDingTalkUserNotFound
		}
		return nil, fmt.Errorf("dingtalk error %d: %s (raw=%s)", out.ErrCode, out.ErrMsg, string(raw))
	}
	if out.Result.UserID == "" {
		return nil, ErrDingTalkUserNotFound
	}
	return &UserMobileInfo{
		UserID:  out.Result.UserID,
		UnionID: out.Result.UnionID,
		Name:    out.Result.Name,
		Avatar:  out.Result.Avatar,
		Mobile:  out.Result.Mobile,
	}, nil
}

// ListAllDepartments 递归拉取企业全部部门，根 ID 默认 1。
func (c *DingTalkClient) ListAllDepartments(ctx context.Context) ([]DingDept, error) {
	if c.AppKey == "" || c.AppSecret == "" {
		return nil, ErrDingTalkNotConfigured
	}
	visited := map[int64]bool{}
	queue := []int64{1}
	out := []DingDept{}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		if visited[pid] {
			continue
		}
		visited[pid] = true
		subs, err := c.listSubDepartments(ctx, pid)
		if err != nil {
			return nil, err
		}
		for _, d := range subs {
			out = append(out, d)
			if !visited[d.ID] {
				queue = append(queue, d.ID)
			}
		}
	}
	return out, nil
}

func (c *DingTalkClient) listSubDepartments(ctx context.Context, parentID int64) ([]DingDept, error) {
	token, err := c.getAccessToken(ctx)
	if err != nil {
		return nil, err
	}
	body := map[string]any{
		"lang":  "zh_CN",
		"id":    parentID,
		"fetch_child": false,
	}
	buf, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://oapi.dingtalk.com/topapi/v2/department/listsub?access_token="+url.QueryEscape(token),
		strings.NewReader(string(buf)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("dingtalk listsub: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out DepartmentListResp
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode listsub: %w (raw=%s)", err, string(raw))
	}
	if out.ErrCode == 60011 {
		return nil, ErrDingTalkDeptNotFound
	}
	if out.ErrCode == 88 || out.ErrCode == 90018 {
		return nil, ErrDingTalkRateLimited
	}
	if out.ErrCode != 0 {
		return nil, fmt.Errorf("dingtalk listsub error %d: %s", out.ErrCode, out.ErrMsg)
	}
	res := make([]DingDept, 0, len(out.Result))
	for _, d := range out.Result {
		res = append(res, DingDept{
			ID:       d.DeptID,
			ParentID: d.ParentID,
			Name:     d.Name,
			Order:    d.Order,
		})
	}
	return res, nil
}

// ListDeptUsers 拉取某部门下的用户列表，分页。size 上限 100。
func (c *DingTalkClient) ListDeptUsers(ctx context.Context, dingDeptID int64, page, size int) ([]DingUser, int, bool, error) {
	if c.AppKey == "" || c.AppSecret == "" {
		return nil, 0, false, ErrDingTalkNotConfigured
	}
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 100
	}
	token, err := c.getAccessToken(ctx)
	if err != nil {
		return nil, 0, false, err
	}
	body := map[string]any{
		"dept_id": dingDeptID,
		"cursor":  page,
		"size":    size,
		"contain_access_limit": false,
		"language": "zh_CN",
	}
	buf, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://oapi.dingtalk.com/topapi/v2/user/listbypage?access_token="+url.QueryEscape(token),
		strings.NewReader(string(buf)))
	if err != nil {
		return nil, 0, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, 0, false, fmt.Errorf("dingtalk listbypage: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out UserListResp
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, 0, false, fmt.Errorf("decode listbypage: %w (raw=%s)", err, string(raw))
	}
	if out.ErrCode == 88 || out.ErrCode == 90018 {
		return nil, 0, false, ErrDingTalkRateLimited
	}
	if out.ErrCode != 0 {
		return nil, 0, false, fmt.Errorf("dingtalk listbypage error %d: %s", out.ErrCode, out.ErrMsg)
	}
	users := make([]DingUser, 0, len(out.Result))
	for _, u := range out.Result {
		users = append(users, DingUser{
			UserID:  u.UserID,
			Name:    u.Name,
			Mobile:  u.Mobile,
			Avatar:  u.Avatar,
			DeptIDs: u.DeptIDList,
		})
	}
	return users, out.NextPage, out.HasMore, nil
}

// GetUserDetail 通过 userid 获取钉钉用户详情（含手机号）。
func (c *DingTalkClient) GetUserDetail(ctx context.Context, dingUserID string) (*DingUser, error) {
	if c.AppKey == "" || c.AppSecret == "" {
		return nil, ErrDingTalkNotConfigured
	}
	if dingUserID == "" {
		return nil, ErrDingTalkUserNotFound
	}
	token, err := c.getAccessToken(ctx)
	if err != nil {
		return nil, err
	}
	body := map[string]any{
		"userid":  dingUserID,
		"language": "zh_CN",
	}
	buf, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://oapi.dingtalk.com/topapi/v2/user/get?access_token="+url.QueryEscape(token),
		strings.NewReader(string(buf)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("dingtalk user/get: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out UserDetailResp
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode user/get: %w (raw=%s)", err, string(raw))
	}
	if out.ErrCode == 33012 || out.ErrCode == 60111 {
		return nil, ErrDingTalkUserNotFound
	}
	if out.ErrCode == 88 || out.ErrCode == 90018 {
		return nil, ErrDingTalkRateLimited
	}
	if out.ErrCode != 0 {
		return nil, fmt.Errorf("dingtalk user/get error %d: %s", out.ErrCode, out.ErrMsg)
	}
	if out.Result.UserID == "" {
		return nil, ErrDingTalkUserNotFound
	}
	return &DingUser{
		UserID:  out.Result.UserID,
		Name:    out.Result.Name,
		Mobile:  out.Result.Mobile,
		Avatar:  out.Result.Avatar,
		DeptIDs: out.Result.DeptIDList,
	}, nil
}

// fetchAccessToken 拉取 access_token（无缓存）。
func (c *DingTalkClient) fetchAccessToken(ctx context.Context) (string, int, error) {
	q := url.Values{}
	q.Set("appkey", c.AppKey)
	q.Set("appsecret", c.AppSecret)
	endpoint := "https://oapi.dingtalk.com/gettoken?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", 0, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("dingtalk request: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", 0, err
	}
	var out AccessTokenInternalResp
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", 0, fmt.Errorf("decode dingtalk response: %w (raw=%s)", err, string(raw))
	}
	if out.ErrCode != 0 {
		return "", 0, fmt.Errorf("dingtalk token error %d: %s", out.ErrCode, out.ErrMsg)
	}
	if out.AccessToken == "" {
		return "", 0, fmt.Errorf("empty access_token: %s", string(raw))
	}
	return out.AccessToken, out.ExpiresIn, nil
}

// getAccessToken 获取带内存缓存的 access_token，距过期不足 60 秒时主动刷新。
func (c *DingTalkClient) getAccessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cachedToken != "" && time.Until(c.cachedExpire) > 60*time.Second {
		return c.cachedToken, nil
	}
	token, expires, err := c.fetchAccessToken(ctx)
	if err != nil {
		return "", err
	}
	if expires <= 0 {
		expires = 7200
	}
	c.cachedToken = token
	c.cachedExpire = time.Now().Add(time.Duration(expires) * time.Second)
	return token, nil
}

// ResetAccessTokenCache 强制失效 token 缓存（用于测试或主动刷新）。
func (c *DingTalkClient) ResetAccessTokenCache() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cachedToken = ""
	c.cachedExpire = time.Time{}
}

// IsNotFound 判断是否为「资源不存在」类错误。
func IsNotFound(err error) bool {
	return errors.Is(err, ErrDingTalkUserNotFound) || errors.Is(err, ErrDingTalkDeptNotFound)
}
