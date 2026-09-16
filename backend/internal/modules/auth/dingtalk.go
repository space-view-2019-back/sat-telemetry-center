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

// DingTalkClient 钉钉 OAuth2.0 客户端。
//
// 钉钉扫码登录（OAuth2.0 标准流程，参考
// https://help.dingtalk.io/zh/open/development/obtain-identity-credentials）：
//  1. 浏览器跳转到 https://login.dingtalk.com/oauth2/auth?client_id=AppKey&scope=openid&prompt=consent&...
//     用户扫码确认 → 302 回调 redirect_uri，携带 ?authCode=...&state=...
//  2. 后端用 AppKey/AppSecret 调 https://api.dingtalk.com/v1.0/oauth2/userAccessToken
//     换取 accessToken / unionId / openId；再调 /v1.0/contact/users/me 补 nick。
//
// 注意：钉钉 OAuth2.0 标准登录流程统一走 api.dingtalk.com；
// 老的 api.dingtalk.io 域名当前会无差别返回 "Secret 错误"（实测），
// 即使 AppKey/AppSecret 完全正确也不能用。所有 v1.0/oauth2/* 接口必须用 .com。
//
// AppKey 是钉钉开放平台对「应用」的标识，CorpID 是「企业」的标识；
// OAuth2.0 登录只用到 AppKey/AppSecret。
type DingTalkClient struct {
	AppKey    string // 原 appid，开放平台应用 key
	AppSecret string // 应用 secret
	CorpID    string // 企业 corpId
	Redirect  string // 扫码回调地址
	// RootDeptID 企业根部门 ID。钉钉 v2 没有接口能一次拿全部门树，
	// 必须客户端 BFS，且需要知道从哪个父部门开始遍历。
	// 留空时 fallback 到 1（多数自建应用根部门确实是 1）。
	RootDeptID int64
	HTTP       *http.Client

	mu           sync.Mutex
	cachedToken  string
	cachedExpire time.Time
}

// NewDingTalkClient 创建客户端。
func NewDingTalkClient(appKey, appSecret, corpID, redirect string) *DingTalkClient {
	return &DingTalkClient{
		AppKey:     appKey,
		AppSecret:  appSecret,
		CorpID:     corpID,
		Redirect:   redirect,
		RootDeptID: 1,
		HTTP:       &http.Client{Timeout: 30 * time.Second},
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

// UserInfoResp 钉钉新 OAuth2.0 流程返回的用户信息。
//
// 钉钉官方 OAuth2.0 登录标准流程（参考
// https://help.dingtalk.io/zh/open/development/obtain-identity-credentials）：
//  1. 前端跳转到 https://login.dingtalk.com/oauth2/auth?client_id=...&response_type=code&scope=openid&prompt=consent&...
//     用户扫码确认 → 302 回调 redirect_uri，携带 ?authCode=...&state=...
//  2. 后端用 authCode 调 https://api.dingtalk.com/v1.0/oauth2/userAccessToken
//     换取 accessToken / refreshToken / unionId / openId 等。
//  3. 用 accessToken + accessKey 调 https://api.dingtalk.com/v1.0/contact/users/me
//     获取 nick / avatar / mobile 等详情。
type UserInfoResp struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	Nick    string `json:"nick"`
	UnionID string `json:"unionid"`
	OpenID  string `json:"openid"`
	// Mobile 来自 /v1.0/contact/users/me；可能为空（用户未授权或未设置手机号）。
	// 用于钉钉登录时按手机号匹配本地用户，避免重复创建。
	Mobile string `json:"mobile"`
}

// AccessTokenOAuthResp /v1.0/oauth2/userAccessToken 响应。
type AccessTokenOAuthResp struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	ExpireIn     int    `json:"expireIn"`
	Scope        string `json:"scope"`
	CorpId       string `json:"corpId"`
	UnionId      string `json:"unionId"`
	OpenId       string `json:"openId"`
	Nick         string `json:"nick"`
}

// UserMeResp /v1.0/contact/users/me 响应。
type UserMeResp struct {
	Nick       string  `json:"nick"`
	UnionId    string  `json:"unionId"`
	OpenId     string  `json:"openId"`
	Mobile     string  `json:"mobile"`
	Email      string  `json:"email"`
	Avatar     string  `json:"avatar"`
	DeptIdList []int64 `json:"deptIdList"`
	Admin      bool    `json:"admin"`
	Active     bool    `json:"active"`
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
//
// 钉钉 topapi/v2/department/listsub 返回的子部门结构（实测）：
//   - dept_id      部门 ID
//   - name         部门名称
//   - parent_id    父部门 ID（注意是 parent_id 不是 parentid）
//   - order        排序
//   - ext          扩展信息（含 faceCount 字段）
//   - auto_add_user
//   - create_dept_group
type DepartmentListResp struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	Result  []struct {
		DeptID          int64  `json:"dept_id"`
		Name            string `json:"name"`
		ParentID        int64  `json:"parent_id"`
		Order           int    `json:"order"`
		AutoAddUser     bool   `json:"auto_add_user"`
		CreateDeptGroup bool   `json:"create_dept_group"`
		Ext             string `json:"ext"`
	} `json:"result"`
}

// UserListResp 部门用户列表响应。
//
// 钉钉 topapi/v2/user/list 返回结构：
//
//	errcode / errmsg / result.page_list（page_list 含 list + has_more + next_cursor）
type UserListResp struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	Result  struct {
		HasMore    bool `json:"has_more"`
		NextCursor int  `json:"next_cursor"`
		List       []struct {
			UserID     string  `json:"userid"`
			Name       string  `json:"name"`
			Mobile     string  `json:"mobile"`
			Avatar     string  `json:"avatar"`
			DeptIDList []int64 `json:"dept_id_list"`
			DeptIDs    []int64 `json:"dept_ids"`
			Admin      bool    `json:"admin"`
			Active     bool    `json:"active"`
			Email      string  `json:"email"`
			OrgEmail   string  `json:"org_email"`
			HiredDate  int64   `json:"hired_date"`
			JobNumber  string  `json:"job_number"`
			Position   string  `json:"position"`
			Tel        string  `json:"tel"`
			WorkPlace  string  `json:"work_place"`
		} `json:"list"`
	} `json:"result"`
}

// UserDetailResp 钉钉用户详情响应。
type UserDetailResp struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
	Result  struct {
		UserID     string  `json:"userid"`
		Name       string  `json:"name"`
		Mobile     string  `json:"mobile"`
		Avatar     string  `json:"avatar"`
		DeptIDList []int64 `json:"dept_id_list"`
	} `json:"result"`
}

// BuildAuthorizeURL 生成扫码登录授权页 URL（前端跳转用）。
//
// 官方 OAuth2.0 扫码登录端点（企业内部应用）：
//
//	https://login.dingtalk.com/oauth2/auth?...
//
// 参数（参考 https://help.dingtalk.io/zh/open/development/obtain-identity-credentials）：
//   - client_id   应用 AppKey（企业内部应用）
//   - response_type  固定 "code"
//   - scope       "openid"（仅拿用户标识）或 "openid corpid"（同时拿 corpId）
//   - prompt      "consent" 强制进入授权确认页
//   - state       防 CSRF，回调时原样返回
//   - redirect_uri   回调地址（必须与钉钉后台配置的域名一致）
//
// 若 redirectOverride 非空，使用该值作为本次跳转的 redirect_uri（用于内嵌
// 二维码场景：让钉钉 302 回到后端中转页，再由中转页换 token）。否则使用
// 客户端配置的 Redirect（默认前端的 /auth/dingtalk/callback）。
func (c *DingTalkClient) BuildAuthorizeURL(state string, redirectOverride ...string) string {
	q := url.Values{}
	q.Set("client_id", c.AppKey)
	q.Set("response_type", "code")
	q.Set("scope", "openid")
	q.Set("prompt", "consent")
	q.Set("state", state)
	redirect := c.Redirect
	if len(redirectOverride) > 0 && redirectOverride[0] != "" {
		redirect = redirectOverride[0]
	}
	if redirect != "" {
		q.Set("redirect_uri", redirect)
	}
	return "https://login.dingtalk.com/oauth2/auth?" + q.Encode()
}

// FetchUserAccessToken 通过 authCode 走完整 OAuth2.0 流程，返回 unionid / nick。
//
// 钉钉官方 OAuth2.0 流程（参考
// https://help.dingtalk.io/zh/open/development/obtain-identity-credentials）：
//  1. POST https://api.dingtalk.com/v1.0/oauth2/userAccessToken
//     Body: {clientId, clientSecret, code, grantType:"authorization_code"}
//     拿 accessToken / unionId / openId。
//  2. GET https://api.dingtalk.com/v1.0/contact/users/me
//     Header: x-acs-dingtalk-access-token + x-acs-dingtalk-access-key
//     拿 nick / avatar 等详情。
//
// 第 2 步失败时不致命，nick 降级为空，unionId/openId 仍以第 1 步为准。
func (c *DingTalkClient) FetchUserAccessToken(ctx context.Context, authCode string) (*UserInfoResp, error) {
	if c.AppKey == "" || c.AppSecret == "" {
		return nil, ErrDingTalkNotConfigured
	}
	// 第 1 步：换 accessToken
	tokenBody, _ := json.Marshal(map[string]any{
		"clientId":     c.AppKey,
		"clientSecret": c.AppSecret,
		"code":         authCode,
		"grantType":    "authorization_code",
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.dingtalk.com/v1.0/oauth2/userAccessToken",
		strings.NewReader(string(tokenBody)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("dingtalk userAccessToken: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var tk AccessTokenOAuthResp
	if err := json.Unmarshal(raw, &tk); err != nil {
		return nil, fmt.Errorf("decode userAccessToken: %w (raw=%s)", err, string(raw))
	}
	if tk.AccessToken == "" {
		return nil, fmt.Errorf("dingtalk userAccessToken failed (raw=%s)", string(raw))
	}

	out := &UserInfoResp{
		Nick:    tk.Nick,
		UnionID: tk.UnionId,
		OpenID:  tk.OpenId,
	}

	// 第 2 步：取用户详情（失败不致命）
	meReq, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://api.dingtalk.com/v1.0/contact/users/me", nil)
	if err == nil {
		meReq.Header.Set("x-acs-dingtalk-access-token", tk.AccessToken)
		meReq.Header.Set("x-acs-dingtalk-access-key", c.AppKey)
		if meResp, err := c.HTTP.Do(meReq); err == nil {
			defer meResp.Body.Close()
			meRaw, _ := io.ReadAll(meResp.Body)
			var me UserMeResp
			if json.Unmarshal(meRaw, &me) == nil {
				if out.UnionID == "" {
					out.UnionID = me.UnionId
				}
				if out.OpenID == "" {
					out.OpenID = me.OpenId
				}
				if out.Nick == "" {
					out.Nick = me.Nick
				}
				// mobile 通常在 users/me 返回；userAccessToken 响应里不返回 mobile。
				if out.Mobile == "" {
					out.Mobile = me.Mobile
				}
			}
		}
	}

	if out.UnionID == "" {
		return nil, fmt.Errorf("dingtalk empty unionid (raw token resp=%s)", string(raw))
	}
	return out, nil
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

// ListAllDepartments 客户端 BFS 拉取企业全部部门。
//
// 钉钉 v2 部门接口（listsub / listsub_ids / department/list）均只返回「当前部门
// 的下一级」子部门，没有任何接口能一次拿全整棵树，必须客户端递归遍历。
//
// 关键前提：必须知道从哪个 dept_id 开始 BFS。不同企业根部门 ID 不一定为 1，
// 需要通过配置显式传入（auth.dingtalk.root_dept_id）；缺省 fallback 到 1。
//
// 实现：
//   - 用 visited 集合去重（按 ding_dept_id）；
//   - 用 queue 做 BFS，从 RootDeptID 开始，依次拉取每个部门的子部门；
//   - 每个部门只入 out 一次；
//   - 根部门自身不进入 out（只作为遍历起点）。
func (c *DingTalkClient) ListAllDepartments(ctx context.Context) ([]DingDept, error) {
	if c.AppKey == "" || c.AppSecret == "" {
		return nil, ErrDingTalkNotConfigured
	}
	root := c.RootDeptID
	if root <= 0 {
		root = 1
	}
	// expanded 用来跳过「已尝试拉取过子部门」的父亲，避免重复请求 / 死循环。
	// 子部门 ID 自身只有在「被加进 out 之后」才允许跳过去重，避免 BFS 在
	// 第一轮就把子部门提前 visited，导致后续无法继续往下遍历。
	expanded := map[int64]bool{}
	out := []DingDept{}
	queue := []int64{root}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		if expanded[pid] {
			continue
		}
		expanded[pid] = true
		subs, err := c.listSubDepartments(ctx, pid)
		if err != nil {
			return nil, err
		}
		for _, d := range subs {
			out = append(out, d)
			if !expanded[d.ID] {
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
		"lang":        "zh_CN",
		"dept_id":     parentID,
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
		"dept_id":              dingDeptID,
		"cursor":               page,
		"size":                 size,
		"contain_access_limit": false,
		"language":             "zh_CN",
	}
	buf, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://oapi.dingtalk.com/topapi/v2/user/list?access_token="+url.QueryEscape(token),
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
	users := make([]DingUser, 0, len(out.Result.List))
	for _, u := range out.Result.List {
		depts := u.DeptIDs
		if len(depts) == 0 {
			depts = u.DeptIDList
		}
		users = append(users, DingUser{
			UserID:  u.UserID,
			Name:    u.Name,
			Mobile:  u.Mobile,
			Avatar:  u.Avatar,
			DeptIDs: depts,
		})
	}
	return users, out.Result.NextCursor, out.Result.HasMore, nil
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
		"userid":   dingUserID,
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
