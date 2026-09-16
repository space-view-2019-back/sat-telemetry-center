package user

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/jmoiron/sqlx"

	"sat-telemetry-eval/backend/internal/modules/auth"
	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
)

// Service 用户管理业务编排。
type Service struct {
	repo      *Repository
	authRepo  *auth.Repository
	ding      *auth.DingTalkClient
	blocklist *auth.Blocklist
	db        *sqlx.DB
	syncOrg   SyncOrgDelegator
}

// NewService 构造 Service。
func NewService(repo *Repository, authRepo *auth.Repository, ding *auth.DingTalkClient, blk *auth.Blocklist, db *sqlx.DB) *Service {
	return &Service{repo: repo, authRepo: authRepo, ding: ding, blocklist: blk, db: db}
}

// SetSyncOrgDelegator 注入兼容的旧 SyncOrg 入口。
func (s *Service) SetSyncOrgDelegator(d SyncOrgDelegator) {
	s.syncOrg = d
}

// =============================================================
// 校验工具
// =============================================================

var (
	usernameRE = regexp.MustCompile(`^[A-Za-z0-9_.\-]{3,50}$`)
	phoneRE    = regexp.MustCompile(`^1\d{10}$`)
	emailRE    = regexp.MustCompile(`^[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}$`)
)

func validateUsername(s string) error {
	if !usernameRE.MatchString(s) {
		return apperrors.New(apperrors.CodeInvalidArgument, "用户名长度 3-50，且仅含字母数字 _ . -")
	}
	return nil
}

func validatePassword(s string) error {
	if len(s) < 6 || len(s) > 50 {
		return apperrors.New(apperrors.CodeInvalidArgument, "密码长度 6-50")
	}
	return nil
}

func validatePhone(s string) error {
	if s == "" {
		return apperrors.New(apperrors.CodeInvalidArgument, "手机号不能为空")
	}
	if !phoneRE.MatchString(s) {
		return apperrors.New(apperrors.CodeInvalidArgument, "手机号格式不正确")
	}
	return nil
}

func validateEmail(s string) error {
	if s == "" {
		return nil
	}
	if !emailRE.MatchString(s) {
		return apperrors.New(apperrors.CodeInvalidArgument, "邮箱格式不正确")
	}
	return nil
}

func validateStatus(s int) error {
	if s != 0 && s != 1 {
		return apperrors.New(apperrors.CodeInvalidArgument, "参数错误: status 必须为 0 或 1")
	}
	return nil
}

// =============================================================
// 业务
// =============================================================

// Create 创建用户。
func (s *Service) Create(ctx context.Context, req CreateUserReq) (*UserResp, error) {
	if err := validateUsername(req.Username); err != nil {
		return nil, err
	}
	if err := validatePassword(req.Password); err != nil {
		return nil, err
	}
	if err := validatePhone(req.Phone); err != nil {
		return nil, err
	}
	if err := validateEmail(req.Email); err != nil {
		return nil, err
	}
	role := Role(strings.TrimSpace(req.Role))
	if role == "" {
		role = RoleUser
	}
	if role != RoleAdmin && role != RoleUser {
		return nil, apperrors.New(apperrors.CodeInvalidArgument, "角色非法")
	}

	// 唯一性
	if exist, err := s.authRepo.IsUsernameExists(ctx, req.Username, 0); err != nil {
		return nil, err
	} else if exist {
		return nil, apperrors.New(apperrors.CodeConflict, "用户名已存在")
	}
	if exist, err := s.authRepo.IsPhoneExists(ctx, req.Phone, 0); err != nil {
		return nil, err
	} else if exist {
		return nil, apperrors.New(apperrors.CodeConflict, "手机号已被使用")
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}

	u := &User{
		Username:     req.Username,
		PasswordHash: hash,
		Phone:        nullString(req.Phone),
		Email:        nullString(req.Email),
		RealName:     nullString(req.RealName),
		Role:         role,
		Status:       1,
	}

	// 创建后尝试按手机号回查钉钉
	var dingID, avatar string
	if s.ding != nil {
		info, derr := s.ding.GetByPhone(ctx, req.Phone)
		if derr == nil && info != nil {
			dingID = info.UserID
			avatar = info.Avatar
			if dingID != "" {
				u.DingID = nullString(dingID)
			}
			if avatar != "" {
				u.Avatar = nullString(avatar)
			}
			if info.Name != "" && req.RealName == "" {
				u.RealName = nullString(info.Name)
			}
		}
		// 查不到钉钉不影响创建
	}

	id, err := s.repo.Create(ctx, u)
	if err != nil {
		return nil, err
	}

	// 创建成功后回填 ding_id / avatar（如果上面回查成功）
	if dingID != "" || avatar != "" {
		_ = s.authRepo.UpdateDingInfo(ctx, id, dingID, avatar, req.RealName)
	}

	got, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return toResp(got), nil
}

// Get 详情。
func (s *Service) Get(ctx context.Context, id int64) (*UserResp, error) {
	u, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return toResp(u), nil
}

// List 列表。
func (s *Service) List(ctx context.Context, q ListUsersReq) (*PageResp, error) {
	items, total, err := s.repo.List(ctx, q)
	if err != nil {
		return nil, err
	}
	list := make([]UserListItemResp, 0, len(items))
	for _, it := range items {
		list = append(list, toListItem(it))
	}
	return &PageResp{
		Total:    total,
		Page:     maxInt(q.Page, 1),
		PageSize: pageSize(q.PageSize),
		List:     list,
	}, nil
}

// UpdateBasic 更新基础信息。
func (s *Service) UpdateBasic(ctx context.Context, id int64, req UpdateUserReq) error {
	if req.Phone != nil {
		if err := validatePhone(*req.Phone); err != nil {
			return err
		}
		if exist, err := s.authRepo.IsPhoneExists(ctx, *req.Phone, id); err != nil {
			return err
		} else if exist {
			return apperrors.New(apperrors.CodeConflict, "手机号已被使用")
		}
	}
	if req.Email != nil {
		if err := validateEmail(*req.Email); err != nil {
			return err
		}
	}
	if err := s.repo.UpdateBasic(ctx, id, req); err != nil {
		return err
	}
	// 修改手机号后自动同步钉钉
	if req.Phone != nil {
		_, _ = s.SyncDingByPhone(ctx, id, *req.Phone)
	}
	return nil
}

// ChangeStatus 切换状态。
func (s *Service) ChangeStatus(ctx context.Context, id int64, status int) error {
	if err := validateStatus(status); err != nil {
		return err
	}
	old, err := s.repo.UpdateStatus(ctx, id, status)
	if err != nil {
		return err
	}
	if old == status {
		// 状态未变，直接返回
		return nil
	}
	// 禁用时，吊销该用户所有会话（token_version+1）
	if status == 0 {
		if _, err := auth.BumpTokenVersion(ctx, s.db, idToStr(id)); err != nil {
			return err
		}
	}
	return nil
}

// SoftDelete 软删。
func (s *Service) SoftDelete(ctx context.Context, id int64) error {
	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return err
	}
	// 同步吊销该用户的所有会话
	_, _ = auth.BumpTokenVersion(ctx, s.db, idToStr(id))
	return nil
}

// ResetPassword 重置密码。
func (s *Service) ResetPassword(ctx context.Context, id int64, req ResetPasswordReq) error {
	if err := validatePassword(req.NewPassword); err != nil {
		return err
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		return err
	}
	return s.repo.ResetPassword(ctx, id, hash)
}

// SyncDingByUser 按用户当前手机号回查钉钉。
func (s *Service) SyncDingByUser(ctx context.Context, id int64) (*SyncDingResp, error) {
	u, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !u.Phone.Valid || u.Phone.String == "" {
		return nil, apperrors.New(apperrors.CodeInvalidArgument, "用户没有手机号，无法同步钉钉信息")
	}
	return s.SyncDingByPhone(ctx, id, u.Phone.String)
}

// SyncDingByPhone 按指定手机号回查钉钉。
func (s *Service) SyncDingByPhone(ctx context.Context, id int64, phone string) (*SyncDingResp, error) {
	if s.ding == nil {
		return nil, apperrors.New(apperrors.CodeInternal, "钉钉服务未配置")
	}
	if phone == "" {
		return nil, apperrors.New(apperrors.CodeInvalidArgument, "用户没有手机号，无法同步钉钉信息")
	}
	info, err := s.ding.GetByPhone(ctx, phone)
	if err != nil {
		// 未找到 → 清空钉钉绑定
		if errors.Is(err, auth.ErrDingTalkUserNotFound) {
			if e := s.authRepo.ClearDingInfo(ctx, id); e != nil {
				return nil, e
			}
			return &SyncDingResp{Bound: false}, nil
		}
		return nil, err
	}
	if info == nil || info.UserID == "" {
		_ = s.authRepo.ClearDingInfo(ctx, id)
		return &SyncDingResp{Bound: false}, nil
	}

	// getbymobile 接口只返回 userid/unionid/name/mobile，**不含 avatar**。
	// 用拿到的 userid 再调一次 user/get，补全头像字段。
	// 失败/限流时降级：avatar 留空（SQL 用 NULLIF 跳过，不会把已有头像清掉）。
	avatar := info.Avatar
	name := info.Name
	if detail, derr := s.ding.GetUserDetail(ctx, info.UserID); derr == nil && detail != nil {
		if detail.Avatar != "" {
			avatar = detail.Avatar
		}
		if detail.Name != "" {
			name = detail.Name
		}
	} else if derr != nil && !errors.Is(derr, auth.ErrDingTalkRateLimited) {
		// 非限流错误（如网络抖动）记录但不阻断主流程
		_ = derr
	}

	if err := s.authRepo.UpdateDingInfo(ctx, id, info.UserID, avatar, name); err != nil {
		return nil, err
	}
	return &SyncDingResp{Bound: true, DingID: info.UserID, Avatar: avatar}, nil
}

// ChangePhone 修改手机号，自动同步钉钉。
func (s *Service) ChangePhone(ctx context.Context, id int64, req ChangePhoneReq) (*SyncDingResp, error) {
	if err := validatePhone(req.Phone); err != nil {
		return nil, err
	}
	if exist, err := s.authRepo.IsPhoneExists(ctx, req.Phone, id); err != nil {
		return nil, err
	} else if exist {
		return nil, apperrors.New(apperrors.CodeConflict, "手机号已被使用")
	}

	// 先尝试按新手机号查钉钉
	var dingID, avatar, name string
	var clearDing bool
	if s.ding != nil {
		info, err := s.ding.GetByPhone(ctx, req.Phone)
		if err != nil {
			if errors.Is(err, auth.ErrDingTalkUserNotFound) {
				clearDing = true
			}
		} else if info != nil {
			dingID = info.UserID
			avatar = info.Avatar
			name = info.Name
			// getbymobile 不返回 avatar，补调一次 user/get 拿头像
			if dingID != "" {
				if detail, derr := s.ding.GetUserDetail(ctx, dingID); derr == nil && detail != nil {
					if detail.Avatar != "" {
						avatar = detail.Avatar
					}
					if detail.Name != "" {
						name = detail.Name
					}
				}
			}
		}
	} else {
		clearDing = true
	}

	if err := s.repo.UpdatePhone(ctx, id, req.Phone, dingID, avatar, clearDing); err != nil {
		return nil, err
	}

	// 同步 token_version 让旧 token 失效（手机号变更属于敏感操作）
	if _, err := auth.BumpTokenVersion(ctx, s.db, idToStr(id)); err != nil {
		return nil, err
	}

	if clearDing {
		return &SyncDingResp{Bound: false}, nil
	}
	if name != "" {
		_ = s.repo.UpdateBasic(ctx, id, UpdateUserReq{RealName: &name})
	}
	return &SyncDingResp{Bound: dingID != "", DingID: dingID, Avatar: avatar}, nil
}

// SyncOrg 组织架构同步（兼容入口，委托给新的完整同步服务）。
//
// 推荐使用 POST /api/v1/dingtalk-sync/trigger。
func (s *Service) SyncOrg(ctx context.Context) (*SyncOrgResp, error) {
	if s.syncOrg == nil {
		return &SyncOrgResp{}, apperrors.New(apperrors.CodeInternal, "同步服务未配置")
	}
	if err := s.syncOrg.Trigger(ctx); err != nil {
		return &SyncOrgResp{}, err
	}
	return &SyncOrgResp{Updated: 0}, nil
}

// =============================================================
// DTO 转换
// =============================================================

func toResp(u *User) *UserResp {
	r := &UserResp{
		ID:           strconv.FormatInt(u.ID, 10),
		Username:     u.Username,
		Role:         string(u.Role),
		Status:       u.Status,
		CreatedAt:    u.CreatedAt,
		UpdatedAt:    u.UpdatedAt,
		TokenVersion: u.TokenVersion,
	}
	if u.Email.Valid {
		r.Email = u.Email.String
	}
	if u.Phone.Valid {
		r.Phone = u.Phone.String
	}
	if u.RealName.Valid {
		r.RealName = u.RealName.String
	}
	if u.Avatar.Valid {
		r.Avatar = u.Avatar.String
	}
	if u.DingID.Valid {
		r.DingID = u.DingID.String
	}
	if u.LastLoginAt.Valid {
		t := u.LastLoginAt.Time
		r.LastLoginAt = &t
	}
	if u.LastLoginIP.Valid {
		r.LastLoginIP = u.LastLoginIP.String
	}
	return r
}

func toListItem(u UserSummary) UserListItemResp {
	item := UserListItemResp{
		ID:        strconv.FormatInt(u.ID, 10),
		Username:  u.Username,
		Email:     u.Email,
		Phone:     u.Phone,
		RealName:  u.RealName,
		Avatar:    u.Avatar,
		DingID:    u.DingID,
		Role:      string(u.Role),
		Status:    u.Status,
		CreatedAt: u.CreatedAt,
	}
	// 解析 json_agg 输出的部门列表。NULL / 空 / 解析失败都视为空切片。
	// json_agg 里 d.id / d.ding_dept_id 是 int64（PG bigint），不能直接 unmarshal 进
	// DepartmentRef（string 字段），先解析到 raw 临时结构，再 FormatInt 转字符串。
	if len(u.Departments) > 0 {
		var raw []struct {
			ID         int64  `json:"id"`
			Name       string `json:"name"`
			DingDeptID int64  `json:"ding_dept_id"`
		}
		if err := json.Unmarshal(u.Departments, &raw); err == nil {
			deps := make([]DepartmentRef, 0, len(raw))
			for _, d := range raw {
				deps = append(deps, DepartmentRef{
					ID:         strconv.FormatInt(d.ID, 10),
					Name:       d.Name,
					DingDeptID: strconv.FormatInt(d.DingDeptID, 10),
				})
			}
			item.Departments = deps
		}
	}
	if item.Departments == nil {
		item.Departments = []DepartmentRef{}
	}
	return item
}

func pageSize(p int) int {
	if p <= 0 || p > 200 {
		return 10
	}
	return p
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func nullString(s string) (v sqlNullString) {
	v.Valid = s != ""
	v.String = s
	return
}

// sqlNullString 适配 sql.NullString，避免重复 import。
type sqlNullString = struct {
	String string
	Valid  bool
}

func idToStr(id int64) string {
	// 不引入 strconv 以减少依赖；本地拼接
	if id == 0 {
		return "0"
	}
	neg := false
	if id < 0 {
		neg = true
		id = -id
	}
	var buf [20]byte
	pos := len(buf)
	for id > 0 {
		pos--
		buf[pos] = byte('0' + id%10)
		id /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}