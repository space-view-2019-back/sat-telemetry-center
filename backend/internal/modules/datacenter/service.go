package datacenter

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"sat-telemetry-eval/backend/internal/modules/interpretation"
	"sat-telemetry-eval/backend/internal/platform/snowflake"
	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
)

// Logger 日志接口（与 interpretation 风格一致）。
type Logger interface {
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}

// Service 数据中心业务编排。
type Service struct {
	td  *TDengineRepo
	pg  *Repository // 指令发送日志 PG 仓储（业务事务数据）
	log Logger
}

// NewService 构造 Service。
//
// pg 可为 nil（仅 TDengine 可用场景），此时指令发送录入不可用，由上层按需注入。
func NewService(td *TDengineRepo, pg *Repository, log Logger) *Service {
	return &Service{td: td, pg: pg, log: log}
}

// =============================================================
// 时间窗口归一化
// =============================================================

// normalizedTimeRange 归一化起止时间，附带最大跨度校验。
func (s *Service) normalizedTimeRange(startStr, endStr string) (time.Time, time.Time, error) {
	start, err := apperrorsFromISO(startStr, "startTime")
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	end, err := apperrorsFromISO(endStr, "endTime")
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if !end.After(start) {
		return time.Time{}, time.Time{}, apperrors.New(CodeInvalidTimeRange, "endTime 必须大于 startTime")
	}
	span := int64(end.Sub(start).Seconds())
	if span > MaxRangeSeconds {
		return time.Time{}, time.Time{}, apperrors.New(CodeTimeRangeTooWide,
			"时间范围超过最大跨度（31 天），请缩小范围或转后台任务")
	}
	return start, end, nil
}

// normalizePage 归一化分页参数。
func (s *Service) normalizePage(page, pageSize int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = DefaultPageSize
	}
	if pageSize > MaxPageSize {
		pageSize = MaxPageSize
	}
	return page, pageSize
}

// apperrorsFromISO 解析 ISO 8601 时间字符串，失败时返回友好的 AppError。
func apperrorsFromISO(s, field string) (time.Time, *apperrors.AppError) {
	if s == "" {
		return time.Time{}, apperrors.New(CodeInvalidTimeRange, field+" 不能为空")
	}
	layouts := []string{time.RFC3339Nano, time.RFC3339,
		"2006-01-02T15:04:05.000Z07:00", "2006-01-02T15:04:05Z",
		"2006-01-02 15:04:05.000", "2006-01-02 15:04:05"}
	var t time.Time
	var err error
	for _, layout := range layouts {
		if t, err = time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, apperrors.New(CodeInvalidTimeRange, field+" 不是合法 ISO 8601 时间: "+s)
}

// =============================================================
// 三个查询入口
// =============================================================

// ListFrameData 帧数据列表查询。
func (s *Service) ListFrameData(ctx context.Context, q FrameDataListReq) (*FrameDataListResp, error) {
	start, end, err := s.normalizedTimeRange(q.StartTime, q.EndTime)
	if err != nil {
		return nil, err
	}
	satID, err := parseSnowflakeID(q.SatelliteID, "satelliteId")
	if err != nil {
		return nil, err
	}
	page, pageSize := s.normalizePage(q.Page, q.PageSize)
	list, total, err := s.td.ListFrameData(ctx, satID, start, end, page, pageSize)
	if err != nil {
		return nil, err
	}
	resp := &FrameDataListResp{
		Total: total, Page: page, PageSize: pageSize, List: list,
	}
	if total == 0 {
		// 0 命中：补充诊断信息，方便定位"查不出数据"原因
		resp.Diagnose = s.td.diagnoseEmptyResult(ctx, fmt.Sprintf("%s.%s", s.td.db, interpretation.FrameTableName(satID)), start, end)
	}
	return resp, nil
}

// ListPackageData 遥测包数据列表查询。
func (s *Service) ListPackageData(ctx context.Context, q PackageDataListReq) (*PackageDataListResp, error) {
	start, end, err := s.normalizedTimeRange(q.StartTime, q.EndTime)
	if err != nil {
		return nil, err
	}
	pkgID, err := parseSnowflakeID(q.PackageID, "packageId")
	if err != nil {
		return nil, err
	}
	page, pageSize := s.normalizePage(q.Page, q.PageSize)
	list, total, err := s.td.ListPackageData(ctx, pkgID, q.Type, start, end, page, pageSize)
	if err != nil {
		return nil, err
	}
	resp := &PackageDataListResp{
		Total: total, Page: page, PageSize: pageSize, List: list,
	}
	if total == 0 {
		// 0 命中：补充诊断信息；包数据可能涉及 type=0/1 两张子表，依次诊断
		var subtable string
		if q.Type != nil {
			subtable = interpretation.PackageTableName(pkgID, *q.Type)
		} else {
			// 合并模式：先诊断 type=0（最常见的延时子表）
			subtable = interpretation.PackageTableName(pkgID, 0)
		}
		resp.Diagnose = s.td.diagnoseEmptyResult(ctx, fmt.Sprintf("%s.%s", s.td.db, subtable), start, end)
	}
	return resp, nil
}

// ListParamData 遥测参数数据列表查询。
func (s *Service) ListParamData(ctx context.Context, q ParamDataListReq) (*ParamDataListResp, error) {
	start, end, err := s.normalizedTimeRange(q.StartTime, q.EndTime)
	if err != nil {
		return nil, err
	}
	paramID, err := parseSnowflakeID(q.ParamID, "paramId")
	if err != nil {
		return nil, err
	}
	page, pageSize := s.normalizePage(q.Page, q.PageSize)
	list, total, err := s.td.ListParamData(ctx, paramID, q.Type, start, end, page, pageSize)
	if err != nil {
		return nil, err
	}
	resp := &ParamDataListResp{
		Total: total, Page: page, PageSize: pageSize, List: list,
	}
	if total == 0 {
		var subtable string
		if q.Type != nil {
			subtable = interpretation.ParamTableName(paramID, *q.Type)
		} else {
			subtable = interpretation.ParamTableName(paramID, 0)
		}
		resp.Diagnose = s.td.diagnoseEmptyResult(ctx, fmt.Sprintf("%s.%s", s.td.db, subtable), start, end)
	}
	return resp, nil
}

// parseSnowflakeID 把字符串形式的雪花 ID 安全解析为 int64。
//
// gin 的 c.Query 拿到的始终是 string；直接 strconv.ParseInt 处理
//  - 拒绝负数 / 0
//  - 拒绝非数字
//  - 接受 0~2^63-1 全部合法 int64
func parseSnowflakeID(s, field string) (int64, error) {
	if s == "" {
		return 0, apperrors.New(apperrors.CodeInvalidArgument, field+" 不能为空")
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, apperrors.New(apperrors.CodeInvalidArgument, field+" 不是合法整数: "+s)
	}
	if id <= 0 {
		return 0, apperrors.New(apperrors.CodeInvalidArgument, field+" 必须为正整数")
	}
	return id, nil
}

// =============================================================
// 遥测指令发送日志录入（严格对齐 md/发送指令日志录入.md）
// =============================================================

// sendTimeLayout 指令发送时间格式（文档 §4 强制要求 yyyy-MM-dd HH:mm:ss）。
const sendTimeLayout = "2006-01-02 15:04:05"

// SendInstructionLog 单条指令发送记录入库。
//
// 流程严格遵循文档 §5 / §8，并支持前端三级联动选择（卫星→指令组→指令）：
//  1. 校验 sendTime 格式必须为 yyyy-MM-dd HH:mm:ss（文档 §4 / §10.2）；
//  2. 由 starCode 反查 satellite_id（文档 §5.2；不存在 → 返回 404 未找到对应卫星）；
//  3. 由 insGroupCode 反查 b_instruction_group（不存在 → 404 当前卫星不存在对应指令组）；
//  4. 按 satellite_id + ins_group_id + insCode 反查 b_instruction
//     （文档 §5.3；不存在 → 404 当前卫星不存在对应指令）；
//  5. 取 ins_id / ins_name / ins_code（ins_name 不来自请求，文档 §6.1）；
//  6. 写入 ins_sengd_logs（时间维度 send_time 一并存 PG，符合「时序需要入库到PG」要求）。
func (s *Service) SendInstructionLog(
	ctx context.Context,
	req InstructionSendReq,
) (*InstructionSendResp, error) {
	// §5.1 + §10.2：sendTime 格式严格校验。
	sendTime, err := time.Parse(sendTimeLayout, req.SendTime)
	if err != nil {
		return nil, apperrors.New(apperrors.CodeInvalidArgument,
			"sendTime格式错误，正确格式为yyyy-MM-dd HH:mm:ss")
	}

	// §5.2：根据 starCode 查询卫星。
	satelliteID, err := s.pg.resolveSatelliteID(ctx, req.StarCode)
	if err != nil {
		if ae, ok := err.(*apperrors.AppError); ok && ae.Code == apperrors.CodeInvalidArgument {
			return nil, apperrors.New(apperrors.CodeNotFound, "未找到对应卫星")
		}
		return nil, err
	}

	// §5.3 前置：校验指令组存在（前端三级联动必传 insGroupCode）。
	insGroupID, err := s.pg.resolveInstructionGroup(ctx, satelliteID, req.InsGroupCode)
	if err != nil {
		if ae, ok := err.(*apperrors.AppError); ok && ae.Code == apperrors.CodeInvalidArgument {
			return nil, apperrors.New(apperrors.CodeNotFound, "当前卫星不存在对应指令组")
		}
		return nil, err
	}

	// §5.3：按 satellite_id + ins_group_id + insCode 查询指令（同时缓存 ins_code）。
	insID, insCode, insName, err := s.pg.resolveInstruction(ctx, satelliteID, insGroupID, req.InsCode)
	if err != nil {
		if ae, ok := err.(*apperrors.AppError); ok && ae.Code == apperrors.CodeInvalidArgument {
			return nil, apperrors.New(apperrors.CodeNotFound, "当前卫星不存在对应指令")
		}
		return nil, err
	}

	// §6：构造实体并写入（repository 落库失败即上抛 500）。
	now := time.Now()
	m := InstructionSendLogModel{
		ID:          snowflake.Next(),
		SatelliteID: satelliteID,
		InsID:       insID,
		InsCode:     insCode,
		InsName:     insName,
		RefWaterID:  req.RefWaterID,
		SendUser:    req.UserName,
		SendTime:    sendTime,
		CreateAt:    now,
	}
	if err := s.pg.Create(ctx, m); err != nil {
		return nil, err
	}

	s.log.Info("instruction send log persisted",
		"ref_water_id", req.RefWaterID,
		"star_code", req.StarCode,
		"ins_code", req.InsCode,
		"id", m.ID,
	)
	return &InstructionSendResp{RefWaterID: req.RefWaterID}, nil
}

// ListInstructionSendLogs 查询已落库的指令发送日志（供前端列表展示）。
//
// 调用方已做参数归一化（至少携带卫星编码或时间范围，遵循规则 7 无边界限制）。
func (s *Service) ListInstructionSendLogs(
	ctx context.Context,
	satelliteCode string,
	start, end time.Time,
	page, pageSize int,
) ([]InstructionSendLogListItem, int64, error) {
	if s.pg == nil {
		return nil, 0, apperrors.New(apperrors.CodeInternal, "PG 仓储未初始化")
	}
	return s.pg.ListInstructionSendLogs(ctx, satelliteCode, start, end, page, pageSize)
}
