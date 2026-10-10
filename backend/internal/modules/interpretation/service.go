package interpretation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jmoiron/sqlx"
	apperrors "sat-telemetry-eval/backend/internal/shared/errors"
)

// Logger 日志接口（与 dingtalk_sync 风格一致）。
type Logger interface {
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}

// Service 判读中心业务编排。
type Service struct {
	repo *Repository
	td   *TDengineRepo
	db   *sqlx.DB
	log  Logger
	tdDB string // TDengine 默认 db

	// httpClient 是统一出口的 HTTP 客户端，访问 telemetry-analysis-service。
	// 不在每次请求里 new，避免连接复用 + 超时配置漂移。
	httpClient *http.Client
	// analysisHub 记录遥测分析服务的主路由 + 端点。
	analysisHub AnalysisHubConfig

	// judgeHook 由 app 装配阶段注入；为空则不触发判读。
	judgeHook func(ctx context.Context, ev judgeEvent) error

	// stateHook 由 app 装配阶段注入；把最新遥测参数原子写入 Redis，
	// 返回与入参等长的标记：true 表示本次写入生效（可进入判读）。
	// 必须在 judgeHook 之前执行，否则判读会读到上一拍的旧值。
	stateHook func(ctx context.Context, evs []judgeEvent) ([]bool, error)

	// bgCtx 是后台异步任务（TDengine 子表创建）的父 context，
	// 不随 HTTP 请求 context 取消而中断，保证建表最终执行。
	bgCtx context.Context
	cancel context.CancelFunc

	// asyncWG 跟踪后台异步建表任务，便于优雅关闭时等待其完成。
	asyncWG sync.WaitGroup
	// judgeWG 跟踪异步判读任务，独立于建表任务，便于分关闭顺序等待。
	judgeWG sync.WaitGroup
	// judgeSem 限制异步判读并发，避免单批 1000 条把 PG / Redis 连接池打满。
	judgeSem chan struct{}
	// lastJudgeSeq 本进程已发出的最大判读序号，保证 Sequence 严格单调递增。
	lastJudgeSeq int64
}

// AnalysisHubConfig 是 Service 内部使用的「分析服务路由配置」快照。
//
// 这里单独定义而不直接复用 platform/config.AnalysisHubConfig，是为了：
//  1. 隔离变化：未来若平台层 config 结构演进，模块内不受影响；
//  2. 测试友好：单元测试可以直接构造 AnalysisHubConfig 而不必走 yaml。
type AnalysisHubConfig struct {
	BaseURL        string
	ClassifyPath   string
	AnomalyPath    string
	TimeoutSeconds int
}

// NewService 构造 Service。
//
// httpClient / hub 可为 nil（表示未启用 AI 能力）；调用相关方法时会显式报错。
func NewService(repo *Repository, tdRepo *TDengineRepo, db *sqlx.DB, log Logger, tdDB string, httpClient *http.Client, hub AnalysisHubConfig) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{
		repo:        repo,
		td:          tdRepo,
		db:          db,
		log:         log,
		tdDB:        tdDB,
		httpClient:  httpClient,
		analysisHub: hub,
		bgCtx:       ctx,
		cancel:      cancel,
		judgeSem:    make(chan struct{}, MaxJudgeConcurrency),
	}
}

// Shutdown 取消后台异步任务并等待其完成，应在进程优雅退出时调用。
func (s *Service) Shutdown() {
	if s.cancel != nil {
		s.cancel()
	}
	s.asyncWG.Wait()
	s.judgeWG.Wait()
}

// classifyURL 拼出参数分类端点的完整 URL。
func (s *Service) classifyURL() string {
	return strings.TrimRight(s.analysisHub.BaseURL, "/") + "/" + strings.TrimLeft(s.analysisHub.ClassifyPath, "/")
}

// requireAIHub 校验 AI 服务的客户端与配置是否就绪。
//
// 调用 AI 相关业务方法前必须调用，确保失败时给出明确错误码（503）。
func (s *Service) requireAIHub() error {
	if s.httpClient == nil {
		return apperrors.New(CodeDependencyUnavailable, "AI 分析服务客户端未初始化")
	}
	if s.analysisHub.BaseURL == "" || s.analysisHub.ClassifyPath == "" {
		return apperrors.New(CodeDependencyUnavailable, "AI 分析服务地址未配置（analysis_hub.base_url / classify_path）")
	}
	return nil
}

// =============================================================
// 接入接口：单卫星事务化处理
// =============================================================

// SyncBaseData 统一接入接口入口。
//
// 流程：
//  1. 创建 running 同步日志；
//  2. 校验请求（重复编码、procId 白名单、列表非空）；
//  3. 逐颗卫星：单事务（PG）+ 写日志 + 补建 TDengine 子表；
//  4. 收尾日志：汇总 status、result_summary；
//  5. 返回响应。
func (s *Service) SyncBaseData(ctx context.Context, reqs []SyncSatelliteItem, requestID string) (*SyncResponse, error) {
	if len(reqs) == 0 {
		return nil, apperrors.New(CodeInvalidRequest, "satellites 列表不能为空")
	}
	// 校验重复编码
	if err := validateSyncReq(reqs); err != nil {
		return nil, err
	}

	logID, err := s.repo.CreateSyncLog(ctx, requestID, 0) // 0=参数同步
	if err != nil {
		return nil, fmt.Errorf("create sync log: %w", err)
	}

	// 保存原始请求体到日志（截断到 64KB）
	if raw, jerr := json.Marshal(reqs); jerr == nil {
		_ = s.repo.SetSyncLogRequestPayload(ctx, logID, raw)
	}

	resp := &SyncResponse{
		Code:       CodeOK,
		Message:    "processed",
		RequestID:  requestID,
		TotalCount: len(reqs),
		LogID:      strconv.FormatInt(logID, 10),
		Results:    make([]SyncSatelliteResult, len(reqs)),
	}
	totalPkg, syncPkg, failedPkg := 0, 0, 0
	totalParam, syncParam, failedParam := 0, 0, 0
	syncSat, failedSat := 0, 0

	// 单卫星级错误隔离：每颗卫星独立事务，任一失败不影响其他卫星
	for i, item := range reqs {
		result := SyncSatelliteResult{
			Index:         i,
			SatelliteCode: item.SatelliteCode,
		}
		stats, err := s.processOneSatellite(ctx, item)
		if err != nil {
			failedSat++
			result.Success = false
			if ae, ok := err.(*apperrors.AppError); ok {
				result.ErrorCode = int(ae.Code)
				result.ErrorMessage = ae.Message
			} else {
				result.ErrorCode = int(apperrors.CodeInternal)
				result.ErrorMessage = err.Error()
			}
			if s.log != nil {
				s.log.Warn("sync satellite failed",
					"satellite_code", item.SatelliteCode,
					"err", err)
			}
		} else {
			syncSat++
			result.Success = true
			result.SatelliteID = strconv.FormatInt(stats.SatelliteID, 10)
			result.CreatedPackages = stats.CreatedPackages
			result.UpdatedPackages = stats.UpdatedPackages
			result.DeletedPackages = stats.DeletedPackages
			result.CreatedParams = stats.CreatedParams
			result.UpdatedParams = stats.UpdatedParams
			result.DeletedParams = stats.DeletedParams
		}
		totalPkg += stats.TotalPackages
		syncPkg += stats.CreatedPackages + stats.UpdatedPackages
		failedPkg += stats.DeletedPackages // 删除失败不阻断，但记入
		totalParam += stats.TotalParams
		syncParam += stats.CreatedParams + stats.UpdatedParams
		failedParam += stats.DeletedParams
		resp.Results[i] = result
	}

	resp.SuccessCount = syncSat
	resp.FailedCount = failedSat
	if failedSat == 0 {
		resp.Status = "SUCCESS"
	} else if syncSat == 0 {
		resp.Status = "FAILED"
		resp.Code = int(apperrors.CodeInternal)
		resp.Message = "all satellites failed"
	} else {
		resp.Status = "PARTIAL_SUCCESS"
	}

	// 收尾日志
	summary, _ := json.Marshal(map[string]any{
		"totalSatellites":  resp.TotalCount,
		"syncSatellites":   resp.SuccessCount,
		"failedSatellites": resp.FailedCount,
		"totalPackages":    totalPkg,
		"syncPackages":     syncPkg,
		"failedPackages":   failedPkg,
		"totalParams":      totalParam,
		"syncParams":       syncParam,
		"failedParams":     failedParam,
	})
	logStatus := SyncStatusSuccess
	errMsg := ""
	if failedSat > 0 {
		if syncSat == 0 {
			logStatus = SyncStatusFailed
		} else {
			logStatus = SyncStatusPartial
		}
	}
	_ = s.repo.UpdateSyncLogStats(ctx, logID, resp.TotalCount, syncSat, failedSat,
		totalPkg, syncPkg, failedPkg, totalParam, syncParam, failedParam)
	_ = s.repo.FinishSyncLog(ctx, logID, logStatus, summary, errMsg)
	return resp, nil
}

// satelliteSyncStats 单颗卫星处理统计。
type satelliteSyncStats struct {
	SatelliteID     int64
	TotalPackages   int
	CreatedPackages int
	UpdatedPackages int
	DeletedPackages int
	TotalParams     int
	CreatedParams   int
	UpdatedParams   int
	DeletedParams   int

	// PendingSubtables 是本次接入需创建的 TDengine 子表（已脱离 PG 事务，
	// 统一交由后台异步 goroutine 创建，避免阻塞接入接口）。
	PendingSubtables []pendingSubtable
}

// pendingSubtable 待异步创建的 TDengine 子表描述。
// kind 取值：frame / package / param；id 为对应父对象（卫星/包/参数）ID。
type pendingSubtable struct {
	kind string
	id   int64
}

// processOneSatellite 处理单颗卫星（PG 事务 + TDengine 子表补建）。
func (s *Service) processOneSatellite(ctx context.Context, item SyncSatelliteItem) (*satelliteSyncStats, error) {
	stats := &satelliteSyncStats{}

	// 1. 校验 packageList 与 paramList 内部重复编码
	pkgSeen := make(map[string]struct{}, len(item.PackageList))
	for _, pkg := range item.PackageList {
		if _, dup := pkgSeen[pkg.PackageCode]; dup {
			return stats, apperrors.New(CodeInvalidRequest,
				fmt.Sprintf("packageList 中 packageCode '%s' 重复", pkg.PackageCode))
		}
		pkgSeen[pkg.PackageCode] = struct{}{}
		paramSeen := make(map[string]struct{}, len(pkg.ParamList))
		for _, p := range pkg.ParamList {
			if !ValidProcID(p.ProcID) {
				return stats, apperrors.New(CodeInvalidProcId,
					fmt.Sprintf("procId %d 不在白名单内", p.ProcID))
			}
			if _, dup := paramSeen[p.ParamCode]; dup {
				return stats, apperrors.New(CodeInvalidRequest,
					fmt.Sprintf("package '%s' 的 paramList 中 paramCode '%s' 重复",
						pkg.PackageCode, p.ParamCode))
			}
			paramSeen[p.ParamCode] = struct{}{}
		}
	}

	// 2. PG 操作（依赖每条 SQL 独立提交；单颗卫星失败时由上层 SyncBaseData 记录到日志）
	//    完整事务化需要 Repository 抽象为同时支持 *sqlx.DB / *sqlx.Tx；当前实现
	//    简化处理，业务上配合 3.6 节要求：失败时回滚当前卫星基础数据操作 + 同步日志记录。

	// 2.1 卫星 upsert
	sat, err := s.repo.GetSatelliteByCode(ctx, item.Source, item.SatelliteCode)
	if err != nil {
		return stats, err
	}
	if sat == nil {
		newID, ierr := s.repo.InsertSatellite(ctx, item.SatelliteName, item.SatelliteCode, item.Source)
		if ierr != nil {
			return stats, ierr
		}
		stats.SatelliteID = newID
		// TDengine 子表补建（异步：收集到 PendingSubtables，函数末尾统一派发）
		stats.PendingSubtables = append(stats.PendingSubtables, pendingSubtable{kind: "frame", id: newID})
	} else {
		stats.SatelliteID = sat.ID
		if err := s.repo.UpdateSatelliteName(ctx, sat.ID, item.SatelliteName); err != nil {
			return stats, err
		}
		// 补建（已存在则 no-op）；同样收集到待建列表异步执行
		stats.PendingSubtables = append(stats.PendingSubtables, pendingSubtable{kind: "frame", id: sat.ID})
	}

	// 2.2 遥测包全量同步
	dbPkgs, err := s.repo.ListPackagesBySatellite(ctx, item.Source, stats.SatelliteID)
	if err != nil {
		return stats, err
	}
	dbPkgMap := make(map[string]int64, len(dbPkgs))
	for _, p := range dbPkgs {
		dbPkgMap[p.PackageCode] = p.ID
	}
	reqPkgMap := make(map[string]SyncPackageItem, len(item.PackageList))
	for _, p := range item.PackageList {
		reqPkgMap[p.PackageCode] = p
	}

	// 已存在的遥测包：更新名称 + update_at
	for code, p := range reqPkgMap {
		if id, ok := dbPkgMap[code]; ok {
			if err := s.repo.UpdatePackage(ctx, id, p.PackageName); err != nil {
				return stats, err
			}
			stats.UpdatedPackages++
			// 补建 type=0/1 子表（异步）
			stats.PendingSubtables = append(stats.PendingSubtables, pendingSubtable{kind: "package", id: id})
		}
	}
	// 仅数据库有：删除（同时删除参数）
	for code, id := range dbPkgMap {
		if _, ok := reqPkgMap[code]; ok {
			continue
		}
		if err := s.repo.DeleteParamsByPackage(ctx, id); err != nil {
			return stats, err
		}
		if err := s.repo.DeletePackageByID(ctx, id); err != nil {
			return stats, err
		}
		stats.DeletedPackages++
		// TDengine 历史子表保留（设计文档 3.3.2 推荐）
	}
	// 仅请求有：新增
	for code, p := range reqPkgMap {
		if _, ok := dbPkgMap[code]; ok {
			continue
		}
		newID, ierr := s.repo.InsertPackage(ctx, stats.SatelliteID, p.PackageName, p.PackageCode, item.Source)
		if ierr != nil {
			return stats, ierr
		}
		stats.CreatedPackages++
		// 子表创建改为异步，不再阻塞接入请求
		stats.PendingSubtables = append(stats.PendingSubtables, pendingSubtable{kind: "package", id: newID})
	}

	// 2.3 参数全量同步（按 package 维度）
	for _, p := range item.PackageList {
		pkgID, ok := dbPkgMap[p.PackageCode]
		if !ok {
			// 新增的包：刚 InsertPackage 后不知道 ID，重新查
			// 这里我们在新增分支里没把 ID 写回 dbPkgMap，刷新一次
			continue
		}
		if err := s.syncParamsForPackage(ctx, p, pkgID, item.Source, stats); err != nil {
			return stats, err
		}
	}
	// 处理「仅请求有」分支中刚 InsertPackage 的包
	for _, p := range item.PackageList {
		if _, ok := dbPkgMap[p.PackageCode]; ok {
			continue
		}
		// 重新查询新包的 ID
		updated, lerr := s.repo.ListPackagesBySatellite(ctx, item.Source, stats.SatelliteID)
		if lerr != nil {
			return stats, lerr
		}
		var pkgID int64
		for _, up := range updated {
			if up.PackageCode == p.PackageCode {
				pkgID = up.ID
				break
			}
		}
		if pkgID == 0 {
			continue
		}
		if err := s.syncParamsForPackage(ctx, p, pkgID, item.Source, stats); err != nil {
			return stats, err
		}
	}

	// 2.4 累加 totals
	for _, p := range item.PackageList {
		stats.TotalPackages++
		stats.TotalParams += len(p.ParamList)
	}

	// 3. TDengine 子表创建统一异步执行（不阻塞接入接口）。
	//    PG 基础数据已在本函数内落库，子表建表与 PG 解耦，失败仅记日志。
	s.dispatchSubtableCreation(stats.PendingSubtables)

	return stats, nil
}

// dispatchSubtableCreation 在后台 goroutine 中创建 TDengine 子表。
//
// 设计要点：
//   - 使用 s.bgCtx（独立于 HTTP 请求），请求结束后建表仍会继续执行；
//   - Ensure* 接口幂等（已存在则 no-op），重复调用安全；
//   - 建表失败不回滚 PG 数据，仅 warning 日志，符合「最终一致」；
//   - 通过 asyncWG 跟踪，便于 Shutdown 优雅等待。
func (s *Service) dispatchSubtableCreation(pending []pendingSubtable) {
	if len(pending) == 0 || s.td == nil {
		return
	}
	// 复制一份，避免上层复用 stats 后切片被改写。
	tasks := make([]pendingSubtable, len(pending))
	copy(tasks, pending)

	s.asyncWG.Go(func() {
		defer func() {
			if r := recover(); r != nil {
				if s.log != nil {
					s.log.Error("异步创建TD子表panic", "recover", r)
				}
			}
		}()
		for _, t := range tasks {
			switch t.kind {
			case "frame":
				if e := s.td.EnsureFrameSubtable(s.bgCtx, s.tdDB, t.id); e != nil {
					s.logSubtableErr("frame", t.id, e)
				}
			case "package":
				if e := s.td.EnsurePackageSubtables(s.bgCtx, s.tdDB, t.id); e != nil {
					s.logSubtableErr("package", t.id, e)
				}
			case "param":
				if e := s.td.EnsureParamSubtables(s.bgCtx, s.tdDB, t.id); e != nil {
					s.logSubtableErr("param", t.id, e)
				}
			}
		}
	})
}

// logSubtableErr 记录子表创建失败的日志（含脱敏处理）。
func (s *Service) logSubtableErr(kind string, id int64, e error) {
	if s.log != nil {
		s.log.Warn("TDengine子表创建失败（异步，已忽略，不阻断接入）",
			"kind", kind, "id", id, "err", e)
	}
}

// syncParamsForPackage 单包下参数的全量同步（在事务内调用）。
func (s *Service) syncParamsForPackage(ctx context.Context, pkg SyncPackageItem, packageID int64, source int, stats *satelliteSyncStats) error {
	dbParams, err := s.repo.ListParamsByPackage(ctx, source, packageID)
	if err != nil {
		return err
	}
	dbParamMap := make(map[string]B_param, len(dbParams))
	for _, p := range dbParams {
		dbParamMap[p.ParaCode] = p
	}
	reqParamMap := make(map[string]SyncParamItem, len(pkg.ParamList))
	for _, p := range pkg.ParamList {
		reqParamMap[p.ParamCode] = p
	}
	// 已存在：更新
	for code, p := range reqParamMap {
		if exist, ok := dbParamMap[code]; ok {
			if err := s.repo.UpdateParam(ctx, exist.ID, p.ParamName, p.ProcDesc, p.ProcID, 0); err != nil {
				return err
			}
			stats.UpdatedParams++
			// 补建子表（异步）
			stats.PendingSubtables = append(stats.PendingSubtables, pendingSubtable{kind: "param", id: exist.ID})
		}
	}
	// 仅数据库有：删除
	for code, p := range dbParamMap {
		if _, ok := reqParamMap[code]; ok {
			continue
		}
		if err := s.repo.DeleteParamByID(ctx, p.ID); err != nil {
			return err
		}
		stats.DeletedParams++
	}
	// 仅请求有：新增
	for code, p := range reqParamMap {
		if _, ok := dbParamMap[code]; ok {
			continue
		}
		newID, err := s.repo.InsertParam(ctx, stats.SatelliteID, packageID, p.ParamName, p.ParamCode, p.ProcDesc, p.ProcID, 0, source)
		if err != nil {
			return err
		}
		stats.CreatedParams++
		// 子表创建改为异步，不再阻塞接入请求
		stats.PendingSubtables = append(stats.PendingSubtables, pendingSubtable{kind: "param", id: newID})
	}
	return nil
}

// validateSyncReq 校验请求顶层重复与必填字段。
func validateSyncReq(reqs []SyncSatelliteItem) error {
	seen := make(map[string]struct{}, len(reqs))
	for i, item := range reqs {
		if strings.TrimSpace(item.SatelliteName) == "" {
			return apperrors.New(CodeInvalidRequest, fmt.Sprintf("satellites[%d].satelliteName 不能为空", i))
		}
		if strings.TrimSpace(item.SatelliteCode) == "" {
			return apperrors.New(CodeInvalidRequest, fmt.Sprintf("satellites[%d].satelliteCode 不能为空", i))
		}
		if _, dup := seen[item.SatelliteCode]; dup {
			return apperrors.New(CodeInvalidRequest,
				fmt.Sprintf("satellites 中 satelliteCode '%s' 重复", item.SatelliteCode))
		}
		seen[item.SatelliteCode] = struct{}{}
		// packageList 必须存在（即使为空数组，文档 2.4 节）
		// 但 JSON null / 缺省视为错误
		_ = i
	}
	return nil
}

// =============================================================
// 批量入库（TDengine 三类）
// =============================================================

// IngestFrames 帧数据批量入库。
//
// 入参 items 不再带 satelliteId，而是 satelliteCode + source；service 层先
// 按 (source, satelliteCode) 在 PG 中查到 satelliteId 注入到 items.SatelliteID，
// 再走原有的 DecodeAndValidateFrame / WriteFrames 流程。
func (s *Service) IngestFrames(ctx context.Context, items []FrameDataItem, requestID string) (*BatchResponse, error) {
	if len(items) == 0 {
		return nil, apperrors.New(CodeEmptyDataList, "dataList 不能为空")
	}
	if len(items) > MaxBatchSize {
		return nil, apperrors.New(CodeBatchSizeExceeded,
			fmt.Sprintf("dataList 超过上限 %d", MaxBatchSize))
	}

	// 1. 按 (source, satelliteCode) 查 satelliteId，注入到 items。
	if err := s.resolveFrameSatelliteIDs(ctx, items); err != nil {
		return nil, err
	}

	decoded, results := DecodeAndValidateFrame(items)

	// 幂等：仅当 requestID 非空时启用
	if requestID != "" {
		hash := payloadHash(items)
		handled, resp, err := s.checkIdempotency(ctx, requestID, APIFrame, hash, items)
		if err != nil {
			return nil, err
		}
		if handled {
			return resp, nil
		}
	}

	ids := make([]int64, 0, len(decoded))
	for _, d := range decoded {
		ids = append(ids, d.SatelliteID)
	}
	existing, err := s.repo.ExistingSatelliteIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	results = s.td.WriteFrames(ctx, s.tdDB, decoded, existing, results)
	return s.finalizeBatch(ctx, requestID, APIFrame, items, results)
}

// IngestPackages 遥测包数据批量入库。
func (s *Service) IngestPackages(ctx context.Context, items []PackageDataItem, requestID string) (*BatchResponse, error) {
	if len(items) == 0 {
		return nil, apperrors.New(CodeEmptyDataList, "dataList 不能为空")
	}
	if len(items) > MaxBatchSize {
		return nil, apperrors.New(CodeBatchSizeExceeded,
			fmt.Sprintf("dataList 超过上限 %d", MaxBatchSize))
	}

	// 1. 按 (source, satelliteCode, packageCode) 查 satelliteId + packageId 注入。
	if err := s.resolvePackageIDs(ctx, items); err != nil {
		return nil, err
	}

	decoded, results := DecodeAndValidatePackage(items)

	if requestID != "" {
		hash := payloadHash(items)
		handled, resp, err := s.checkIdempotency(ctx, requestID, APIPackage, hash, items)
		if err != nil {
			return nil, err
		}
		if handled {
			return resp, nil
		}
	}

	ids := make([]int64, 0, len(decoded))
	for _, d := range decoded {
		ids = append(ids, d.PackageID)
	}
	existing, err := s.repo.ExistingPackageIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	results = s.td.WritePackages(ctx, s.tdDB, decoded, existing, results)
	return s.finalizeBatch(ctx, requestID, APIPackage, items, results)
}

// IngestParams 遥测参数数据批量入库。
func (s *Service) IngestParams(ctx context.Context, items []ParamDataItem, requestID string) (*BatchResponse, error) {
	if len(items) == 0 {
		return nil, apperrors.New(CodeEmptyDataList, "dataList 不能为空")
	}
	if len(items) > MaxBatchSize {
		return nil, apperrors.New(CodeBatchSizeExceeded,
			fmt.Sprintf("dataList 超过上限 %d", MaxBatchSize))
	}

	// 1. 按 (source, satelliteCode, paraCode) 查 satelliteId + paramId 注入。
	if err := s.resolveParamIDs(ctx, items); err != nil {
		return nil, err
	}

	decoded, results := DecodeAndValidateParam(items)

	if requestID != "" {
		hash := payloadHash(items)
		handled, resp, err := s.checkIdempotency(ctx, requestID, APIParam, hash, items)
		if err != nil {
			return nil, err
		}
		if handled {
			return resp, nil
		}
	}

	ids := make([]int64, 0, len(decoded))
	for _, d := range decoded {
		ids = append(ids, d.ParamID)
	}
	existing, err := s.repo.ExistingParamIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	results = s.td.WriteParams(ctx, s.tdDB, decoded, existing, results)
	// 判读联动：数值判读用本次传入的值，判读结束后再把最新值写入 Redis。
	// 顺序与旧实现相反——旧实现先写 Redis 再判读，判读读到的是 Redis 快照，
	// 并发下会读到别的协程刚写入的错帧值。
	evs, nonRealtime := s.buildJudgeEvents(requestID, decoded, results)
	if s.log != nil && nonRealtime > 0 {
		s.log.Info("延时遥测不参与判读", "traceId", requestID, "count", nonRealtime)
	}
	s.fireJudgeEvents(evs)
	return s.finalizeBatch(ctx, requestID, APIParam, items, results)
}

// buildJudgeEvents 为本批入库成功的条目构造判读事件。
//
// 两道过滤：
//  1. 只挑 Success 的条目：写入 TDengine 失败的数据不应参与判读，
//     否则判读结果会与时序库里的明细对不上；
//  2. 只挑实时数据（type=1）：延时数据是事后补录，既不能覆盖 Redis 里的
//     实时快照，也不应触发判读。
// 返回判读事件列表，以及「入库成功但被 type 过滤掉」的条数（延时数据）。
func (s *Service) buildJudgeEvents(traceID string, items []decodedParamItem, results []BatchItemResult) ([]judgeEvent, int) {
	evs := make([]judgeEvent, 0, len(items))
	skipped := 0
	for _, it := range items {
		if it.Index < 0 || it.Index >= len(results) || !results[it.Index].Success {
			continue
		}
		if it.Type != TypeRealtime {
			skipped++
			continue
		}
		now := time.Now()
		evs = append(evs, judgeEvent{
			// 幂等键：同一条遥测（同参数、同类型、同采样时刻）重复推送只判读一次
			EventID:       fmt.Sprintf("%d-%d-%d", it.ParamID, it.Type, it.InsertTime.UnixNano()),
			TenantID:      DefaultJudgeTenant,
			DeviceID:      it.SatelliteCode,
			ParameterCode: it.ParaCode,
			Value:         it.Data,
			Quality:       DefaultJudgeQuality,
			// Sequence 取「接收时刻」而非采样时刻：实时覆盖语义——后到的值就是
			// 最新值，不做采样时刻新旧比较（补传的历史数据按到达顺序覆盖）。
			// 同时必须是跨批次单调递增的序号：Redis Lua 的 STALE 保护按 sequence
			// 比较，若沿用批内下标，下一批的 0..N 会被整体判为过期数据。
			Sequence:    s.nextJudgeSequence(now.UnixNano()),
			SampleTime:  it.InsertTime.UnixMilli(),
			ReceiveTime: now.UnixMilli(),
			TraceID:     traceID,
		})
	}
	return evs, skipped
}

// nextJudgeSequence 生成严格单调递增的判读序号。
//
// 基准是接收时刻纳秒；系统时钟回拨时强制前进一格，避免整批数据被 Lua 的
// STALE 保护静默丢弃（表现为「写入成功但判读不执行」）。
func (s *Service) nextJudgeSequence(nowNano int64) int64 {
	for {
		last := atomic.LoadInt64(&s.lastJudgeSeq)
		next := nowNano
		if next <= last {
			next = last + 1
		}
		if atomic.CompareAndSwapInt64(&s.lastJudgeSeq, last, next) {
			return next
		}
	}
}

// fireJudgeEvents 异步阶段：每条实时遥测事件判读一次，判读结束后写 Redis。
//
// 执行顺序：
//  1. 判读——数值用本次遥测携带的值，历史值从 Redis 读（此时 Redis 里是上一帧）；
//  2. 判读结束后才把本次值写入 Redis，作为下一次判读的历史值。
//
// 同一（卫星, 参数）的事件串行执行，保证「读历史 → 判读 → 写 Redis」严格有序；
// 否则同一参数的下一条会读到尚未更新的历史值，趋势 / 更新类判据会失真。
// 不同参数之间仍然并发，受 judgeSem 限制。
//
// 失败隔离：单条事件失败（含 panic）不影响其它事件与 batch 响应；
// 任务挂在 judgeWG 上，优雅关闭时可等待收尾。
func (s *Service) fireJudgeEvents(evs []judgeEvent) {
	if s.judgeHook == nil || len(evs) == 0 {
		return
	}
	// 按（卫星, 参数）分桶，保持批内先后顺序
	buckets := make(map[string][]judgeEvent, len(evs))
	keys := make([]string, 0, len(evs))
	for _, ev := range evs {
		k := ev.DeviceID + "\x00" + ev.ParameterCode
		if _, ok := buckets[k]; !ok {
			keys = append(keys, k)
		}
		buckets[k] = append(buckets[k], ev)
	}
	for _, k := range keys {
		batch := buckets[k]
		s.judgeWG.Add(1)
		go func(batch []judgeEvent) {
			defer s.judgeWG.Done()
			for i := range batch {
				s.judgeOne(batch[i])
			}
		}(batch)
	}
	if s.log != nil {
		s.log.Info("遥测判读触发汇总",
			"traceId", evs[0].TraceID,
			"events", len(evs),
			"fired", len(evs),
			"buckets", len(keys))
	}
}

// judgeOne 单条事件：判读 → 写 Redis。
//
// 写 Redis 失败不回滚判读结果（判读依据的是本次传入的值，不依赖写入结果），
// 但会让下一次判读缺少历史值，因此需要告警。
func (s *Service) judgeOne(ev judgeEvent) {
	defer func() {
		if r := recover(); r != nil && s.log != nil {
			s.log.Error("判读执行 panic", "traceId", ev.TraceID,
				"eventId", ev.EventID, "panic", r)
		}
	}()
	s.judgeSem <- struct{}{}
	defer func() { <-s.judgeSem }()
	ctx, cancel := context.WithTimeout(s.bgCtx, JudgeTimeout)
	defer cancel()
	if err := s.judgeHook(ctx, ev); err != nil && s.log != nil {
		s.log.Warn("judge hook failed", "err", err,
			"eventId", ev.EventID, "traceId", ev.TraceID)
	}
	if s.stateHook == nil {
		return
	}
	if _, err := s.stateHook(ctx, []judgeEvent{ev}); err != nil && s.log != nil {
		s.log.Warn("遥测参数最新值写入 Redis 失败，下次判读将缺少历史值",
			"err", err, "eventId", ev.EventID, "traceId", ev.TraceID)
	}
}

// judgeHook 由 service 注入（避免 interpretation 直接依赖 judge）。
type judgeEvent = struct {
	EventID        string
	TenantID       string
	DeviceID       string
	ParameterCode  string
	Value          float64
	Quality        string
	Sequence       int64
	SampleTime     int64
	ReceiveTime    int64
	TraceID        string
}

// SetJudgeHook 注入判读回调（在 app 装配阶段调用）。
//
// judgeHook 接受与 judge.model.DataEvent 字段完全一致的入参；
// 用结构体别名避免循环依赖。
func (s *Service) SetJudgeHook(fn func(ctx context.Context, ev judgeEvent) error) {
	s.judgeHook = fn
}

// SetStateHook 注入「最新遥测参数写 Redis」的回调（在 app 装配阶段调用）。
//
// 入参为待写入的判读事件，返回等长标记：true 表示该条写入生效。
// 调用时机在判读之后：本次值先用于判读，再写入 Redis 作为下次判读的历史值。
func (s *Service) SetStateHook(fn func(ctx context.Context, evs []judgeEvent) ([]bool, error)) {
	s.stateHook = fn
}

// =============================================================
// code → id resolve（service 私有）
// =============================================================
//
// 三类入库 API 接受的都是「业务编码 + source」，需要先在 PG 中查到 ID 才能路由到
// 对应的 TDengine 子表。这里提供 3 个私有方法，相同 (source, code) 在同一批内
// 只查一次（用本地 cache 避免重复 DB 查询），查不到时把 SatelliteID/PackageID/
// ParamID 留为 0，下游 DecodeAndValidate*** 会把这条标记为失败。
//
// 错误处理：底层查询出错（PG 不可用等）由 service 直接返回，避免把单条错误传
// 到 batch results 里——单条 code 找不到是业务错误（BatchItemResult），整体 DB
// 错误是系统错误（service 返回 error）。

// resolveFrameSatelliteIDs 帧数据：按 (source, satelliteCode) 查 satelliteId。
func (s *Service) resolveFrameSatelliteIDs(ctx context.Context, items []FrameDataItem) error {
	type key struct {
		source int
		code   string
	}
	cache := make(map[key]int64, len(items))
	for i := range items {
		it := &items[i]
		k := key{source: it.Source, code: it.SatelliteCode}
		if id, ok := cache[k]; ok {
			it.SatelliteID = id
			continue
		}
		sat, err := s.repo.GetSatelliteByCode(ctx, it.Source, it.SatelliteCode)
		if err != nil {
			return err
		}
		if sat != nil {
			it.SatelliteID = sat.ID
			cache[k] = sat.ID
		}
	}
	return nil
}

// resolvePackageIDs 包数据：按 (source, satelliteCode, packageCode) 查 packageId。
func (s *Service) resolvePackageIDs(ctx context.Context, items []PackageDataItem) error {
	type key struct {
		source      int
		satCode     string
		packageCode string
	}
	cache := make(map[key]int64, len(items))
	for i := range items {
		it := &items[i]
		k := key{source: it.Source, satCode: it.SatelliteCode, packageCode: it.PackageCode}
		if id, ok := cache[k]; ok {
			it.PackageID = id
			continue
		}
		pkg, satID, err := s.repo.GetPackageByCodes(ctx, it.Source, it.SatelliteCode, it.PackageCode)
		if err != nil {
			return err
		}
		if pkg != nil {
			it.PackageID = pkg.ID
			it.SatelliteID = satID
			cache[k] = pkg.ID
		}
	}
	return nil
}

// resolveParamIDs 参数数据：按 (source, satelliteCode, paraCode) 查 paramId。
func (s *Service) resolveParamIDs(ctx context.Context, items []ParamDataItem) error {
	type key struct {
		source   int
		satCode  string
		paraCode string
	}
	cache := make(map[key]int64, len(items))
	for i := range items {
		it := &items[i]
		k := key{source: it.Source, satCode: it.SatelliteCode, paraCode: it.ParaCode}
		if id, ok := cache[k]; ok {
			it.ParamID = id
			continue
		}
		param, satID, err := s.repo.GetParamByCodes(ctx, it.Source, it.SatelliteCode, it.ParaCode)
		if err != nil {
			return err
		}
		if param != nil {
			it.ParamID = param.ID
			it.SatelliteID = satID
			cache[k] = param.ID
		}
	}
	return nil
}

// checkIdempotency 幂等检查。返回 (true, historicalResp, nil) 表示命中历史；
// (false, nil, nil) 表示需要继续处理；(_, nil, err) 表示出错。
func (s *Service) checkIdempotency(ctx context.Context, requestID, apiType, hash string, rawItems any) (bool, *BatchResponse, error) {
	exist, err := s.repo.GetIdempotency(ctx, requestID, apiType)
	if err != nil {
		return false, nil, err
	}
	if exist == nil {
		// 创建 processing 记录
		if err := s.repo.CreateIdempotency(ctx, requestID, apiType, hash); err != nil {
			return false, nil, err
		}
		return false, nil, nil
	}
	if exist.PayloadHash != hash {
		return false, nil, apperrors.New(CodeIdempotencyConflict, "相同 requestId 对应不同请求体")
	}
	if exist.Status == IdemProcessing {
		return false, nil, apperrors.New(apperrors.CodeConflict, "上轮相同 requestId 仍在处理中，请稍后重试")
	}
	// 命中：返回历史结果
	resp := &BatchResponse{
		Code:         CodeOK,
		Message:      "processed (idempotent replay)",
		RequestID:    requestID,
		TotalCount:   exist.TotalCount,
		SuccessCount: exist.SuccessCount,
		FailedCount:  exist.FailedCount,
		Status:       "SUCCESS",
		Results:      []BatchItemResult{},
	}
	if len(exist.ResultJSON) > 0 {
		_ = json.Unmarshal(exist.ResultJSON, &resp.Results)
	}
	_ = rawItems
	return true, resp, nil
}

// finalizeBatch 汇总 results → BatchResponse，并写幂等收尾。
func (s *Service) finalizeBatch(ctx context.Context, requestID, apiType string, rawItems any, results []BatchItemResult) (*BatchResponse, error) {
	resp := &BatchResponse{
		Code:       CodeOK,
		Message:    "processed",
		RequestID:  requestID,
		TotalCount: len(results),
		Results:    results,
	}
	for _, r := range results {
		if r.Success {
			resp.SuccessCount++
		} else {
			resp.FailedCount++
		}
	}
	if resp.FailedCount == 0 {
		resp.Status = "SUCCESS"
	} else if resp.SuccessCount == 0 {
		resp.Status = "FAILED"
		resp.Code = int(apperrors.CodeInternal)
		resp.Message = "all points failed"
	} else {
		resp.Status = "PARTIAL_SUCCESS"
	}
	if requestID != "" {
		finalStatus := IdemSuccess
		if resp.Status == "FAILED" {
			finalStatus = IdemFailed
		}
		resultBytes, _ := json.Marshal(results)
		_ = s.repo.FinishIdempotency(ctx, requestID, apiType, finalStatus,
			resp.TotalCount, resp.SuccessCount, resp.FailedCount, resultBytes)
	}
	_ = rawItems
	return resp, nil
}

// payloadHash 简单的请求体 SHA256。
func payloadHash(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

// =============================================================
// 只读查询
// =============================================================
// 卫星树
// =============================================================

// GetSatelliteTree 获取单颗卫星的完整树（卫星 → 遥测包 → 遥测参数）。
//
// 性能：单次 LEFT JOIN 查询，PG 端按 package_code / para_code 排序后返回，
// service 端一次遍历即可完成「按 package 分组 + 累加 ParamCount」。
// 相比原 1+N 次查询（1 次查 packages + N 次查 params），PG 往返次数从 1+N 降为 1，
// 对 N 较大的卫星（如 N>20）性能提升明显。
//
// 排序契约：packageCode ASC、paraCode ASC（与本文件前文 pkgSeen/paramSeen 的
// 重复编码校验语义保持一致——同一包下按编码升序排）。
func (s *Service) GetSatelliteTree(ctx context.Context, satelliteID int64) (*SatelliteTreeResp, error) {
	if satelliteID <= 0 {
		return nil, apperrors.New(apperrors.CodeInvalidArgument, "satelliteId 不合法")
	}
	overallStart := time.Now()

	sat, err := s.repo.GetSatelliteByID(ctx, satelliteID)
	if err != nil {
		return nil, err
	}
	if sat == nil {
		return nil, apperrors.New(apperrors.CodeNotFound, "卫星不存在")
	}

	// 单次 LEFT JOIN 拉出该卫星下所有 (package, param) 扁平行，
	// SQL 已按 package_code ASC, para_code ASC 排序。
	joinStart := time.Now()
	rows, err := s.repo.GetSatelliteTreeData(ctx, satelliteID)
	joinDur := time.Since(joinStart)
	if err != nil {
		return nil, err
	}

	resp := &SatelliteTreeResp{
		SatelliteID:   strconv.FormatInt(sat.ID, 10),
		SatelliteName: sat.SatelliteName,
		SatelliteCode: sat.SatelliteCode,
		Source:        sat.Source,
		PackageCount:  0, // 遍历中累加
		CreateAt:      sat.CreateAt,
		Packages:      make([]SatelliteTreePackageNode, 0, 32),
	}

	assembleStart := time.Now()
	totalParams := 0
	totalRows := len(rows)
	var currentPkg *SatelliteTreePackageNode
	flushPkg := func() {
		if currentPkg != nil {
			resp.Packages = append(resp.Packages, *currentPkg)
		}
	}

	for _, row := range rows {
		// 首次进入或切到下一个 package_code（SQL ORDER BY 已保证连续相邻）
		if currentPkg == nil || currentPkg.ID != row.PkgID {
			// 先把上一个 package 节点落盘
			flushPkg()
			currentPkg = &SatelliteTreePackageNode{
				ID:          row.PkgID,
				PackageName: row.PkgPackageName,
				PackageCode: row.PkgPackageCode,
				Source:      int(row.PkgSource), // PG INT → int64 → int
				ParamCount:  0,
				CreateAt:    row.PkgCreateAt,
				UpdateAt:    row.PkgUpdateAt,
				Params:      make([]SatelliteTreeParamNode, 0, 16),
			}
			resp.PackageCount++
		}

		// LEFT JOIN 时 pm.id 为 NULL 表示该包下没有任何 param，跳过即可。
		// pm.id 是雪花 ID，永不为 0；Valid=false 等价于 NULL 行。
		if !row.PmID.Valid {
			continue
		}

		currentPkg.Params = append(currentPkg.Params, SatelliteTreeParamNode{
			ID:       row.PmID.Int64,
			ParaName: row.PmParaName.String,
			ParaCode: row.PmParaCode.String,
			ParaType: int(row.PmParaType.Int64), // PG INT → int64 → int
			ProcID:   int(row.PmProcID.Int64),
			ProcDesc: row.PmProcDesc.String,
			Source:   int(row.PmSource.Int64),
			CreateAt: row.PmCreateAt.Time,
			UpdateAt: row.PmUpdateAt.Time,
		})
		currentPkg.ParamCount++
		totalParams++
	}
	// 别忘了循环里最后一个 package 节点
	flushPkg()
	assembleDur := time.Since(assembleStart)
	overallDur := time.Since(overallStart)

	resp.ParamCount = totalParams

	// 性能埋点：拆 3 段时间（PG 卫星查询 / 单次 JOIN / Go 端组装），便于定位瓶颈。
	if s.log != nil {
		s.log.Info("GetSatelliteTree timing",
			"satellite_id", satelliteID,
			"satellite_code", sat.SatelliteCode,
			"package_count", resp.PackageCount,
			"param_count", totalParams,
			"row_count", totalRows,
			"join_ms", joinDur.Milliseconds(),
			"assemble_ms", assembleDur.Milliseconds(),
			"total_ms", overallDur.Milliseconds())
			}

			return resp, nil
}

// =============================================================

// ListSatellites 卫星列表。
func (s *Service) ListSatellites(ctx context.Context, q SatelliteListReq) (*SatelliteListResp, error) {
	rows, total, err := s.repo.ListSatellites(ctx, q)
	if err != nil {
		return nil, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	list := make([]SatelliteListItem, 0, len(rows))
	for _, r := range rows {
		pkgN, _ := s.repo.CountPackagesBySatellite(ctx, r.ID)
		paramN, _ := s.repo.CountParamsBySatellite(ctx, r.ID)
		list = append(list, SatelliteListItem{
			ID:            strconv.FormatInt(r.ID, 10),
			SatelliteName: r.SatelliteName,
			SatelliteCode: r.SatelliteCode,
			Source:        r.Source,
			PackageCount:  pkgN,
			ParamCount:    paramN,
			CreateAt:      r.CreateAt,
		})
	}
	return &SatelliteListResp{
		Total: total, Page: page, PageSize: pageSize, List: list,
	}, nil
}

// ListPackages 遥测包列表。
func (s *Service) ListPackages(ctx context.Context, q PackageListReq) (*PackageListResp, error) {
	rows, total, err := s.repo.ListPackages(ctx, q)
	if err != nil {
		return nil, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	list := make([]PackageListItem, 0, len(rows))
	for _, r := range rows {
		paramN, _ := s.repo.CountParamsByPackage(ctx, r.ID)
		list = append(list, PackageListItem{
			ID:            strconv.FormatInt(r.ID, 10),
			SatelliteID:   strconv.FormatInt(r.SatelliteID, 10),
			SatelliteCode: r.SatelliteCode,
			PackageName:   r.PackageName,
			PackageCode:   r.PackageCode,
			Source:        r.Source,
			ParamCount:    paramN,
			CreateAt:      r.CreateAt,
			UpdateAt:      r.UpdateAt,
		})
	}
	return &PackageListResp{
		Total: total, Page: page, PageSize: pageSize, List: list,
	}, nil
}

// ListParams 参数列表。
func (s *Service) ListParams(ctx context.Context, q ParamListReq) (*ParamListResp, error) {
	rows, total, err := s.repo.ListParams(ctx, q)
	if err != nil {
		return nil, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	list := make([]ParamListItem, 0, len(rows))
	for _, r := range rows {
		list = append(list, ParamListItem{
			ID:          strconv.FormatInt(r.ID, 10),
			SatelliteID: strconv.FormatInt(r.SatelliteID, 10),
			PackageID:   strconv.FormatInt(r.PackageID, 10),
			ParaName:    r.ParaName,
			ParaCode:    r.ParaCode,
			ParaType:    r.ParaType,
			ProcID:      r.ProcID,
			ProcDesc:    r.ProcDesc,
			Source:      r.Source,
			CreateAt:    r.CreateAt,
			UpdateAt:    r.UpdateAt,
		})
	}
	return &ParamListResp{
		Total: total, Page: page, PageSize: pageSize, List: list,
	}, nil
}

// =============================================================
// 指令组 / 指令 只读管理
// =============================================================

// ListInstructionGroups 指令组列表。
func (s *Service) ListInstructionGroups(ctx context.Context, q InstructionGroupListReq) (*InstructionGroupListResp, error) {
	rows, total, err := s.repo.ListInstructionGroups(ctx, q)
	if err != nil {
		return nil, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	list := make([]InstructionGroupListItem, 0, len(rows))
	for _, r := range rows {
		list = append(list, InstructionGroupListItem{
			ID:               strconv.FormatInt(r.ID, 10),
			SatelliteID:      strconv.FormatInt(r.SatelliteID, 10),
			SatelliteCode:    r.SatelliteCode,
			InsGroupName:     r.InsGroupName,
			InsGroupCode:     r.InsGroupCode,
			Source:           r.Source,
			Tags:             r.Tags,
			InstructionCount: r.InstructionCount,
			CreateAt:         r.CreateAt,
			UpdateAt:         r.UpdateAt,
		})
	}
	return &InstructionGroupListResp{
		Total: total, Page: page, PageSize: pageSize, List: list,
	}, nil
}

// ListInstructions 指令列表。
func (s *Service) ListInstructions(ctx context.Context, q InstructionListReq) (*InstructionListResp, error) {
	rows, total, err := s.repo.ListInstructions(ctx, q)
	if err != nil {
		return nil, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	list := make([]InstructionListItem, 0, len(rows))
	for _, r := range rows {
		list = append(list, InstructionListItem{
			ID:            strconv.FormatInt(r.ID, 10),
			SatelliteID:   strconv.FormatInt(r.SatelliteID, 10),
			SatelliteCode: r.SatelliteCode,
			InsGroupID:    strconv.FormatInt(r.InsGroupID, 10),
			InsGroupName:  r.InsGroupName,
			InsGroupCode:  r.InsGroupCode,
			InsName:       r.InsName,
			InsCode:       r.InsCode,
			CreateAt:      r.CreateAt,
			UpdateAt:      r.UpdateAt,
		})
	}
	return &InstructionListResp{
		Total: total, Page: page, PageSize: pageSize, List: list,
	}, nil
}

// =============================================================
// 卫星指令同步（全量）
// =============================================================

// SyncInstructions 卫星指令同步（全量）。
//
// 职责（与 SyncBaseData 对齐）：
//  1. 创建 sync_type=1 的同步日志（running）
//  2. 校验卫星未接入
//  3. 单颗卫星：解析 → 全量 upsert 指令组/指令到 PG
//     （注：指令同步仅涉及 PG 业务数据，不触碰 TDengine）
//  4. 收尾日志（成功/部分失败/失败）
//
// 入参/出参严格对齐设计文档《卫星指令数据同步 API 开发文档》。
func (s *Service) SyncInstructions(ctx context.Context, payload SyncInstructionsReq, requestID string) (*SyncInstructionsResp, error) {
	// 1. 日志
	logID, err := s.repo.CreateSyncLog(ctx, requestID, 1) // 1=指令同步
	if err != nil {
		return nil, apperrors.New(apperrors.CodeInternal,
			"create sync log failed: "+err.Error())
	}

	// 2. 校验卫星已接入
	sat, err := s.repo.GetSatelliteByCode(ctx, payload.Source, payload.SatelliteCode)
	if err != nil {
		_ = s.repo.FinishSyncLog(ctx, logID, SyncStatusFailed, nil,
			"query satellite failed: "+err.Error())
		return nil, apperrors.New(apperrors.CodeInternal,
			"query satellite failed: "+err.Error())
	}
	if sat == nil {
		_ = s.repo.FinishSyncLog(ctx, logID, SyncStatusFailed, nil,
			fmt.Sprintf("satellite_code '%s' 不存在", payload.SatelliteCode))
		return nil, apperrors.New(CodeSatelliteNotIngested,
			fmt.Sprintf("satellite_code '%s' 不存在", payload.SatelliteCode))
	}
	satID := sat.ID

	// 3. 单颗卫星处理（全量 upsert）
	groupRes, insRes := s.processOneSatelliteInstructions(ctx, satID, payload)

	// 4. 统计
	totalGroup := len(payload.InsGroups)
	syncGroup := groupRes.InsertCount + groupRes.UpdateCount
	failedGroup := groupRes.DeleteCount
	totalIns := insRes.InsertCount + insRes.UpdateCount + insRes.DeleteCount
	syncIns := insRes.InsertCount + insRes.UpdateCount
	failedIns := insRes.DeleteCount

	// 日志状态
	logStatus := SyncStatusSuccess
	errMsg := ""
	if failedGroup > 0 || failedIns > 0 || totalGroup == 0 {
		if syncGroup == 0 {
			logStatus = SyncStatusFailed
		} else {
			logStatus = SyncStatusPartial
		}
	}
	summary, _ := json.Marshal(map[string]any{
		"satelliteCode":      payload.SatelliteCode,
		"totalGroups":        totalGroup,
		"syncGroups":         syncGroup,
		"failedGroups":       failedGroup,
		"totalInstructions":  totalIns,
		"syncInstructions":   syncIns,
		"failedInstructions": failedIns,
	})
	_ = s.repo.UpdateSyncLogStatsInstruction(ctx, logID,
		1, 1, 0, totalGroup, syncGroup, failedGroup, totalIns, syncIns, failedIns)
	_ = s.repo.FinishSyncLog(ctx, logID, logStatus, summary, errMsg)

	return &SyncInstructionsResp{
		Code:      int(apperrors.CodeOK),
		Message:   "指令同步完成",
		RequestID: requestID,
		LogID:     strconv.FormatInt(logID, 10),
		Data: SyncInstructionsResult{
			SatelliteName: payload.SatelliteName,
			SatelliteCode: payload.SatelliteCode,
			Group:         groupRes,
			Instruction:   insRes,
		},
	}, nil
}

// processOneSatelliteInstructions 处理单颗卫星的指令全量 upsert。
//
// 与 processOneSatellite 对齐：单颗卫星一个 PG 事务，失败回滚本次卫星数据并计入日志。
// 指令同步不涉及 TDengine，无需异步子表创建。
// 采用「全量覆盖」语义：事务内先按卫星删除旧数据，再 upsert 本次请求全部数据。
func (s *Service) processOneSatelliteInstructions(
	ctx context.Context, satelliteID int64, payload SyncInstructionsReq,
) (SyncInstructionsCount, SyncInstructionsCount) {
	// 删除前快照（用于 DeleteCount 记录覆盖掉的历史数据量）
	beforeGroups, _ := s.repo.CountInstructionGroupsBySatellite(ctx, satelliteID)
	beforeIns, _ := s.countInstructionsBySatellite(ctx, satelliteID)

	type txResult struct {
		groupInsert int
		insInsert   int
	}
	res := txResult{}

	fn := func(tx *sqlx.Tx) error {
		// 全量覆盖：先删除旧指令组/指令（按卫星）
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM b_instruction WHERE satellite_id = $1`, satelliteID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM b_instruction_group WHERE satellite_id = $1`, satelliteID); err != nil {
			return err
		}

		for _, g := range payload.InsGroups {
			gid, err := s.repo.upsertInstructionGroupTx(ctx, tx, satelliteID,
				g.InsGroupName, g.InsGroupCode, payload.Source, g.Tags)
			if err != nil {
				return err
			}
			res.groupInsert++

			for _, ins := range g.Instructions {
				if err := s.repo.upsertInstructionTx(ctx, tx, satelliteID, gid,
					ins.InsName, ins.InsCode); err != nil {
					return err
				}
				res.insInsert++
			}
		}
		return nil
	}

	if err := s.repo.WithTx(ctx, fn); err != nil {
		// 事务回滚，全部计入失败（删除计数用于标记受影响的旧数据量）
		return SyncInstructionsCount{DeleteCount: beforeGroups + beforeIns},
			SyncInstructionsCount{DeleteCount: beforeGroups + beforeIns}
	}

	return SyncInstructionsCount{
			InsertCount: res.groupInsert,
			DeleteCount: beforeGroups,
		}, SyncInstructionsCount{
			InsertCount: res.insInsert,
			DeleteCount: beforeIns,
		}
}

// sumInstructions 统计请求中指令总数。
func sumInstructions(payload SyncInstructionsReq) int {
	n := 0
	for _, g := range payload.InsGroups {
		n += len(g.Instructions)
	}
	return n
}

// countInstructionsBySatellite 统计卫星下指令总数。
func (s *Service) countInstructionsBySatellite(ctx context.Context, satelliteID int64) (int, error) {
	var n int
	err := s.db.GetContext(ctx, &n,
		`SELECT COUNT(1) FROM b_instruction WHERE satellite_id = $1`, satelliteID)
	return n, err
}
func (s *Service) ListSyncLogs(ctx context.Context, q SyncLogListReq) (*SyncLogListResp, error) {
	rows, total, err := s.repo.ListSyncLogs(ctx, q)
	if err != nil {
		return nil, err
	}
	page, pageSize := normalizePage(q.Page, q.PageSize)
	list := make([]SyncLogListItem, 0, len(rows))
	for i := range rows {
		list = append(list, toSyncLogListItem(&rows[i]))
	}
	return &SyncLogListResp{
		Total: total, Page: page, PageSize: pageSize, List: list,
	}, nil
}

// GetSyncLogDetail 同步日志详情（含原始入参）。
func (s *Service) GetSyncLogDetail(ctx context.Context, id int64) (*SyncLogDetailResp, error) {
	row, err := s.repo.GetSyncLog(ctx, id)
	if err != nil {
		return nil, err
	}
	item := toSyncLogListItem(row)
	return &SyncLogDetailResp{
		SyncLogListItem: item,
		RequestPayload:  string(row.RequestPayload),
		ResultSummary:   string(row.ResultSummary),
	}, nil
}

func toSyncLogListItem(s *SyncLog) SyncLogListItem {
	r := SyncLogListItem{
		ID:              strconv.FormatInt(s.ID, 10),
		SyncType:        s.SyncType,
		Status:          s.Status,
		TotalSatellites: s.TotalSatellites,
		SyncSatellites:  s.SyncSatellites,
		FailedSatellites: s.FailedSatellites,
		TotalPackages:   s.TotalPackages,
		SyncPackages:    s.SyncPackages,
		FailedPackages:  s.FailedPackages,
		TotalParams:     s.TotalParams,
		SyncParams:      s.SyncParams,
		FailedParams:    s.FailedParams,
		StartAt:         s.StartAt,
		CreatedAt:       s.CreatedAt,
	}
	if s.RequestID.Valid {
		r.RequestID = s.RequestID.String
	}
	if s.ErrorMessage.Valid {
		r.ErrorMessage = s.ErrorMessage.String
	}
	if s.EndAt.Valid {
		t := s.EndAt.Time
		r.EndAt = &t
		// DurationMs 是本次同步的实际耗时 = end - start，
		// 不能用 time.Since(start) —— 那是「距日志开始至今」，随每次调用变化。
		if d := t.Sub(s.StartAt); d > 0 {
			r.DurationMs = d.Milliseconds()
		}
	}
	return r
}

// 兜底引用避免未使用告警
var (
	_ = errors.New
	_ = sql.NullInt64{}
	_ = hex.EncodeToString
)

// =============================================================
// AI 参数分类（代理 telemetry-analysis-service）
// =============================================================

// ClassifySatelliteParams 拉取单颗卫星下全部参数，调用 AI 服务进行分类。
//
// 流程：
//  1. 校验卫星存在；
//  2. 拉取该卫星下全部遥测包（ListPackagesBySatellite）；
//  3. 逐包拉取参数（ListParamsByPackage）→ 汇总为 ClassifyParamItem 列表；
//  4. 调用 AI 服务 /analysis-hub/params/classify（响应是 Dict[param_id, name]）；
//  5. 把每个 ID 的分类结果（中文名）映射为内部 int，回填到结果中。
func (s *Service) ClassifySatelliteParams(ctx context.Context, satelliteID int64) (*ClassifyParamsResp, error) {
	if err := s.requireAIHub(); err != nil {
		return nil, err
	}
	if satelliteID <= 0 {
		return nil, apperrors.New(apperrors.CodeInvalidArgument, "satelliteId 不合法")
	}
	sat, err := s.repo.GetSatelliteByID(ctx, satelliteID)
	if err != nil {
		return nil, err
	}
	if sat == nil {
		return nil, apperrors.New(apperrors.CodeNotFound, "卫星不存在")
	}

	pkgs, err := s.repo.ListPackagesBySatellite(ctx, sat.Source, satelliteID)
	if err != nil {
		return nil, err
	}

	// 1) 拼装 AI 请求体；同时把 DB 中的 para_type 也准备好，便于响应里展示对比。
	type pair struct {
		currentType int
		paraCode    string
		paraName    string
	}
	items := make([]ClassifyParamItem, 0, 64)
	meta := make(map[int64]pair, 64)
	for _, p := range pkgs {
		params, perr := s.repo.ListParamsByPackage(ctx, sat.Source, p.ID)
		if perr != nil {
			return nil, perr
		}
		for _, pm := range params {
			items = append(items, ClassifyParamItem{
				ID:          pm.ID,
				ParaCode:    pm.ParaCode,
				ParaName:    pm.ParaName,
				ProcID:      pm.ProcID,
				ProcDesc:    pm.ProcDesc,
				SatelliteID: pm.SatelliteID,
				PkgID:       pm.PackageID,
			})
			meta[pm.ID] = pair{
				currentType: pm.ParaType,
				paraCode:    pm.ParaCode,
				paraName:    pm.ParaName,
			}
		}
	}

	resp := &ClassifyParamsResp{
		SatelliteID:   strconv.FormatInt(sat.ID, 10),
		SatelliteName: sat.SatelliteName,
		TotalParams:   len(items),
		Results:       make([]ClassifyResultItem, 0, len(items)),
	}

	// 0 个参数时直接返回（避免向 AI 服务发空请求）。
	if len(items) == 0 {
		return resp, nil
	}

	// 2) 调 AI 服务。
	aiResp, err := s.callClassifyAPI(ctx, items)
	if err != nil {
		return nil, err
	}

	// 3) 把响应按 paramID 重组，并填回响应 DTO。
	for idStr, name := range aiResp {
		id, perr := strconv.ParseInt(idStr, 10, 64)
		if perr != nil {
			if s.log != nil {
				s.log.Warn("classify: 忽略非法 ID", "id", idStr, "name", name)
			}
			continue
		}
		m, ok := meta[id]
		if !ok {
			// AI 服务可能返回了不在本次请求里的 ID，忽略。
			if s.log != nil {
				s.log.Warn("classify: 忽略未请求 ID", "id", id)
			}
			continue
		}
		newType := ParamTypeNameToInt(name)
		resp.Results = append(resp.Results, ClassifyResultItem{
			ParamID:     id,
			ParaCode:    m.paraCode,
			ParaName:    m.paraName,
			CurrentType: m.currentType,
			NewType:     newType,
			NewTypeName: name,
		})
	}
	return resp, nil
}

// callClassifyAPI 把 ClassifyParamItem 列表发给 AI 服务，返回 Dict[id]name。
//
// 响应是非标准 JSON（key 是字符串化的 int64），必须用 map[string]string 接收。
func (s *Service) callClassifyAPI(ctx context.Context, items []ClassifyParamItem) (map[string]string, error) {
	body, err := json.Marshal(items)
	if err != nil {
		return nil, fmt.Errorf("marshal classify req: %w", err)
	}
	url := s.classifyURL()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build classify request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if s.log != nil {
		s.log.Info("classify: 请求 AI 服务", "url", url, "count", len(items))
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, apperrors.Wrap(CodeDependencyUnavailable, "调用 AI 分析服务失败", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		// 把 AI 服务返回的 body 也带上，便于排障。
		return nil, apperrors.New(CodeDependencyUnavailable,
			fmt.Sprintf("AI 分析服务返回 %d: %s", resp.StatusCode, truncate(string(raw), 300)))
	}
	var out map[string]string
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, apperrors.Wrap(apperrors.CodeInternal, "AI 响应解析失败", err)
	}
	return out, nil
}

// ApplyParamClassification 批量更新 b_param.para_type。
//
// 入参 items 已在前端做过筛选（一般是 ClassifyParamsResp.Results 的子集）。
// 错误隔离：单条失败不影响其它条目，最终返回 success/failed 计数。
func (s *Service) ApplyParamClassification(ctx context.Context, items []ApplyClassificationItem) (*ApplyClassificationResp, error) {
	if len(items) == 0 {
		return nil, apperrors.New(CodeInvalidRequest, "items 不能为空")
	}
	resp := &ApplyClassificationResp{TotalCount: len(items)}

	// 1) 收集待写入的 (id -> type) 映射；按 id 去重，保留最后一次出现的值。
	idToType := make(map[int64]int, len(items))
	for _, it := range items {
		if it.ParamID <= 0 {
			resp.FailedCount++
			continue
		}
		idToType[it.ParamID] = it.NewType
	}
	if len(idToType) == 0 {
		return resp, nil
	}

	// 2) 单 SQL 批量更新。
	n, err := s.repo.BatchUpdateParamParaType(ctx, idToType)
	if err != nil {
		return nil, err
	}
	resp.SuccessCount = int(n)
	// 未命中的行（ID 不存在或已被删除）计入 failed。
	if missed := len(idToType) - int(n); missed > 0 {
		resp.FailedCount += missed
	}
	if s.log != nil {
		s.log.Info("classify: 应用分类完成",
			"total", resp.TotalCount,
			"success", resp.SuccessCount,
			"failed", resp.FailedCount)
	}
	return resp, nil
}

// truncate 截断字符串，超长时尾部追加 "..."。
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
