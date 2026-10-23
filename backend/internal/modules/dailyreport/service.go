package dailyreport

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"sat-telemetry-eval/backend/internal/modules/paramjudge"
	"sat-telemetry-eval/backend/internal/platform/tdengine"
	"sat-telemetry-eval/backend/internal/platform/telemetrycache"
)

// ValidationError 业务校验错误（Handler 映射为 HTTP 400）
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

func newValidationError(format string, args ...any) error {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}

// Service 每日判读报告配置业务逻辑层
type Service struct {
	repo           *Repository
	judgeAdapter   *JudgeAdapter // 判读库只读适配（SQL Server 未启用时为 nil，相关操作返回明确错误）
	judgeDB        *sql.DB       // 判读库原始连接，供 resolveSatIDs 使用
	scheduler      *Scheduler    // 任务保存/配置删除后触发 Reload（构造后注入，避免循环依赖）
	paramRunner    *paramjudge.ParamJudgeRunner
	telemetryCache *telemetrycache.Cache
	tdHistory      *tdengine.History
}

// NewService 创建业务服务
func NewService(repo *Repository) *Service {
	svc := &Service{
		repo:           repo,
		paramRunner:    paramjudge.NewParamJudgeRunner(),
		telemetryCache: telemetrycache.Default,
	}
	svc.paramRunner.SetTelemetryFactsProvider(&telemetrycache.Provider{Cache: telemetrycache.Default})
	return svc
}

// SetJudgeAdapter 注入判读库适配器（SQL Server 未启用时为 nil）
func (s *Service) SetJudgeAdapter(adapter *JudgeAdapter) {
	s.judgeAdapter = adapter
	if adapter != nil {
		s.judgeDB = adapter.db
	}
}

// JudgeBackendAvailable 判读库（SQL Server）后端是否可用，供 handler 在触发前做同步校验。
// 与 service 内其它 HasBackend 检查同源：避免点击「立即执行」看似成功、再异步失败。
func (s *Service) JudgeBackendAvailable() bool {
	return s.judgeAdapter != nil && s.judgeAdapter.HasBackend()
}

// SetScheduler 注入调度器（装配阶段调用）
func (s *Service) SetScheduler(sc *Scheduler) {
	s.scheduler = sc
}

// SetTDengine 注入过程库历史查询（未启用时为 nil，执行时回退遥测缓存）
func (s *Service) SetTDengine(client *tdengine.Client) {
	if client == nil {
		s.tdHistory = nil
		return
	}
	s.tdHistory = tdengine.NewHistory(client)
}

func (s *Service) reloadScheduler() {
	if s.scheduler == nil {
		return
	}
	if err := s.scheduler.Reload(); err != nil {
		fmt.Fprintf(os.Stderr, "[DailyReport] 重建调度条目失败: %v", err)
	}
}

// ===== 配置 CRUD =====

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

func (s *Service) toConfigDTO(r *configRow) *ConfigDTO {
	dto := &ConfigDTO{
		ID:            r.ID,
		Name:          r.Name,
		StyleCode:     r.StyleCode,
		ParentGUID:    r.ParentGUID,
		SatelliteName: r.SatelliteName,
		Remark:        r.Remark,
		PeriodDays:    r.PeriodDays,
		Owner:         r.Owner,
		ItemCount:     r.ItemCount,
		CreatedAt:     formatTime(r.CreatedAt),
		UpdatedAt:     formatTime(r.UpdatedAt),
	}
	if r.TaskID.Valid {
		summary := &ConfigTaskSummary{
			CronExpr:   r.CronExpr.String,
			Enabled:    r.TaskEnabled.Bool,
			LastStatus: r.LastStatus.String,
		}
		if r.LastRunAt.Valid {
			summary.LastRunAt = formatTime(r.LastRunAt.Time)
		}
		dto.Task = summary
	}
	return dto
}

// ListConfigs 列出配置（可按卫星过滤）
func (s *Service) ListConfigs(ctx context.Context, styleCode, parentGUID string) ([]*ConfigDTO, error) {
	rows, err := s.repo.ListConfigs(ctx, styleCode, parentGUID)
	if err != nil {
		return nil, err
	}
	list := make([]*ConfigDTO, 0, len(rows))
	for _, r := range rows {
		list = append(list, s.toConfigDTO(r))
	}
	return list, nil
}

// GetConfig 查询单个配置（不存在返回 nil）
func (s *Service) GetConfig(ctx context.Context, id int64) (*ConfigDTO, error) {
	row, err := s.repo.GetConfig(ctx, id)
	if err != nil || row == nil {
		return nil, err
	}
	return s.toConfigDTO(row), nil
}

// CreateConfig 创建配置（空配置起步，参数规则由用户在详情页逐个添加）
func (s *Service) CreateConfig(ctx context.Context, req CreateConfigRequest) (*ConfigDTO, error) {
	if n := utf8.RuneCountInString(req.Name); n == 0 || n > MaxConfigNameLen {
		return nil, newValidationError("配置名称必填且不超过 %d 字", MaxConfigNameLen)
	}
	if utf8.RuneCountInString(req.Remark) > MaxRemarkLen {
		return nil, newValidationError("配置说明不超过 %d 字", MaxRemarkLen)
	}
	if req.PeriodDays < MinPeriodDays || req.PeriodDays > MaxPeriodDays {
		return nil, newValidationError("报告周期需在 %d~%d 天", MinPeriodDays, MaxPeriodDays)
	}
	if utf8.RuneCountInString(req.Owner) > MaxOwnerLen {
		return nil, newValidationError("负责人不超过 %d 字", MaxOwnerLen)
	}

	// parentGUID 保留前端传入的 PG b_satellite.id（/judge/params、管理参数弹窗依赖）。
	// 执行期再经 resolveSatIDs 用 styleCode(=SATELITE_CODE)/卫星名映射到判读 GUID + TD serial。
	parentGUID := req.ParentGUID
	satName := req.SatelliteName
	if s.judgeDB != nil {
		if sat, err := resolveSatIDs(s.judgeDB, req.ParentGUID, req.SatelliteName, req.StyleCode); err == nil && satName == "" {
			satName = sat.Name
		}
	}

	id, err := s.repo.CreateConfig(ctx, req.Name, req.StyleCode, parentGUID, satName, req.Remark, req.PeriodDays, req.Owner)
	if err != nil {
		return nil, err
	}
	return s.GetConfig(ctx, id)
}

// UpdateConfig 更新名称/说明/周期/负责人（卫星只读）
func (s *Service) UpdateConfig(ctx context.Context, id int64, req UpdateConfigRequest) (*ConfigDTO, error) {
	row, err := s.repo.GetConfig(ctx, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, newValidationError("配置不存在: %d", id)
	}
	if req.Name != nil {
		if n := utf8.RuneCountInString(*req.Name); n == 0 || n > MaxConfigNameLen {
			return nil, newValidationError("配置名称必填且不超过 %d 字", MaxConfigNameLen)
		}
	}
	if req.Remark != nil && utf8.RuneCountInString(*req.Remark) > MaxRemarkLen {
		return nil, newValidationError("配置说明不超过 %d 字", MaxRemarkLen)
	}
	if req.PeriodDays != nil && (*req.PeriodDays < MinPeriodDays || *req.PeriodDays > MaxPeriodDays) {
		return nil, newValidationError("报告周期需在 %d~%d 天", MinPeriodDays, MaxPeriodDays)
	}
	if req.Owner != nil && utf8.RuneCountInString(*req.Owner) > MaxOwnerLen {
		return nil, newValidationError("负责人不超过 %d 字", MaxOwnerLen)
	}
	if err := s.repo.UpdateConfig(ctx, id, req.Name, req.Remark, req.PeriodDays, req.Owner); err != nil {
		return nil, err
	}
	return s.GetConfig(ctx, id)
}

// DeleteConfig 删除配置（级联删除 items/task/runs）并重建调度
func (s *Service) DeleteConfig(ctx context.Context, id int64) error {
	row, err := s.repo.GetConfig(ctx, id)
	if err != nil {
		return err
	}
	if row == nil {
		return newValidationError("配置不存在: %d", id)
	}
	if err := s.repo.DeleteConfig(ctx, id); err != nil {
		return err
	}
	s.reloadScheduler()
	return nil
}

// ===== 勾选项 =====

// ListItemsDetailed 查询配置已添加项（含规则详情回显）。
// 配置表仅存 itemGUID + 备注，规则详情经 judge 只读查询按 GUID 列表回显。
func (s *Service) ListItemsDetailed(ctx context.Context, configID int64) ([]ConfigItemDetailDTO, error) {
	row, err := s.repo.GetConfig(ctx, configID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, newValidationError("配置不存在: %d", configID)
	}
	items, err := s.repo.ListItems(ctx, configID)
	if err != nil {
		return nil, err
	}
	list := make([]ConfigItemDetailDTO, 0, len(items))
	if len(items) == 0 {
		return list, nil
	}

	// 配置页勾选主键来自 PG /judge/rules 的 rule.id，不一定能在 SQL Server B_JUDGE_ITEM 回显。
	// 卫星解析仅执行期需要；此处不得因 parentGUID=PG id 而整页失败。
	guids := make([]int64, 0, len(items))
	for _, it := range items {
		if g, perr := strconv.ParseInt(it.ItemGUID, 10, 64); perr == nil {
			guids = append(guids, g)
		}
	}
	ruleMap := map[int64]ParamRuleItem{}
	if s.judgeAdapter.HasBackend() && len(guids) > 0 {
		// parentGUID=0：仅按 ji.GUID 取规则；回显失败则降级为仅 GUID+备注
		if rules, err := s.judgeAdapter.ParamRulesByItemGUIDs(ctx, row.StyleCode, 0, guids); err == nil {
			for _, r := range rules {
				ruleMap[r.ItemGUID] = r
			}
		}
	}

	for _, it := range items {
		dto := ConfigItemDetailDTO{
			ItemGUID: it.ItemGUID,
			Remark:   it.Remark,
			Values:   map[string]string{},
		}
		if g, perr := strconv.ParseInt(it.ItemGUID, 10, 64); perr == nil {
			if r, ok := ruleMap[g]; ok {
				dto.Exists = true
				dto.ParaCode = r.ParaCode
				dto.ParaName = r.ParaName
				dto.ParaUnit = r.ParaUnit
				dto.ParaClassGUID = r.ParaClassGUID
				dto.AlgorithmGUID = r.AlgorithmGUID
				dto.AlgorithmName = r.AlgorithmName
				dto.JudgeGUID = r.JudgeGUID
				dto.JudgeCode = r.JudgeCode
				dto.CmdCode = r.CmdCode
				dto.CmdName = r.CmdName
				dto.Timeout = r.Timeout
				dto.IsEftSeq = r.IsEftSeq
				dto.PrenexFlag = r.PrenexFlag
				dto.Values = r.Values
				dto.ItemDesc = r.ItemDesc
				dto.OrderBy = r.OrderBy
			}
		}
		list = append(list, dto)
	}
	return list, nil
}

// SaveItems 全量覆盖保存勾选项，返回保存条数
func (s *Service) SaveItems(ctx context.Context, configID int64, items []ConfigItemDTO) (int, error) {
	row, err := s.repo.GetConfig(ctx, configID)
	if err != nil {
		return 0, err
	}
	if row == nil {
		return 0, newValidationError("配置不存在: %d", configID)
	}
	if len(items) > MaxBatchItems {
		return 0, newValidationError("单次保存不超过 %d 条", MaxBatchItems)
	}
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if item.ItemGUID == "" {
			return 0, newValidationError("勾选项 itemGUID 不能为空")
		}
		if utf8.RuneCountInString(item.Remark) > MaxRemarkLen {
			return 0, newValidationError("备注不超过 %d 字", MaxRemarkLen)
		}
		if seen[item.ItemGUID] {
			return 0, newValidationError("勾选项重复: %s", item.ItemGUID)
		}
		seen[item.ItemGUID] = true
	}
	if err := s.repo.ReplaceItems(ctx, configID, items); err != nil {
		return 0, err
	}
	return len(items), nil
}

// BulkAddItems 一键批量添加勾选项（服务端按条件查规则 GUID 全集后写入，立即生效）。
// 幂等：已存在项跳过（ON CONFLICT DO NOTHING）。不走客户端全量覆盖保存路径，不受 MaxBatchItems 限制。
func (s *Service) BulkAddItems(ctx context.Context, configID int64, req BulkAddRequest) (*BulkAddResultDTO, error) {
	row, err := s.repo.GetConfig(ctx, configID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, newValidationError("配置不存在: %d", configID)
	}
	if !s.judgeAdapter.HasBackend() {
		return nil, newValidationError("judge 模块不可用（SQL Server 未启用），无法批量添加规则")
	}
	sat, err := resolveSatIDs(s.judgeDB, row.ParentGUID, row.SatelliteName, row.StyleCode)
	if err != nil {
		return nil, newValidationError("%s", err.Error())
	}
	pgGUID := sat.JudgeParentGUID

	// 按配置绑定卫星 + 请求条件查匹配规则 GUID 全集（keyword/paraClassGUID 可组合，均空=全集）
	ids, err := s.judgeAdapter.ParamRuleIDs(ctx,row.StyleCode, pgGUID, req.Keyword, req.ParaClassGUID)
	if err != nil {
		return nil, fmt.Errorf("查询匹配规则失败: %w", err)
	}
	total := len(ids)
	if total == 0 {
		return &BulkAddResultDTO{Added: 0, Skipped: 0, Total: 0}, nil
	}

	guids := make([]string, 0, total)
	for _, id := range ids {
		guids = append(guids, strconv.FormatInt(id, 10))
	}
	added, err := s.repo.AddItems(ctx, configID, guids)
	if err != nil {
		return nil, err
	}
	return &BulkAddResultDTO{Added: added, Skipped: total - added, Total: total}, nil
}

// ===== 定时任务 =====

func (s *Service) toTaskDTO(t *taskRow) *TaskDTO {
	if t == nil {
		return &TaskDTO{Exists: false}
	}
	dto := &TaskDTO{
		Exists:      true,
		ID:          t.ID,
		ConfigID:    t.ConfigID,
		CronExpr:    t.CronExpr,
		Enabled:     t.Enabled,
		LastStatus:  t.LastStatus.String,
		LastMessage: t.LastMessage.String,
		CreatedAt:   formatTime(t.CreatedAt),
		UpdatedAt:   formatTime(t.UpdatedAt),
	}
	if t.LastRunAt.Valid {
		dto.LastRunAt = formatTime(t.LastRunAt.Time)
	}
	return dto
}

// GetTask 查询配置的任务（无任务返回 Exists=false，不报错）
func (s *Service) GetTask(ctx context.Context, configID int64) (*TaskDTO, error) {
	row, err := s.repo.GetConfig(ctx, configID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, newValidationError("配置不存在: %d", configID)
	}
	task, err := s.repo.GetTaskByConfig(ctx, configID)
	if err != nil {
		return nil, err
	}
	return s.toTaskDTO(task), nil
}

// SaveTask 校验 cron 表达式并 upsert，成功后重建调度
func (s *Service) SaveTask(ctx context.Context, configID int64, req SaveTaskRequest) (*TaskDTO, error) {
	row, err := s.repo.GetConfig(ctx, configID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, newValidationError("配置不存在: %d", configID)
	}
	// 与调度器同源校验（cronParser，scheduler.go）：接受 5 段（分 时 日 月 周）与 6 段（秒 分 时 日 月 周），
	// 秒 0-59 权威拦截（robfig/cron v3.0.1）
	if _, err := cronParser.Parse(req.CronExpr); err != nil {
		return nil, newValidationError("无效的 cron 表达式: %s", req.CronExpr)
	}
	if err := s.repo.UpsertTask(ctx, configID, req.CronExpr, req.Enabled); err != nil {
		return nil, err
	}
	s.reloadScheduler()
	return s.GetTask(ctx, configID)
}

// ListEnabledTasks 供调度器重建条目
func (s *Service) ListEnabledTasks(ctx context.Context) ([]*EnabledTask, error) {
	return s.repo.ListEnabledTasks(ctx)
}

// MarkTaskRunning 标记任务运行中
func (s *Service) MarkTaskRunning(ctx context.Context, configID int64) error {
	return s.repo.UpdateTaskRunInfo(ctx, configID, "running", "")
}

// ===== 执行体（骨架） =====

// ExecuteReport 执行报告：加载算法脚本、同步判读勾选规则并记录运行结果。
func (s *Service) ExecuteReport(ctx context.Context, configID int64, triggerType string) error {
	cfg, err := s.repo.GetConfig(ctx, configID)
	if err != nil {
		return err
	}
	if cfg == nil {
		return fmt.Errorf("配置不存在: %d", configID)
	}
	task, err := s.repo.GetTaskByConfig(ctx, configID)
	if err != nil {
		return err
	}
	if task == nil {
		return fmt.Errorf("任务不存在: configID=%d", configID)
	}

	runID, err := s.repo.InsertRun(ctx, task.ID, configID, triggerType)
	if err != nil {
		return err
	}

	items, err := s.repo.ListItems(ctx, configID)
	if err != nil {
		s.finishRun(ctx, runID, configID, "failed", 0, 0, err.Error())
		return err
	}

	total, err := s.countJudgeRules(ctx, cfg.StyleCode, cfg.ParentGUID, cfg.SatelliteName)
	if err != nil {
		s.finishRun(ctx, runID, configID, "failed", 0, len(items), err.Error())
		return err
	}

	if !s.judgeAdapter.HasBackend() {
		msg := "judge 模块不可用（SQL Server 未启用）"
		s.finishRun(ctx, runID, configID, "failed", total, len(items), msg)
		return fmt.Errorf("%s", msg)
	}

	// 1. 获取当前配置已勾选的规则 GUID 列表
	guids := make([]int64, 0, len(items))
	for _, it := range items {
		if g, err := strconv.ParseInt(it.ItemGUID, 10, 64); err == nil {
			guids = append(guids, g)
		}
	}

	// 2. 查询完整的规则信息（按 itemGUID；过程库用 SERIALNUM）
	// parentGUID 传 0：勾选 GUID 已唯一确定规则。部分型号规则挂在批次级，与卫星 GUID 过滤会得到 0 条。
	sat, err := resolveSatIDs(s.judgeDB, cfg.ParentGUID, cfg.SatelliteName, cfg.StyleCode)
	if err != nil {
		msg := err.Error()
		s.finishRun(ctx, runID, configID, "failed", total, len(items), msg)
		return fmt.Errorf("%s", msg)
	}
	rules, err := s.judgeAdapter.ParamRulesByItemGUIDs(ctx,cfg.StyleCode, 0, guids)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[DailyReport] 获取判读规则失败 configID=%d: %v", configID, err)
		s.finishRun(ctx, runID, configID, "failed", total, len(items), err.Error())
		return err
	}
	if len(rules) == 0 && len(guids) > 0 {
		msg := fmt.Sprintf("勾选 %d 条规则均未在判读库找到（itemGUID 失效或数据源不匹配）", len(guids))
		fmt.Fprintf(os.Stderr, "[DailyReport] %s configID=%d", msg, configID)
		s.finishRun(ctx, runID, configID, "failed", total, len(items), msg)
		return fmt.Errorf("%s", msg)
	}

	// 3. 加载算法脚本（B_ALGORITHM.AlgorithmFun，仅非 NULL/非空）
	algorithms, err := s.judgeAdapter.Algorithms(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[DailyReport] 加载算法列表失败 configID=%d: %v\n", configID, err)
		s.finishRun(ctx, runID, configID, "failed", total, len(items), err.Error())
		return err
	}
	algoMap := buildAlgorithmFunMap(algorithms)

	// 4. 按报告周期从过程库拉取该参数全部点并逐条判读
	periodDays := cfg.PeriodDays
	start, end := reportWindow(periodDays, time.Now())
	runner := paramjudge.NewParamJudgeRunner()
	runner.SetTelemetryFactsProvider(newPeriodFactsProvider(s.tdHistory, s.telemetryCache, sat.TDSatID, start, end))
	if s.tdHistory != nil {
		fmt.Fprintf(os.Stderr, "[DailyReport] 过程库周期判读 configID=%d satSerial=%s window=[%s, %s) days=%d\n",
			configID, sat.TDSatID, start.Format(time.RFC3339), end.Format(time.RFC3339), periodDays)
	}

	remarks := buildItemRemarkMap(items)
	results, passedCnt, failedCnt := judgeParamRules(rules, algoMap, remarks, runner)
	if err := s.repo.InsertRunItems(ctx, runID, results); err != nil {
		fmt.Fprintf(os.Stderr, "[DailyReport] 保存运行明细失败 runID=%d: %v\n", runID, err)
	}

	// 5. 星上软件版本统计快照（配置勾选 + 报告周期内 TD 过程库全部点；不走 Redis）
	verMissing := 0
	verCfgs, verr := s.repo.ListVersionItems(ctx, configID)
	if verr != nil {
		fmt.Fprintf(os.Stderr, "[DailyReport] 加载版本统计配置失败 configID=%d: %v\n", configID, verr)
	} else if len(verCfgs) > 0 {
		verFacts := newPeriodFactsProvider(s.tdHistory, nil, sat.TDSatID, start, end)
		verRows := buildVersionRunRows(verCfgs, verFacts)
		for _, row := range verRows {
			if row.ActualValue == "" {
				verMissing++
			}
		}
		if err := s.repo.InsertRunVersionItems(ctx, runID, verRows); err != nil {
			fmt.Fprintf(os.Stderr, "[DailyReport] 保存版本快照失败 runID=%d: %v\n", runID, err)
		}
	}

	status := "success"
	if failedCnt > 0 {
		status = "failed"
	}

	msg := fmt.Sprintf("规则判读完成：勾选 %d / 全集 %d，正常 %d 条，异常 %d 条", len(items), total, passedCnt, failedCnt)
	if len(verCfgs) > 0 {
		msg += fmt.Sprintf("；版本统计 %d 项", len(verCfgs))
		if verMissing > 0 {
			msg += fmt.Sprintf("（无遥测 %d）", verMissing)
		}
	}
	s.finishRun(ctx, runID, configID, status, total, len(items), msg)
	fmt.Fprintf(os.Stderr, "[DailyReport] 配置 %d（%s）执行完成: %s", configID, cfg.Name, msg)
	return nil
}

// countJudgeRules 查询卫星规则全集总数（PageSize=1 仅取 Total，judge 零改动）
func (s *Service) countJudgeRules(ctx context.Context, styleCode, parentGUID, satelliteName string) (int, error) {
	if !s.judgeAdapter.HasBackend() {
		return 0, fmt.Errorf("judge 模块不可用（SQL Server 未启用）")
	}
	sat, err := resolveSatIDs(s.judgeDB, parentGUID, satelliteName, styleCode)
	if err != nil {
		return 0, err
	}
	resp, err := s.judgeAdapter.ParamRuleList(ctx, ParamRuleListRequest{
		StyleCode:  styleCode,
		ParentGUID: sat.JudgeParentGUID,
		Page:       1,
		PageSize:   1,
	})
	if err != nil {
		return 0, fmt.Errorf("统计规则总数失败: %w", err)
	}
	return int(resp.Total), nil
}

func (s *Service) finishRun(ctx context.Context, runID, configID int64, status string, totalRules, enabledRules int, message string) {
	if err := s.repo.FinishRun(ctx, runID, status, totalRules, enabledRules, message); err != nil {
		fmt.Fprintf(os.Stderr, "[DailyReport] 结束运行记录失败: %v", err)
	}
	if err := s.repo.UpdateTaskRunInfo(ctx, configID, status, message); err != nil {
		fmt.Fprintf(os.Stderr, "[DailyReport] 回写任务状态失败: %v", err)
	}
}

// ===== 运行记录 =====

func (s *Service) toRunDTO(r *runRow) *RunDTO {
	if r == nil {
		return nil
	}
	dto := &RunDTO{
		ID:            r.ID,
		TaskID:        r.TaskID,
		ConfigID:      r.ConfigID,
		ConfigName:    r.ConfigName,
		SatelliteName: r.SatelliteName,
		StyleCode:     r.StyleCode,
		ParentGUID:    r.ParentGUID,
		TriggerType:   r.TriggerType,
		StartedAt:     formatTime(r.StartedAt),
		Status:        r.Status,
		TotalRules:    r.TotalRules,
		EnabledRules:  r.EnabledRules,
		Conclusion:    r.Conclusion,
	}
	if r.FinishedAt.Valid {
		dto.FinishedAt = formatTime(r.FinishedAt.Time)
	}
	if r.Message.Valid {
		dto.Message = r.Message.String
	}
	return dto
}

// ListRuns 列出报告运行记录（configID=0 表示全部）
func (s *Service) ListRuns(ctx context.Context, configID int64, limit int) ([]*RunDTO, error) {
	rows, err := s.repo.ListRuns(ctx, configID, limit)
	if err != nil {
		return nil, err
	}
	list := make([]*RunDTO, 0, len(rows))
	for _, r := range rows {
		list = append(list, s.toRunDTO(r))
	}
	return list, nil
}

// GetRun 查询单条运行记录（不存在返回 nil）
func (s *Service) GetRun(ctx context.Context, runID int64) (*RunDTO, error) {
	row, err := s.repo.GetRun(ctx, runID)
	if err != nil || row == nil {
		return nil, err
	}
	return s.toRunDTO(row), nil
}

// DeleteRun 删除报告运行记录（进行中不可删）
func (s *Service) DeleteRun(ctx context.Context, runID int64) error {
	row, err := s.repo.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if row == nil {
		return newValidationError("运行记录不存在: %d", runID)
	}
	if row.Status == "running" {
		return newValidationError("报告正在运行中，无法删除")
	}
	return s.repo.DeleteRun(ctx, runID)
}

// SaveRun 保存报告结论与明细备注（进行中不可保存）
func (s *Service) SaveRun(ctx context.Context, runID int64, req SaveRunRequest) (*RunDTO, int, error) {
	row, err := s.repo.GetRun(ctx, runID)
	if err != nil {
		return nil, 0, err
	}
	if row == nil {
		return nil, 0, newValidationError("运行记录不存在: %d", runID)
	}
	if row.Status == "running" {
		return nil, 0, newValidationError("报告正在运行中，请完成后再保存")
	}

	conclusion := strings.TrimSpace(req.Conclusion)
	if utf8.RuneCountInString(conclusion) > MaxConclusionLen {
		return nil, 0, newValidationError("结论不超过 %d 字", MaxConclusionLen)
	}

	seen := make(map[string]struct{}, len(req.ItemRemarks))
	remarks := make([]SaveRunItemRemarkDTO, 0, len(req.ItemRemarks))
	for _, it := range req.ItemRemarks {
		guid := strings.TrimSpace(it.ItemGUID)
		if guid == "" {
			return nil, 0, newValidationError("itemGUID 不能为空")
		}
		if _, ok := seen[guid]; ok {
			return nil, 0, newValidationError("itemGUID 重复: %s", guid)
		}
		seen[guid] = struct{}{}
		remark := strings.TrimSpace(it.Remark)
		if utf8.RuneCountInString(remark) > MaxRemarkLen {
			return nil, 0, newValidationError("备注不超过 %d 字", MaxRemarkLen)
		}
		remarks = append(remarks, SaveRunItemRemarkDTO{ItemGUID: guid, Remark: remark})
	}

	if err := s.repo.UpdateRunConclusion(ctx, runID, conclusion); err != nil {
		return nil, 0, err
	}
	updated, err := s.repo.UpdateRunItemRemarks(ctx, runID, remarks)
	if err != nil {
		return nil, 0, err
	}
	dto, err := s.GetRun(ctx, runID)
	if err != nil {
		return nil, 0, err
	}
	return dto, updated, nil
}

func (s *Service) toRunItemDTO(row runItemRow) *RunItemDTO {
	dto := &RunItemDTO{
		ItemGUID:      row.ItemGUID,
		ParaCode:      row.ParaCode,
		ParaName:      row.ParaName,
		ParaUnit:      row.ParaUnit,
		CmdCode:       row.CmdCode,
		CmdName:       row.CmdName,
		AlgorithmName: row.AlgorithmName,
		Values:        map[string]string{},
		Remark:        row.Remark,
		ActualValue:   row.ActualValue,
		Passed:        row.Passed,
		Message:       row.Message,
		EventTime:     row.EventTime,
	}
	if len(row.ValuesJSON) > 0 {
		_ = json.Unmarshal(row.ValuesJSON, &dto.Values)
	}
	if dto.Values == nil {
		dto.Values = map[string]string{}
	}
	// 历史运行记录可能未落库实测值，读取时用最新遥测缓存补全
	if dto.ActualValue == "" && s.telemetryCache != nil {
		codes := []string{row.ParaCode}
		if v := dto.Values["VALUE01"]; v != "" && v != row.ParaCode {
			codes = append(codes, v)
		}
		for _, code := range codes {
			if v, ok := s.telemetryCache.Get(code); ok {
				dto.ActualValue = v
				break
			}
		}
	}
	return dto
}

// ListRunItems 查询运行判读明细
func (s *Service) ListRunItems(ctx context.Context, runID int64) ([]*RunItemDTO, error) {
	rows, err := s.repo.ListRunItems(ctx, runID)
	if err != nil {
		return nil, err
	}
	list := make([]*RunItemDTO, 0, len(rows))
	for _, row := range rows {
		list = append(list, s.toRunItemDTO(row))
	}
	return list, nil
}

// ListRunVersionItems 查询运行版本统计快照
func (s *Service) ListRunVersionItems(ctx context.Context, runID int64) ([]RunVersionItemDTO, error) {
	return s.repo.ListRunVersionItems(ctx, runID)
}

// ===== 星上软件版本统计勾选项 =====

func normalizeSoftwareCategory(cat string) (string, error) {
	c := strings.TrimSpace(cat)
	switch c {
	case "", SoftwareCategoryCPU, SoftwareCategoryFPGA:
		return c, nil
	default:
		return "", newValidationError("softwareCategory 仅支持空值、%s、%s", SoftwareCategoryCPU, SoftwareCategoryFPGA)
	}
}

// ListVersionItems 查询配置的版本统计项
func (s *Service) ListVersionItems(ctx context.Context, configID int64) ([]VersionItemDTO, error) {
	row, err := s.repo.GetConfig(ctx, configID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, newValidationError("配置不存在: %d", configID)
	}
	return s.repo.ListVersionItems(ctx, configID)
}

// SaveVersionItems 全量覆盖保存版本统计项，返回保存条数
func (s *Service) SaveVersionItems(ctx context.Context, configID int64, items []VersionItemDTO) (int, error) {
	row, err := s.repo.GetConfig(ctx, configID)
	if err != nil {
		return 0, err
	}
	if row == nil {
		return 0, newValidationError("配置不存在: %d", configID)
	}
	if len(items) > MaxVersionItems {
		return 0, newValidationError("版本统计项不超过 %d 条", MaxVersionItems)
	}

	seen := make(map[string]struct{}, len(items))
	normalized := make([]VersionItemDTO, 0, len(items))
	for i, it := range items {
		code := strings.TrimSpace(it.ParaCode)
		if code == "" {
			return 0, newValidationError("第 %d 项 paraCode 不能为空", i+1)
		}
		if _, dup := seen[code]; dup {
			return 0, newValidationError("paraCode 重复: %s", code)
		}
		seen[code] = struct{}{}

		cat, cerr := normalizeSoftwareCategory(it.SoftwareCategory)
		if cerr != nil {
			return 0, cerr
		}
		paraName := strings.TrimSpace(it.ParaName)
		softName := strings.TrimSpace(it.SoftwareName)
		if softName == "" {
			softName = DefaultSoftwareName(code, paraName)
		}
		if len([]rune(softName)) > MaxSoftwareNameLen {
			return 0, newValidationError("softwareName 不超过 %d 字", MaxSoftwareNameLen)
		}
		remark := strings.TrimSpace(it.Remark)
		if len([]rune(remark)) > MaxRemarkLen {
			return 0, newValidationError("remark 不超过 %d 字", MaxRemarkLen)
		}
		if cat == "" {
			cat = InferSoftwareCategory(paraName)
			if cat == "" {
				cat = InferSoftwareCategory(softName)
			}
		}
		sortOrder := it.SortOrder
		if sortOrder <= 0 {
			sortOrder = i + 1
		}
		normalized = append(normalized, VersionItemDTO{
			ParaCode:         code,
			ParaName:         paraName,
			SoftwareName:     softName,
			SoftwareCategory: cat,
			Remark:           remark,
			SortOrder:        sortOrder,
		})
	}

	if err := s.repo.ReplaceVersionItems(ctx, configID, normalized); err != nil {
		return 0, err
	}
	return len(normalized), nil
}
