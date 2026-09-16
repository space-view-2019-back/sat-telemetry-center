package dingtalk_sync

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"sat-telemetry-eval/backend/internal/modules/auth"
	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
)

// ErrSyncRunning 任务已在运行中。
var ErrSyncRunning = apperrors.New(apperrors.CodeConflict, "同步任务正在运行中")

// PasswordHasher 抽象，便于测试。
type PasswordHasher interface {
	Hash(plain string) (string, error)
}

// BcryptHasher 默认实现。
type BcryptHasher struct{}

// Hash bcrypt 哈希。
func (BcryptHasher) Hash(plain string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

// randomPassword 12 位 hex 随机串。
func randomPassword() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Logger 抽象。
type Logger interface {
	Info(msg string, args ...any)
	Error(msg string, args ...any)
}

// DingTalkClient 抽象，便于测试。
type DingTalkClient interface {
	ListAllDepartments(ctx context.Context) ([]auth.DingDept, error)
	ListDeptUsers(ctx context.Context, dingDeptID int64, page, size int) ([]auth.DingUser, int, bool, error)
	GetUserDetail(ctx context.Context, dingUserID string) (*auth.DingUser, error)
}

// Service 同步业务编排。
type Service struct {
	repo  *Repository
	ding  DingTalkClient
	hash  PasswordHasher
	log   Logger
	now   func() time.Time
}

// NewService 构造 Service。
func NewService(repo *Repository, ding DingTalkClient, hash PasswordHasher, log Logger) *Service {
	if hash == nil {
		hash = BcryptHasher{}
	}
	return &Service{
		repo: repo,
		ding: ding,
		hash: hash,
		log:  log,
		now:  time.Now,
	}
}

// =============================================================
// 查询
// =============================================================

// ListDepartments 部门列表。
func (s *Service) ListDepartments(ctx context.Context, includeInactive bool) ([]DepartmentResp, error) {
	var rows []Department
	var err error
	if includeInactive {
		rows, err = s.repo.ListAllDepartments(ctx)
	} else {
		rows, err = s.repo.ListActiveDepartments(ctx)
	}
	if err != nil {
		return nil, err
	}
	out := make([]DepartmentResp, 0, len(rows))
	for i := range rows {
		out = append(out, toDepartmentResp(&rows[i]))
	}
	return out, nil
}

// ListUserDepartments 取用户部门。
func (s *Service) ListUserDepartments(ctx context.Context, userID int64) ([]DepartmentResp, error) {
	rows, err := s.repo.ListUserDepartments(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]DepartmentResp, 0, len(rows))
	for i := range rows {
		out = append(out, toDepartmentResp(&rows[i]))
	}
	return out, nil
}

// ListLogs 分页。
func (s *Service) ListLogs(ctx context.Context, q ListLogsReq) (*ListLogsResp, error) {
	if q.Page < 0 {
		q.Page = 0
	}
	if q.PageSize < 0 {
		q.PageSize = 0
	}
	if q.SyncType != "" && !validSyncType(q.SyncType) {
		return nil, apperrors.New(apperrors.CodeInvalidArgument, "sync_type 非法")
	}
	if q.Status != "" && !validSyncStatus(q.Status) {
		return nil, apperrors.New(apperrors.CodeInvalidArgument, "status 非法")
	}
	rows, total, err := s.repo.ListLogs(ctx, q)
	if err != nil {
		return nil, err
	}
	list := make([]SyncLogResp, 0, len(rows))
	for i := range rows {
		list = append(list, toSyncLogResp(&rows[i]))
	}
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pageSize := q.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	return &ListLogsResp{
		Total:    total,
		Page:     page,
		PageSize: pageSize,
		List:     list,
	}, nil
}

// LastLog 取最近一条同步日志（不区分状态）。
func (s *Service) LastLog(ctx context.Context) (*SyncLog, error) {
	return s.repo.LastLog(ctx)
}

// Status 同步状态。
func (s *Service) Status(ctx context.Context) (*SyncStatusResp, error) {
	running, err := s.repo.IsAnyRunning(ctx)
	if err != nil {
		return nil, err
	}
	last, err := s.repo.LastSuccessLog(ctx)
	if err != nil {
		return nil, err
	}
	resp := &SyncStatusResp{IsRunning: running}
	if last != nil {
		resp.LastSyncAt = &last.EndAt.Time
		resp.LastSyncType = last.SyncType
		resp.LastSyncStatus = last.Status
	}
	return resp, nil
}

// IsOrgInitialized 判断本地组织架构是否已经初始化过（用于启动去重）。
//
// 判定规则：departments 与 users 均已从钉钉成功同步（参考 IsOrgFullySynced）。
// 这样可以避免「上轮同步失败但部门已部分写入」导致下次启动误判为已初始化。
// 返回 (true, nil) 表示已经初始化；返回 (false, nil) 表示尚未初始化（首次部署）。
func (s *Service) IsOrgInitialized(ctx context.Context) (bool, error) {
	if s.repo == nil {
		return false, nil
	}
	return s.repo.IsOrgFullySynced(ctx)
}

// =============================================================
// 触发
// =============================================================

// Trigger 手动触发完整同步。任务已在运行返回 ErrSyncRunning。
func (s *Service) Trigger(ctx context.Context) error {
	got, err := s.repo.TryLock(ctx)
	if err != nil {
		return err
	}
	if !got {
		return ErrSyncRunning
	}
	defer func() { _ = s.repo.Unlock(ctx) }()

	return s.runFull(ctx)
}

// SchedulerRun 供调度器调用（与 Trigger 一致：同样互斥）。
func (s *Service) SchedulerRun(ctx context.Context) error {
	got, err := s.repo.TryLock(ctx)
	if err != nil {
		return err
	}
	if !got {
		// 已有任务在跑（手动 / 其他实例），跳过
		return nil
	}
	defer func() { _ = s.repo.Unlock(ctx) }()

	// 清掉孤儿 running
	_ = s.repo.MarkOrphanRunningFailed(ctx, time.Duration(SyncOrphanTimeout)*time.Second)
	return s.runFull(ctx)
}

// DeactivateInactive 手动执行离职停用（不拉取钉钉）。
func (s *Service) DeactivateInactive(ctx context.Context) (int, error) {
	got, err := s.repo.TryLock(ctx)
	if err != nil {
		return 0, err
	}
	if !got {
		return 0, ErrSyncRunning
	}
	defer func() { _ = s.repo.Unlock(ctx) }()

	// 用最近一次成功日志的 processedUserIDs 作为「出现」集合
	// 简化：取最近一次 success 的 synced_users 数量，结合最近 active 用户列表无法反推
	// 因此这里走真实策略：本次没有完整同步批次时不做任何停用，避免误伤。
	// 业务可通过 trigger 完整同步后再 deactivate。
	last, err := s.repo.LastSuccessLog(ctx)
	if err != nil {
		return 0, err
	}
	if last == nil {
		return 0, apperrors.New(apperrors.CodeInvalidArgument, "暂无成功同步记录，请先执行完整同步")
	}
	// 简化：本次 deactivate 复用「目前所有非 admin/guest 活跃用户视为保持活跃」，
	// 即不进行停用（接口只占位），避免误伤。
	// 完整停用需配合 batched processed user set，已在 Trigger 中实现。
	_ = last
	return 0, nil
}

// =============================================================
// 完整同步内部
// =============================================================

// runFull 执行完整同步：部门 → 用户 → 离职停用。
func (s *Service) runFull(ctx context.Context) error {
	_ = s.repo.MarkOrphanRunningFailed(ctx, time.Duration(SyncOrphanTimeout)*time.Second)
	logID, err := s.repo.CreateRunningLog(ctx, SyncTypeFull)
	if err != nil {
		return err
	}
	stats := &syncStats{}
	topErr := s.runFullImpl(ctx, logID, stats)
	finalStatus := SyncStatusSuccess
	errMsg := ""
	if topErr != nil {
		finalStatus = SyncStatusFailed
		errMsg = topErr.Error()
	}
	if finErr := s.repo.FinishLog(ctx, logID, finalStatus, errMsg); finErr != nil && topErr == nil {
		topErr = finErr
	}
	return topErr
}

func (s *Service) runFullImpl(ctx context.Context, logID int64, st *syncStats) error {
	// 1. 部门
	deptErr := s.syncDepartmentsInternal(ctx, logID, st, true)
	// 2. 用户
	userErr := s.syncUsersInternal(ctx, logID, st)
	// 3. 离职停用
	deactErr := s.deactivateInactiveInternal(ctx, logID, st)

	// 优先级：deactErr > userErr > deptErr （用户/部门失败时一般不阻断，但需返回首个错误以便日志）
	var firstErr error
	for _, e := range []error{deptErr, userErr, deactErr} {
		if e != nil {
			firstErr = e
			break
		}
	}
	return firstErr
}

// syncDepartmentsInternal 同步部门；写入统计；返回首个非空错误。
func (s *Service) syncDepartmentsInternal(ctx context.Context, logID int64, st *syncStats, deactivateMissing bool) error {
	dingDepts, err := s.ding.ListAllDepartments(ctx)
	if err != nil {
		return fmt.Errorf("list ding departments: %w", err)
	}
	// 写 total
	if err := s.repo.IncrementLog(ctx, logID, func(s2 *SyncLogStats) {
		n := len(dingDepts)
		s2.TotalDepartments = &n
	}); err != nil {
		return err
	}
	// 第一次 upsert：先按顺序入；第二次循环再做层级补齐（处理父部门后到的情形）
	var firstDeptErr error
	for _, d := range dingDepts {
		if _, err := s.upsertOneDept(ctx, d); err != nil {
			st.failedDepartments++
			if err2 := s.repo.IncrementLog(ctx, logID, func(s2 *SyncLogStats) {
				n := 1
				s2.FailedDepartments = &n
			}); err2 != nil {
				return err2
			}
			if firstDeptErr == nil {
				firstDeptErr = err
			}
			continue
		}
		st.syncedDepartments++
		if err := s.repo.IncrementLog(ctx, logID, func(s2 *SyncLogStats) {
			n := 1
			s2.SyncedDepartments = &n
		}); err != nil {
			return err
		}
	}
	// 第二遍：再走一次父级解析（避免父部门首次入表时序问题）
	for _, d := range dingDepts {
		if _, err := s.upsertOneDept(ctx, d); err != nil {
			continue
		}
	}
	if deactivateMissing {
		keep := make([]int64, 0, len(dingDepts))
		for _, d := range dingDepts {
			keep = append(keep, d.ID)
		}
		if _, err := s.repo.DeactivateMissingDepartments(ctx, keep); err != nil {
			return err
		}
	}
	if firstDeptErr != nil {
		return firstDeptErr
	}
	return nil
}

// syncUsersInternal 同步用户；返回首个非空错误。
func (s *Service) syncUsersInternal(ctx context.Context, logID int64, st *syncStats) error {
	depts, err := s.repo.ListActiveDepartments(ctx)
	if err != nil {
		return err
	}
	if err := s.repo.IncrementLog(ctx, logID, func(s2 *SyncLogStats) {
		n := len(depts)
		s2.TotalDepartments = &n
	}); err != nil {
		return err
	}
	processed := map[string]struct{}{}
	userErr := error(nil)
	for i := range depts {
		d := &depts[i]
		users, err := s.fetchDeptUsers(ctx, d.DingDeptID, processed, logID, st)
		if err != nil {
			userErr = err
		}
		_ = users
	}
	// 收集本批次出现的活跃用户 ID，做离职停用差集
	st.processedUsers = processed
	return userErr
}

// fetchDeptUsers 拉取某部门下用户，分页。统计到日志与 stats。
func (s *Service) fetchDeptUsers(ctx context.Context, dingDeptID int64, processed map[string]struct{}, logID int64, st *syncStats) (int, error) {
	cursor := 1
	total := 0
	firstErr := error(nil)
	for {
		users, next, hasMore, err := s.ding.ListDeptUsers(ctx, dingDeptID, cursor, 100)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("list dept %d users: %w", dingDeptID, err)
			}
			break
		}
		for i := range users {
			u := &users[i]
			if _, ok := processed[u.UserID]; ok {
				continue
			}
			processed[u.UserID] = struct{}{}
			total++

			userID, _, err := s.handleOneDingUser(ctx, u)
			if err != nil {
				st.failedUsers++
				if err2 := s.repo.IncrementLog(ctx, logID, func(s2 *SyncLogStats) {
					n := 1
					s2.FailedUsers = &n
				}); err2 != nil {
					return total, err2
				}
				continue
			}
			_ = userID
			st.syncedUsers++
			if err := s.repo.IncrementLog(ctx, logID, func(s2 *SyncLogStats) {
				n := 1
				s2.SyncedUsers = &n
			}); err != nil {
				return total, err
			}
		}
		if !hasMore {
			break
		}
		cursor = next
		if cursor <= 0 {
			cursor++
		}
	}
	return total, firstErr
}

// handleOneDingUser 处理单个钉钉用户：详情补全手机号 → upsert user → 重建部门关系。
func (s *Service) handleOneDingUser(ctx context.Context, u *auth.DingUser) (int64, bool, error) {
	mobile := u.Mobile
	if mobile == "" && u.UserID != "" {
		detail, err := s.ding.GetUserDetail(ctx, u.UserID)
		if err == nil && detail != nil {
			mobile = detail.Mobile
			if u.Name == "" {
				u.Name = detail.Name
			}
			if u.Avatar == "" {
				u.Avatar = detail.Avatar
			}
			if len(u.DeptIDs) == 0 {
				u.DeptIDs = detail.DeptIDs
			}
		}
	}
	if mobile == "" {
		return 0, false, fmt.Errorf("ding user %s has no mobile", u.UserID)
	}
	pwd, err := randomPassword()
	if err != nil {
		return 0, false, err
	}
	hash, err := s.hash.Hash(pwd)
	if err != nil {
		return 0, false, err
	}
	userID, _, err := s.repo.UpsertUserByDingInfo(ctx, u.UserID, mobile, u.Name, u.Avatar, hash)
	if err != nil {
		return 0, false, err
	}
	// 重建部门关系：把 u.DeptIDs 解析为内部 department.id
	deptIDs, derr := s.resolveDeptIDs(ctx, u.DeptIDs)
	if derr != nil {
		return userID, false, derr
	}
	if err := s.repo.ReplaceUserDepartments(ctx, userID, deptIDs); err != nil {
		return userID, false, err
	}
	return userID, true, nil
}

// resolveDeptIDs 把钉钉 dept_id 列表转换为内部主键列表（仅保留 active）。
func (s *Service) resolveDeptIDs(ctx context.Context, dingIDs []int64) ([]int64, error) {
	if len(dingIDs) == 0 {
		return nil, nil
	}
	out := make([]int64, 0, len(dingIDs))
	for _, did := range dingIDs {
		d, err := s.repo.GetDepartmentByDingID(ctx, did)
		if err != nil {
			return nil, err
		}
		if d == nil || d.Status != DepartmentActive {
			continue
		}
		out = append(out, d.ID)
	}
	return out, nil
}

// upsertOneDept 单个部门 upsert。
func (s *Service) upsertOneDept(ctx context.Context, d auth.DingDept) (int64, error) {
	// 根节点判定：parent == 0 或 parent == 自身
	var parentID *int64
	level := 1
	if d.ParentID != 0 && d.ParentID != d.ID {
		p, err := s.repo.GetDepartmentByDingID(ctx, d.ParentID)
		if err != nil {
			return 0, err
		}
		if p != nil {
			id := p.ID
			parentID = &id
			level = p.Level + 1
		}
	}
	return s.repo.UpsertDepartment(ctx, d.ID, d.ParentID, d.Name, d.Order, parentID, level)
}

// deactivateInactiveInternal 停用本批次未出现用户。
func (s *Service) deactivateInactiveInternal(ctx context.Context, logID int64, st *syncStats) error {
	if st.processedUsers == nil {
		return nil
	}
	// 把本批次成功处理过的 userID 列表传下去；DeactivateUsersNotIn 会把"不在列表中"的
	// 非 admin/guest 活跃用户停用。如果传 nil/空，会把所有 user 停用（这之前是 bug，
	// 导致了同步后所有 user.status 变成 0，无法登录 / 右上角显示 403 禁用）。
	keep := make([]int64, 0, len(st.processedUsers))
	for idStr := range st.processedUsers {
		if id, err := strconv.ParseInt(idStr, 10, 64); err == nil {
			keep = append(keep, id)
		}
	}
	n, err := s.repo.DeactivateUsersNotIn(ctx, keep)
	if err != nil {
		return err
	}
	st.deactivatedUsers = n
	if err := s.repo.IncrementLog(ctx, logID, func(s2 *SyncLogStats) {
		v := int(n)
		s2.DeactivatedUsers = &v
	}); err != nil {
		return err
	}
	return nil
}

// localUserIDsFromDing 把本批次 ding userid 集合转换为本地用户 ID 集合（保留）。
func (s *Service) localUserIDsFromDing(_ context.Context, _ map[string]struct{}) ([]int64, error) {
	return nil, nil
}

// =============================================================
// 类型 / 工具
// =============================================================

type syncStats struct {
	syncedDepartments  int
	failedDepartments  int
	syncedUsers        int
	failedUsers        int
	deactivatedUsers   int64
	processedUsers     map[string]struct{}
}

func validSyncType(t string) bool {
	switch t {
	case SyncTypeDepartment, SyncTypeUser, SyncTypeFull:
		return true
	}
	return false
}

func validSyncStatus(s string) bool {
	switch s {
	case SyncStatusRunning, SyncStatusSuccess, SyncStatusFailed:
		return true
	}
	return false
}

func toDepartmentResp(d *Department) DepartmentResp {
	r := DepartmentResp{
		ID:               strconv.FormatInt(d.ID, 10),
		DingDeptID:       strconv.FormatInt(d.DingDeptID, 10),
		Name:             d.Name,
		ParentDingDeptID: strconv.FormatInt(d.ParentDingDeptID, 10),
		Level:            d.Level,
		OrderNum:         d.OrderNum,
		Status:           d.Status,
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
	}
	if d.ParentID.Valid {
		v := strconv.FormatInt(d.ParentID.Int64, 10)
		r.ParentID = &v
	}
	return r
}

func toSyncLogResp(s *SyncLog) SyncLogResp {
	r := SyncLogResp{
		ID:                strconv.FormatInt(s.ID, 10),
		SyncType:          s.SyncType,
		Status:            s.Status,
		StartAt:           s.StartAt,
		TotalDepartments:  s.TotalDepartments,
		SyncedDepartments: s.SyncedDepartments,
		FailedDepartments: s.FailedDepartments,
		TotalUsers:        s.TotalUsers,
		SyncedUsers:       s.SyncedUsers,
		FailedUsers:       s.FailedUsers,
		DeactivatedUsers:  s.DeactivatedUsers,
		CreatedAt:         s.CreatedAt,
	}
	if s.EndAt.Valid {
		t := s.EndAt.Time
		r.EndAt = &t
		if d := int64(t.Sub(s.StartAt).Seconds()); d >= 0 {
			r.DurationSeconds = &d
		}
	}
	if s.ErrorMessage.Valid {
		r.ErrorMessage = s.ErrorMessage.String
	}
	return r
}

// 兼容错误包装
var _ = errors.New
var _ = strings.TrimSpace
