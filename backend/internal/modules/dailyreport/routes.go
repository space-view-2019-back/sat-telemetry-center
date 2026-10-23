package dailyreport

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"sat-telemetry-eval/backend/internal/shared/response"
)

// RegisterRoutes 注册每日判读报告配置路由
func RegisterRoutes(r *gin.RouterGroup, handler *Handler) {
	g := r.Group("/daily-report")

	// 配置 CRUD
	g.GET("/configs", handler.ListConfigs)
	g.POST("/configs", handler.CreateConfig)
	g.PUT("/configs/:id", handler.UpdateConfig)
	g.DELETE("/configs/:id", handler.DeleteConfig)

	// 勾选项（存在即参与校验）
	g.GET("/configs/:id/items", handler.ListItems)
	g.PUT("/configs/:id/items/batch", handler.SaveItems)
	g.POST("/configs/:id/items/bulk-add", handler.BulkAddItems)

	// 星上软件版本统计勾选项（按遥测参数代号，与判读规则分离）
	g.GET("/configs/:id/version-items", handler.ListVersionItems)
	g.PUT("/configs/:id/version-items/batch", handler.SaveVersionItems)

	// 定时任务（挂配置，1:1）
	g.GET("/configs/:id/task", handler.GetTask)
	g.PUT("/configs/:id/task", handler.SaveTask)
	g.POST("/configs/:id/task/trigger", handler.TriggerTask)

	// 运行记录（每次定时/手动触发一条）
	g.GET("/runs", handler.ListRuns)
	g.GET("/runs/:runId", handler.GetRun)
	g.PUT("/runs/:runId/save", handler.SaveRun)
	g.DELETE("/runs/:runId", handler.DeleteRun)
	g.GET("/runs/:runId/items", handler.ListRunItems)
	g.GET("/runs/:runId/version-items", handler.ListRunVersionItems)
}

// AuxiliaryHandlers 保存 judge 辅助查询所需的依赖（当前为占位 stub）。
type AuxiliaryHandlers struct {
	// judgeDB 判读库 SQL Server 连接，未启用时为 nil
	judgeDB *sql.DB
	// pgDB 本地 PostgreSQL 连接（含 interpretation 同步来的 b_param/b_package）。
	// 仅 ParamCatalogList 用到，因为源仓 B_PARAM 是按 styleCode 分到型号子库，
	// 本仓统一判读库 HT2_GLOBAL 里没有该表，需要走本地已同步的 PG b_param。
	pgDB *sql.DB
}

// NewAuxiliaryHandlers 创建辅助路由 handler
func NewAuxiliaryHandlers(judgeDB, pgDB *sql.DB) *AuxiliaryHandlers {
	return &AuxiliaryHandlers{judgeDB: judgeDB, pgDB: pgDB}
}

// Styles 型号列表（前端 /api/judge/styles）
func (h *AuxiliaryHandlers) Styles(c *gin.Context) {
	if h == nil || h.judgeDB == nil {
		response.OK(c, []StyleDTO{})
		return
	}
	adapter := NewJudgeAdapter(h.judgeDB)
	list, err := adapter.Styles(c.Request.Context())
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, 500, err.Error())
		return
	}
	response.OK(c, list)
}

// DataVersions 数据版本/批次列表（前端 /api/judge/data-versions）
func (h *AuxiliaryHandlers) DataVersions(c *gin.Context) {
	styleCode := c.Query("styleCode")
	if h == nil || h.judgeDB == nil {
		response.OK(c, []DataVersionDTO{})
		return
	}
	adapter := NewJudgeAdapter(h.judgeDB)
	list, err := adapter.DataVersions(c.Request.Context(), styleCode)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, 500, err.Error())
		return
	}
	response.OK(c, list)
}

// ParaClasses 参数包分组（前端 /api/judge/para-classes）
func (h *AuxiliaryHandlers) ParaClasses(c *gin.Context) {
	styleCode := c.Query("styleCode")
	if h == nil || h.judgeDB == nil {
		response.OK(c, []ParaClassGroup{})
		return
	}
	adapter := NewJudgeAdapter(h.judgeDB)
	list, err := adapter.ParaClasses(c.Request.Context(), styleCode)
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, 500, err.Error())
		return
	}
	response.OK(c, list)
}

// ParamRules 参数判读规则分页（前端 /api/judge/param-rules）
func (h *AuxiliaryHandlers) ParamRules(c *gin.Context) {
	styleCode := c.Query("styleCode")
	if h == nil || h.judgeDB == nil {
		response.OK(c, ParamRuleListResponse{Items: []ParamRuleItem{}, Total: 0, Page: 1, PageSize: 20})
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	keyword := c.Query("keyword")
	satName := c.Query("satelliteName")
	var paraClassGUID int64
	if v := c.Query("paraClassGUID"); v != "" {
		paraClassGUID, _ = strconv.ParseInt(v, 10, 64)
	}
	parentGUIDStr := strings.TrimSpace(c.Query("parentGUID"))
	var parentGUID int64
	if parentGUIDStr != "" {
		// 前端常传 PG b_satellite.id，需映射为 G_SATELITE.SATELITE_GUID
		if sat, err := resolveSatIDs(h.judgeDB, parentGUIDStr, satName, styleCode); err == nil {
			parentGUID = sat.JudgeParentGUID
		} else if v, perr := strconv.ParseInt(parentGUIDStr, 10, 64); perr == nil {
			parentGUID = v
		}
	}
	adapter := NewJudgeAdapter(h.judgeDB)
	resp, err := adapter.ParamRuleList(c.Request.Context(), ParamRuleListRequest{
		StyleCode:     styleCode,
		ParentGUID:    parentGUID,
		Page:          page,
		PageSize:      pageSize,
		Keyword:       keyword,
		ParaClassGUID: paraClassGUID,
	})
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, 500, err.Error())
		return
	}
	response.OK(c, resp)
}

// AuthedSatellites 授权卫星树（前端 /api/satellite/authed-satellites）
func (h *AuxiliaryHandlers) AuthedSatellites(c *gin.Context) {
	if h == nil || h.judgeDB == nil {
		response.OK(c, []SatelliteGroupNode{})
		return
	}
	adapter := NewJudgeAdapter(h.judgeDB)
	list, err := adapter.AuthedSatellites(c.Request.Context())
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, 500, err.Error())
		return
	}
	response.OK(c, list)
}

// Algorithms 算法列表（前端 /api/judge/algorithms）
func (h *AuxiliaryHandlers) Algorithms(c *gin.Context) {
	if h == nil || h.judgeDB == nil {
		response.OK(c, []AlgorithmDTO{})
		return
	}
	adapter := NewJudgeAdapter(h.judgeDB)
	list, err := adapter.Algorithms(c.Request.Context())
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, 500, err.Error())
		return
	}
	response.OK(c, list)
}

// Params 遥测参数目录（前端 /api/judge/params，版本统计勾选）
//
// 数据来源：本地 PG interpretation 模块已同步的 b_param（按 satellite_id 归属）。
// 原因：源仓 B_PARAM 是按 styleCode 分到型号子库（KT_4_C_JD_WX002 等），本仓
// 统一判读库 HT2_GLOBAL 不含该表，查 SQL Server 会报「对象名 B_PARAM 无效」。
// 本地 PG b_param 已包含同步来的 PARA_CODE / PARA_NAME / satellite_id / package_id，
// 足够支撑「按卫星分页、按代号去重、按名称模糊匹配」的前端版本统计勾选。
func (h *AuxiliaryHandlers) Params(c *gin.Context) {
	if h == nil || h.pgDB == nil {
		response.OK(c, ParamListResponse{Items: []ParamCatalogItem{}, Total: 0, Page: 1, PageSize: 20})
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	var satelliteID, packageID int64
	if v := c.Query("parentGUID"); v != "" {
		satelliteID, _ = strconv.ParseInt(v, 10, 64)
	}
	if v := c.Query("paraClassGUID"); v != "" {
		packageID, _ = strconv.ParseInt(v, 10, 64)
	}
	versionOnly := c.Query("versionOnly") == "true" || c.Query("versionOnly") == "1"
	softwareCategory := strings.TrimSpace(c.Query("softwareCategory"))
	keyword := strings.TrimSpace(c.Query("keyword"))

	resp, err := queryParamCatalog(c.Request.Context(), h.pgDB, paramCatalogQuery{
		SatelliteID:     satelliteID,
		PackageID:       packageID,
		Page:            page,
		PageSize:        pageSize,
		Keyword:         keyword,
		VersionOnly:     versionOnly,
		SoftwareCategory: softwareCategory,
	})
	if err != nil {
		response.Fail(c, http.StatusInternalServerError, 500, err.Error())
		return
	}
	response.OK(c, resp)
}

// paramCatalogQuery 参数目录查询条件（PG b_param 视角）。
type paramCatalogQuery struct {
	SatelliteID      int64
	PackageID        int64
	Page             int
	PageSize         int
	Keyword          string
	VersionOnly      bool
	SoftwareCategory string
}

// queryParamCatalog 从本地 PG b_param 查卫星下遥测参数目录（按 PARA_CODE 去重分页）。
func queryParamCatalog(ctx context.Context, db *sql.DB, q paramCatalogQuery) (*ParamListResponse, error) {
	page, pageSize := q.Page, q.PageSize
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	offset := (page - 1) * pageSize

	conds := make([]string, 0, 4)
	args := make([]any, 0, 4)
	if q.SatelliteID > 0 {
		args = append(args, q.SatelliteID)
		conds = append(conds, fmt.Sprintf("satellite_id = $%d", len(args)))
	}
	if q.PackageID > 0 {
		args = append(args, q.PackageID)
		conds = append(conds, fmt.Sprintf("package_id = $%d", len(args)))
	}
	if q.VersionOnly {
		args = append(args, "%版本%")
		conds = append(conds, fmt.Sprintf("para_name LIKE $%d", len(args)))
		switch q.SoftwareCategory {
		case "FPGA":
			args = append(args, "%FPGA%")
			conds = append(conds, fmt.Sprintf("para_name LIKE $%d", len(args)))
		case "CPU软件":
			args = append(args, "%FPGA%")
			conds = append(conds, fmt.Sprintf("para_name NOT LIKE $%d", len(args)))
		}
	}
	if q.Keyword != "" {
		args = append(args, "%"+q.Keyword+"%")
		idx := len(args)
		conds = append(conds, fmt.Sprintf("(para_code LIKE $%d OR para_name LIKE $%d)", idx, idx))
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	countSQL := fmt.Sprintf(`SELECT COUNT(*) FROM (SELECT para_code FROM b_param %s GROUP BY para_code) t`, where)
	var total int64
	if err := db.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("统计 b_param 失败: %w", err)
	}

	listSQL := fmt.Sprintf(`
SELECT para_code,
       MAX(para_name) AS para_name,
       '' AS para_unit,
       MAX(package_id) AS package_id
FROM b_param
%s
GROUP BY para_code
ORDER BY para_code
LIMIT $%d OFFSET $%d`, where, len(args)+1, len(args)+2)
	args = append(args, pageSize, offset)

	rows, err := db.QueryContext(ctx, listSQL, args...)
	if err != nil {
		return nil, fmt.Errorf("查询 b_param 失败: %w", err)
	}
	defer rows.Close()

	items := make([]ParamCatalogItem, 0, pageSize)
	for rows.Next() {
		var it ParamCatalogItem
		var pkgID int64
		if err := rows.Scan(&it.ParaCode, &it.ParaName, &it.ParaUnit, &pkgID); err != nil {
			return nil, fmt.Errorf("扫描 b_param 失败: %w", err)
		}
		it.ParaClassGUID = pkgID
		items = append(items, it)
	}
	if err := rows.Err(); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return &ParamListResponse{Items: items, Total: total, Page: page, PageSize: pageSize}, nil
}

// globalAuxHandlers 进程级辅助 handler 单例（由 app.go 启动时注入一次）
var globalAuxHandlers *AuxiliaryHandlers

// SetAuxiliaryHandlers 全局注入（app.go 启动时调用）
func SetAuxiliaryHandlers(h *AuxiliaryHandlers) {
	globalAuxHandlers = h
}

// RegisterAuxRoutes 注册 judge/satellite 辅助路由（/api/judge/*, /api/satellite/*）
// 这些接口服务于前端 reports 模块，本仓库无原生对应实现，统一挂载在这里。
func RegisterAuxRoutes(r *gin.RouterGroup) {
	if globalAuxHandlers == nil {
		return
	}
	jg := r.Group("/judge")
	jg.GET("/styles", globalAuxHandlers.Styles)
	jg.GET("/data-versions", globalAuxHandlers.DataVersions)
	jg.GET("/para-classes", globalAuxHandlers.ParaClasses)
	jg.GET("/param-rules", globalAuxHandlers.ParamRules)
	jg.GET("/algorithms", globalAuxHandlers.Algorithms)
	jg.GET("/params", globalAuxHandlers.Params)
	// 以下接口日报配置页暂未强依赖；返回空数组避免前端报错
	jg.GET("/command-params", func(c *gin.Context) { response.OK(c, map[string]any{"items": []any{}, "total": "0"}) })
	jg.GET("/command-params/:cmdGUID", func(c *gin.Context) { response.Fail(c, http.StatusNotFound, 404, "指令详情未实现") })
	jg.GET("/monitor-rules", func(c *gin.Context) { response.OK(c, map[string]any{"items": []any{}, "total": "0"}) })
	jg.GET("/version-children", func(c *gin.Context) { response.OK(c, []any{}) })
	jg.GET("/cmd-classes", func(c *gin.Context) { response.OK(c, []any{}) })

	sg := r.Group("/satellite")
	sg.GET("/authed-satellites", globalAuxHandlers.AuthedSatellites)
}