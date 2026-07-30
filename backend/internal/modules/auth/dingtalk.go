package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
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
}

// NewDingTalkClient 创建客户端。
func NewDingTalkClient(appKey, appSecret, corpID, redirect string) *DingTalkClient {
	return &DingTalkClient{
		AppKey:    appKey,
		AppSecret: appSecret,
		CorpID:    corpID,
		Redirect:  redirect,
		HTTP:      &http.Client{Timeout: 10 * time.Second},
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
	ErrCode  int    `json:"errcode"`
	ErrMsg   string `json:"errmsg"`
	Nick     string `json:"nick"`
	UnionID  string `json:"unionid"`
	OpenID   string `json:"openid"`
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
	token, err := c.fetchAccessToken(ctx)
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

// fetchAccessToken 获取企业内部应用的 access_token。
//
// 直接复用 c.HTTP，但需要再为内部接口加 token；简化起见，每次调用 getbymobile
// 都会拉取一次 access_token，并由调用方决定是否加缓存。
func (c *DingTalkClient) fetchAccessToken(ctx context.Context) (string, error) {
	q := url.Values{}
	q.Set("appkey", c.AppKey)
	q.Set("appsecret", c.AppSecret)
	endpoint := "https://oapi.dingtalk.com/gettoken?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("dingtalk request: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	var out AccessTokenInternalResp
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("decode dingtalk response: %w (raw=%s)", err, string(raw))
	}
	if out.ErrCode != 0 {
		return "", fmt.Errorf("dingtalk token error %d: %s", out.ErrCode, out.ErrMsg)
	}
	if out.AccessToken == "" {
		return "", fmt.Errorf("empty access_token: %s", string(raw))
	}
	return out.AccessToken, nil
}
