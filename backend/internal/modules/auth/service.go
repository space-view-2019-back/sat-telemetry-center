package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"sat-telemetry-eval/backend/internal/platform/config"
	"sat-telemetry-eval/backend/internal/platform/redisx"
	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
)

// =============================================================
// DTO
// =============================================================

// PasswordLoginReq 账号密码登录。
type PasswordLoginReq struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	CaptchaID   string `json:"captcha_id"`
	CaptchaCode string `json:"captcha_code"`
}

// DingTalkCallbackReq 钉钉 OAuth2.0 回调。
//
// 新 OAuth2.0 流程（login.dingtalk.com/oauth2/auth）回调 URL 形如
//   {redirect_uri}?authCode=xxx&state=yyy
// 历史 sns_authorize 流程回调是 ?code=xxx；为兼容两种来源同时支持两个字段。
type DingTalkCallbackReq struct {
	Code     string `json:"code"`
	AuthCode string `json:"auth_code,omitempty"`
	State    string `json:"state"`
	// Scene 可选。内嵌二维码流程：中转页拿到 code/state 后，调用本接口
	// 完成登录，同时把 token 写入 Redis（sat:dt:result:<scene>），供
	// 登录页轮询接口读取，避免跨标签页 token 投递竞态。
	Scene string `json:"scene,omitempty"`
}

// LoginResp 登录成功返回。
type LoginResp struct {
	Token string       `json:"token"`
	User  CurrentUser  `json:"user"`
}

// CurrentUser 当前用户。
type CurrentUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	RealName string `json:"real_name,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
	Role     string `json:"role"`
}

// =============================================================
// Service
// =============================================================

// Service 登录业务编排。
type Service struct {
	repo     *Repository
	rdb      *redisx.Client
	captcha  *CaptchaStore
	ding     *DingTalkClient
	blocklist *Blocklist
	jwtCfg   config.JWTConfig
	guestCfg config.GuestConfig
	db       *sqlx.DB
}

// NewService 构造 Service。
func NewService(
	repo *Repository,
	db *sqlx.DB,
	rdb *redisx.Client,
	captcha *CaptchaStore,
	ding *DingTalkClient,
	blocklist *Blocklist,
	jwtCfg config.JWTConfig,
	guestCfg config.GuestConfig,
) *Service {
	return &Service{
		repo: repo, db: db, rdb: rdb,
		captcha: captcha, ding: ding,
		blocklist: blocklist,
		jwtCfg:    jwtCfg, guestCfg: guestCfg,
	}
}

// =============================================================
// 公共：发 token、写登录日志
// =============================================================

func (s *Service) issueAndLog(ctx context.Context, u *UserAuthRow, loginType, ip, ua string) (*LoginResp, error) {
	token, _, err := IssueToken(
		s.jwtCfg.Secret, s.jwtCfg.Issuer,
		strconv.FormatInt(u.ID, 10), u.Role, u.TokenVersion,
		time.Duration(s.jwtCfg.ExpireIn)*time.Minute,
	)
	if err != nil {
		return nil, err
	}
	_ = s.repo.UpdateLastLogin(ctx, u.ID, ip)
	_ = s.repo.InsertLoginLog(ctx, &LoginLog{
		UserID:    &u.ID,
		Username:  u.Username,
		LoginType: loginType,
		Status:    1,
		IP:        ip,
		UserAgent: ua,
	})
	return &LoginResp{
		Token: token,
		User: CurrentUser{
			ID:       u.ID,
			Username: u.Username,
			RealName: u.RealName,
			Avatar:   u.Avatar,
			Role:     u.Role,
		},
	}, nil
}

func (s *Service) writeFailLog(ctx context.Context, username, loginType, ip, ua, reason string) {
	_ = s.repo.InsertLoginLog(ctx, &LoginLog{
		Username:   username,
		LoginType:  loginType,
		Status:     0,
		FailReason: truncate(reason, 120),
		IP:         ip,
		UserAgent:  ua,
	})
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// =============================================================
// 登录：账号密码
// =============================================================

// LoginByPassword 账号密码登录（含验证码）。
func (s *Service) LoginByPassword(ctx context.Context, req PasswordLoginReq, ip, ua string) (*LoginResp, error) {
	if req.Username == "" || req.Password == "" {
		return nil, apperrors.New(apperrors.CodeInvalidArgument, "用户名或密码不能为空")
	}
	// 1. 图形验证码
	if s.captcha != nil {
		if err := s.captcha.Verify(ctx, req.CaptchaID, req.CaptchaCode); err != nil {
			s.writeFailLog(ctx, req.Username, LoginTypePassword, ip, ua, err.Error())
			return nil, apperrors.Wrap(apperrors.CodeUnauthorized, "图形验证码错误", err)
		}
	}
	// 2. 查询用户
	u, err := s.repo.FindByUsername(ctx, req.Username)
	if err != nil {
		var appErr *apperrors.AppError
		if errors.As(err, &appErr) && appErr.Code == apperrors.CodeNotFound {
			s.writeFailLog(ctx, req.Username, LoginTypePassword, ip, ua, "user not found")
			return nil, apperrors.New(apperrors.CodeUnauthorized, "用户名或密码错误")
		}
		return nil, err
	}
	// 3. 状态
	if u.Status != 1 {
		s.writeFailLog(ctx, req.Username, LoginTypePassword, ip, ua, "user disabled")
		return nil, apperrors.New(apperrors.CodeForbidden, "账号已被禁用")
	}
	// 4. 密码
	if !CheckPassword(u.PasswordHash, req.Password) {
		s.writeFailLog(ctx, req.Username, LoginTypePassword, ip, ua, "password mismatch")
		return nil, apperrors.New(apperrors.CodeUnauthorized, "用户名或密码错误")
	}
	return s.issueAndLog(ctx, u, LoginTypePassword, ip, ua)
}

// =============================================================
// 登录：游客
// =============================================================

// LoginAsGuest 游客登录：从 guest_1..guest_poolSize 中分配。
func (s *Service) LoginAsGuest(ctx context.Context, ip, ua string) (*LoginResp, error) {
	if s.guestCfg.PoolSize <= 0 {
		return nil, apperrors.New(apperrors.CodeInternal, "游客池未配置")
	}
	slot, userID, _, err := s.repo.PickGuestSlot(ctx, s.guestCfg.PoolSize, s.guestCfg.LeaseHours, ip, ua)
	if err != nil {
		if errors.Is(err, ErrGuestPoolFull) {
			return nil, apperrors.New(apperrors.CodeConflict, "游客池已满")
		}
		return nil, err
	}
	u, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u.Status != 1 {
		return nil, apperrors.New(apperrors.CodeForbidden, "游客账号不可用")
	}
	resp, err := s.issueAndLog(ctx, u, LoginTypeGuest, ip, ua)
	if err != nil {
		return nil, err
	}
	// username 直接用 guest_<slot> 便于前端展示
	resp.User.Username = fmt.Sprintf("guest_%d", slot)
	return resp, nil
}

// =============================================================
// 登录：钉钉
// =============================================================

// DingTalkURLResp 授权 URL。
type DingTalkURLResp struct {
	URL   string `json:"url"`
	State string `json:"state"`
}

// DingTalkQRCodeResp 内嵌二维码场景信息。
type DingTalkQRCodeResp struct {
	// Scene 一次性场景 ID（UUID），钉钉回调后会通过 Redis 反查。
	Scene string `json:"scene"`
	// QRURL 渲染二维码的内容；前端用 qrcode 库渲染为图片。
	QRURL string `json:"qr_url"`
	// ExpiresIn 场景有效期（秒）。
	ExpiresIn int `json:"expires_in"`
}

// DingTalkPollResp 轮询结果。
//
// 状态机：
//   - pending：等待扫码/确认
//   - success：扫码成功，已登录，Data 为 LoginResp
//   - expired：场景过期
//   - failed：登录失败（钉钉授权失败等），Msg 为错误描述
type DingTalkPollResp struct {
	Status string     `json:"status"`
	Data   *LoginResp `json:"data,omitempty"`
	Msg    string     `json:"msg,omitempty"`
}

const (
	dingTalkSceneTTL    = 5 * time.Minute
	dingTalkResultTTL   = 3 * time.Minute
	dingTalkStateCookie = "sat_dt_state"
)

// DingTalkURL 返回授权跳转链接（保留旧接口，前端直接跳转场景使用）。
func (s *Service) DingTalkURL() (*DingTalkURLResp, error) {
	if s.ding == nil {
		return nil, ErrDingTalkNotConfigured
	}
	state := randomHex(8)
	return &DingTalkURLResp{URL: s.ding.BuildAuthorizeURL(state), State: state}, nil
}

// DingTalkQRCode 生成内嵌二维码场景。
//
// 参数 redirect 是钉钉 302 回来的回调地址（必须是钉钉开放平台已配置的回调域
// 下的某个路径）。默认让 redirect 指向后端的中转接口 `/api/v1/auth/dingtalk/redirect`，
// 并附上 ?scene=<scene> 让中转页能关联到当前扫码会话，把登录结果写 Redis
// 后由登录页 /poll 拉取。
func (s *Service) DingTalkQRCode(ctx context.Context, redirect string) (*DingTalkQRCodeResp, error) {
	if s.ding == nil {
		return nil, ErrDingTalkNotConfigured
	}
	scene := randomHex(16)
	state := randomHex(16)
	if err := s.rdb.Set(ctx, "sat:dt:scene:"+scene, state, dingTalkSceneTTL).Err(); err != nil {
		return nil, err
	}
	if redirect == "" {
		redirect = "/api/v1/auth/dingtalk/redirect"
	}
	// 拼接 scene 到 redirect_uri。redirect_uri 必须由 URL 编码，但 BuildAuthorizeURL
	// 内部会对 redirect_uri 整体做 url.Values 编码，所以这里直接用查询串形式。
	sep := "?"
	if strings.Contains(redirect, "?") {
		sep = "&"
	}
	redirectWithScene := redirect + sep + "scene=" + scene
	url := s.ding.BuildAuthorizeURL(state, redirectWithScene)
	return &DingTalkQRCodeResp{
		Scene:     scene,
		QRURL:     url,
		ExpiresIn: int(dingTalkSceneTTL.Seconds()),
	}, nil
}

// DingTalkPoll 轮询扫码结果。
func (s *Service) DingTalkPoll(ctx context.Context, scene string) (*DingTalkPollResp, error) {
	if scene == "" {
		return nil, apperrors.New(apperrors.CodeInvalidArgument, "scene 必填")
	}
	// 场景过期？
	if _, err := s.rdb.Get(ctx, "sat:dt:scene:"+scene).Result(); err != nil {
		// 已过期 / 不存在
		return &DingTalkPollResp{Status: "expired"}, nil
	}
	raw, err := s.rdb.Get(ctx, "sat:dt:result:"+scene).Result()
	if err != nil {
		// 还没扫
		return &DingTalkPollResp{Status: "pending"}, nil
	}
	if raw == "failed" {
		return &DingTalkPollResp{Status: "failed", Msg: "登录失败"}, nil
	}
	var lr LoginResp
	if err := json.Unmarshal([]byte(raw), &lr); err != nil {
		return &DingTalkPollResp{Status: "failed", Msg: "内部错误"}, nil
	}
	// 清理 scene 和 result，避免重复消费
	_ = s.rdb.Del(ctx, "sat:dt:scene:"+scene).Err()
	_ = s.rdb.Del(ctx, "sat:dt:result:"+scene).Err()
	return &DingTalkPollResp{Status: "success", Data: &lr}, nil
}

// LoginByDingTalk 钉钉 OAuth 回调。
func (s *Service) LoginByDingTalk(ctx context.Context, req DingTalkCallbackReq, ip, ua string) (*LoginResp, error) {
	if s.ding == nil {
		return nil, ErrDingTalkNotConfigured
	}
	if strings.TrimSpace(req.AuthCode) == "" && strings.TrimSpace(req.Code) == "" {
		return nil, apperrors.New(apperrors.CodeInvalidArgument, "auth_code 必填")
	}
	authCode := req.AuthCode
	if authCode == "" {
		authCode = req.Code
	}
	// OAuth2.0 新流程：authCode -> /v1.0/oauth2/userAccessToken 拿 unionid，再 /v1.0/contact/users/me 补 nick。
	info, err := s.ding.FetchUserAccessToken(ctx, authCode)
	if err != nil {
		s.writeFailLog(ctx, "", LoginTypeDingTalk, ip, ua, err.Error())
		// 把钉钉底层错误一并透出，便于定位 AppKey/Secret 错误、authCode 失效等真实原因。
		cause := err.Error()
		if len(cause) > 200 {
			cause = cause[:200]
		}
		return nil, apperrors.New(apperrors.CodeUnauthorized, "钉钉授权失败: "+cause)
	}
	nick := info.Nick
	username := nick
	if username == "" {
		username = "dt-" + info.UnionID[:min(8, len(info.UnionID))]
	}

	// 匹配本地用户优先级：
	//   1. 按 ding_id（之前钉钉登录过，已绑定）
	//   2. 按手机号（钉钉返回的手机号；命中后把 ding_id 绑上，实现"以手机号为主键"的合并）
	//   3. 都没命中 → 全新创建
	// 防止每次钉钉扫码都新建一条 user 行。
	var (
		id         int64
		ver        int64
		role       string
		existingID int64
		bound      bool
		row        *UserAuthRow
	)
	if u, err := s.repo.FindByDingID(ctx, info.UnionID); err != nil {
		return nil, err
	} else if u != nil {
		existingID = u.ID
	}
	if existingID == 0 && info.Mobile != "" {
		if u, err := s.repo.FindByPhone(ctx, info.Mobile); err != nil {
			return nil, err
		} else if u != nil {
			existingID = u.ID
			bound = true // 标记需要把这个用户的 ding_id 绑定到当前 unionid
		}
	}
	if existingID == 0 {
		// 全新用户：保持原有 upsert 行为
		newID, newVer, newRole, err := s.repo.UpsertByDingID(ctx, info.UnionID, username, nick, "")
		if err != nil {
			return nil, err
		}
		id, ver, role = newID, newVer, newRole
	} else {
		// 命中已有用户（按 ding_id 或按手机号）：
		//   - 用现有 ID 签发 token
		//   - 把 unionid 绑到 ding_id（如果之前是按手机号匹配的）
		//   - 同步 nickname / avatar
		// 注意：row 是外层 var 声明的指针，FindByID 之后会被填充。
		// 不要在这里加 `var row ...`，否则会遮蔽外层 row、line 421 之后拿不到。
		row, err = s.repo.FindByID(ctx, existingID)
		if err != nil {
			return nil, err
		}
		id = row.ID
		ver = row.TokenVersion
		role = row.Role
		// 命中已有用户：检查状态，被禁用的不能登录
		if row.Status != 1 {
			s.writeFailLog(ctx, row.Username, LoginTypeDingTalk, ip, ua, "user disabled")
			return nil, apperrors.New(apperrors.CodeForbidden, "账号已被禁用")
		}
		if bound {
			if err := s.repo.UpdateDingInfo(ctx, id, info.UnionID, "", nick); err != nil {
				return nil, err
			}
		}
		// 优先用本地 username（不动），nick 写到 real_name 便于展示
		username = row.Username
	}
	u := &UserAuthRow{
		ID:           id,
		Username:     username,
		RealName:     nick,
		Avatar:       "",
		Role:         role,
		TokenVersion: ver,
		Status:       1,
	}
	// 如果命中已有用户 row（按 ding_id 或手机号），用 row 里的 RealName/Avatar 覆盖
	if existingID != 0 {
		if row != nil {
			u.RealName = row.RealName
			u.Avatar = row.Avatar
		}
	}
	token, _, err := IssueToken(
		s.jwtCfg.Secret, s.jwtCfg.Issuer,
		strconv.FormatInt(u.ID, 10), u.Role, u.TokenVersion,
		time.Duration(s.jwtCfg.ExpireIn)*time.Minute,
	)
	if err != nil {
		return nil, err
	}
	_ = s.repo.UpdateLastLogin(ctx, u.ID, ip)
	_ = s.repo.InsertLoginLog(ctx, &LoginLog{
		UserID:    &u.ID,
		Username:  u.Username,
		LoginType: LoginTypeDingTalk,
		Status:    1,
		IP:        ip,
		UserAgent: ua,
	})
	resp := &LoginResp{
		Token: token,
		User: CurrentUser{
			ID:       u.ID,
			Username: u.Username,
			RealName: u.RealName,
			Avatar:   u.Avatar,
			Role:     u.Role,
		},
	}
	// 内嵌二维码场景：把登录结果写入 Redis（供登录页轮询拉取）。
	if req.Scene != "" {
		if b, err := json.Marshal(resp); err == nil {
			_ = s.rdb.Set(ctx, "sat:dt:result:"+req.Scene, string(b), dingTalkResultTTL).Err()
		}
	}
	return resp, nil
}

// =============================================================
// 验证码
// =============================================================

// IssueCaptcha 生成图形验证码。
func (s *Service) IssueCaptcha(ctx context.Context) (*CaptchaResp, error) {
	if s.captcha == nil {
		return nil, apperrors.New(apperrors.CodeInternal, "验证码服务未启用")
	}
	return s.captcha.Generate(ctx)
}

// =============================================================
// 修改自己的密码
// =============================================================

// ChangeMyPasswordReq 改密请求。
type ChangeMyPasswordReq struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

// ChangeMyPassword 当前登录用户改密。校验旧密码，写 bcrypt + token_version+1。
func (s *Service) ChangeMyPassword(ctx context.Context, userID int64, req ChangeMyPasswordReq) error {
	if len(req.NewPassword) < 6 || len(req.NewPassword) > 50 {
		return apperrors.New(apperrors.CodeInvalidArgument, "新密码长度需在 6-50 位")
	}
	if req.OldPassword == req.NewPassword {
		return apperrors.New(apperrors.CodeInvalidArgument, "新密码不能与旧密码相同")
	}
	u, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if !CheckPassword(u.PasswordHash, req.OldPassword) {
		return ErrPasswordMismatch
	}
	hash, err := HashPassword(req.NewPassword)
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE users SET password_hash = $1, token_version = token_version + 1, updated_at = NOW() WHERE id = $2 AND deleted_at IS NULL`,
		hash, userID); err != nil {
		return err
	}
	return nil
}

// =============================================================
// 当前用户
// =============================================================

// Me 返回当前登录用户信息。
func (s *Service) Me(ctx context.Context, userID int64) (*CurrentUser, error) {
	u, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u.Status != 1 {
		return nil, apperrors.New(apperrors.CodeForbidden, "账号已被禁用")
	}
	return &CurrentUser{
		ID:       u.ID,
		Username: u.Username,
		RealName: u.RealName,
		Avatar:   u.Avatar,
		Role:     u.Role,
	}, nil
}

// =============================================================
// 登录日志查询（用户管理 -> 用户日志）
// =============================================================

// ListLoginLogsReq HTTP 入参。
type ListLoginLogsReq struct {
	Username  string `form:"username"`
	LoginType string `form:"login_type"` // password / dingtalk / guest
	Status    *int   `form:"status"`     // 1 成功 / 0 失败
	From      string `form:"from"`       // RFC3339 或 yyyy-MM-dd
	To        string `form:"to"`
	Page      int    `form:"page"`
	PageSize  int    `form:"page_size"`
}

// LoginLogItem 列表项（已脱敏：user_agent 截断）。
type LoginLogItem struct {
	ID         int64  `json:"id"`
	UserID     *int64 `json:"user_id,omitempty"`
	Username   string `json:"username"`
	LoginType  string `json:"login_type"`
	Status     int    `json:"status"`
	FailReason string `json:"fail_reason,omitempty"`
	IP         string `json:"ip"`
	UserAgent  string `json:"user_agent"`
	LoginAt    string `json:"login_at"`
}

// ListLoginLogsResp 列表响应。
type ListLoginLogsResp struct {
	Total    int64           `json:"total"`
	Page     int             `json:"page"`
	PageSize int             `json:"page_size"`
	List     []LoginLogItem  `json:"list"`
}

// ListLoginLogs 业务编排：参数校验 + 范围限制 + 转换 DTO。
func (s *Service) ListLoginLogs(ctx context.Context, req ListLoginLogsReq) (*ListLoginLogsResp, error) {
	if req.LoginType != "" {
		switch req.LoginType {
		case LoginTypePassword, LoginTypeDingTalk, LoginTypeGuest:
		default:
			return nil, apperrors.New(apperrors.CodeInvalidArgument, "login_type 非法")
		}
	}
	if req.Status != nil && *req.Status != 0 && *req.Status != 1 {
		return nil, apperrors.New(apperrors.CodeInvalidArgument, "status 非法")
	}
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 20
	}
	if req.PageSize > 200 {
		req.PageSize = 200
	}

	from, err := parseFlexibleTime(req.From)
	if err != nil {
		return nil, apperrors.Wrap(apperrors.CodeInvalidArgument, "from 格式错误", err)
	}
	to, err := parseFlexibleTime(req.To)
	if err != nil {
		return nil, apperrors.Wrap(apperrors.CodeInvalidArgument, "to 格式错误", err)
	}
	if !from.IsZero() && !to.IsZero() && to.Before(from) {
		return nil, apperrors.New(apperrors.CodeInvalidArgument, "to 不能早于 from")
	}

	rows, total, err := s.repo.ListLoginLogs(ctx, ListLoginLogsFilter{
		Username:  req.Username,
		LoginType: req.LoginType,
		Status:    req.Status,
		From:      from,
		To:        to,
		Page:      req.Page,
		PageSize:  req.PageSize,
	})
	if err != nil {
		return nil, err
	}

	list := make([]LoginLogItem, 0, len(rows))
	for _, r := range rows {
		list = append(list, LoginLogItem{
			ID:         r.ID,
			UserID:     r.UserID,
			Username:   r.Username,
			LoginType:  r.LoginType,
			Status:     r.Status,
			FailReason: r.FailReason,
			IP:         r.IP,
			UserAgent:  truncate(r.UserAgent, 200),
			LoginAt:    r.LoginAt.UTC().Format(time.RFC3339),
		})
	}
	return &ListLoginLogsResp{
		Total:    total,
		Page:     req.Page,
		PageSize: req.PageSize,
		List:     list,
	}, nil
}

// parseFlexibleTime 支持 RFC3339 与 yyyy-MM-dd；空字符串返回零值。
func parseFlexibleTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation("2006-01-02", s, time.Local); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("unsupported time format: %s", s)
}

// RandomState 生成随机 state。
func RandomState() string { return randomHex(8) }

// helper: sql 错误包装。
func wrapDB(err error) error {
	if err == nil || err == sql.ErrNoRows {
		return err
	}
	return fmt.Errorf("db: %w", err)
}