package auth

import (
	"context"
	"database/sql"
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

// DingTalkCallbackReq 钉钉回调。
type DingTalkCallbackReq struct {
	Code  string `json:"code"`
	State string `json:"state"`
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

// DingTalkURL 返回授权跳转链接。
func (s *Service) DingTalkURL() (*DingTalkURLResp, error) {
	if s.ding == nil {
		return nil, ErrDingTalkNotConfigured
	}
	state := randomHex(8)
	return &DingTalkURLResp{URL: s.ding.BuildAuthorizeURL(state), State: state}, nil
}

// LoginByDingTalk 钉钉 OAuth 回调。
func (s *Service) LoginByDingTalk(ctx context.Context, req DingTalkCallbackReq, ip, ua string) (*LoginResp, error) {
	if s.ding == nil {
		return nil, ErrDingTalkNotConfigured
	}
	if strings.TrimSpace(req.Code) == "" {
		return nil, apperrors.New(apperrors.CodeInvalidArgument, "code 必填")
	}
	info, err := s.ding.FetchUserAccessToken(ctx, req.Code)
	if err != nil {
		s.writeFailLog(ctx, "", LoginTypeDingTalk, ip, ua, err.Error())
		return nil, apperrors.Wrap(apperrors.CodeUnauthorized, "钉钉授权失败", err)
	}
	username := info.Nick
	if username == "" {
		username = "dt-" + info.UnionID[:min(8, len(info.UnionID))]
	}

	id, ver, role, err := s.repo.UpsertByDingID(ctx, info.UnionID, username, info.Nick, "")
	if err != nil {
		return nil, err
	}
	u := &UserAuthRow{
		ID:           id,
		Username:     username,
		Role:         role,
		TokenVersion: ver,
		Status:       1,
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
	return &LoginResp{
		Token: token,
		User: CurrentUser{
			ID:       u.ID,
			Username: u.Username,
			Role:     u.Role,
		},
	}, nil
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

// RandomState 生成随机 state。
func RandomState() string { return randomHex(8) }

// helper: sql 错误包装。
func wrapDB(err error) error {
	if err == nil || err == sql.ErrNoRows {
		return err
	}
	return fmt.Errorf("db: %w", err)
}