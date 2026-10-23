package dailyreport

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
)

// ParamRuleItem 与 judge 模块同构的"参数判读规则"最小投影。
// 来源 SQL：B_JUDGE_ITEM (ji) LEFT JOIN B_ALGORITHM (alg) LEFT JOIN B_JUDGE (j)
//                  LEFT JOIN B_PARAM (p) LEFT JOIN B_CMD (cmd) LEFT JOIN B_PARA_CLASS (pc)
//
// int64 字段全部以 string 输出到前端，避免 JS 精度丢失（仓库既有约定）。
type ParamRuleItem struct {
	ItemGUID      int64             `json:"itemGUID,string"`
	ParaCode      string            `json:"paraCode"`
	ParaName      string            `json:"paraName"`
	ParaUnit      string            `json:"paraUnit"`
	ParaClassGUID int64             `json:"paraClassGUID,string"`
	AlgorithmGUID int64             `json:"algorithmGUID,string"`
	AlgorithmName string            `json:"algorithmName"`
	AlgorithmFun  string            `json:"-"` // 仅本地判读使用，不下发前端
	JudgeGUID     int64             `json:"judgeGUID,string"`
	JudgeCode     string            `json:"judgeCode"`
	CmdCode       string            `json:"cmdCode"`
	CmdName       string            `json:"cmdName"`
	Timeout       string            `json:"timeout"`
	IsEftSeq      int64             `json:"isEftSeq,string"`
	PrenexFlag    int64             `json:"prenexFlag,string"`
	Values        map[string]string `json:"values"`
	ItemDesc      string            `json:"itemDesc"`
	OrderBy       int64             `json:"orderBy,string"`
}

// AlgorithmDTO 算法定义（B_ALGORITHM 一行）
type AlgorithmDTO struct {
	AlgorithmGUID    int64  `json:"algorithmGUID,string"`
	AlgorithmName    string `json:"algorithmName"`
	AlgorithmFun     string `json:"algorithmFun"`
	AlgorithmUseType string `json:"algorithmUseType"`
	AlgorithmDesc    string `json:"algorithmDesc"`
}

// ParamRuleListRequest 参数规则分页查询请求
type ParamRuleListRequest struct {
	StyleCode    string
	ParentGUID   int64
	Page         int
	PageSize     int
	Keyword      string
	ParaClassGUID int64
}

// ParamRuleListResponse 分页响应
type ParamRuleListResponse struct {
	Items    []ParamRuleItem `json:"items"`
	Total    int             `json:"total,string"`
	Page     int             `json:"page"`
	PageSize int             `json:"pageSize"`
}

// JudgeAdapter 提供 service.go 所需 judge 只读能力的本地实现。
// 不依赖目标仓 judge.Service；通过自身传入的 *sql.DB 直接查询 SQL Server 视图。
type JudgeAdapter struct {
	db *sql.DB
}

// NewJudgeAdapter 构造适配器（db 为判读库 SQL Server 连接；可为空表示判读未启用）
func NewJudgeAdapter(db *sql.DB) *JudgeAdapter {
	return &JudgeAdapter{db: db}
}

// HasBackend 是否有可用判读库
func (a *JudgeAdapter) HasBackend() bool { return a != nil && a.db != nil }

// ParamRuleList 分页查询规则列表
func (a *JudgeAdapter) ParamRuleList(ctx context.Context, req ParamRuleListRequest) (*ParamRuleListResponse, error) {
	if !a.HasBackend() {
		return nil, fmt.Errorf("judge 库未启用")
	}
	if req.Page < 1 {
		req.Page = 1
	}
	if req.PageSize < 1 {
		req.PageSize = 20
	}
	conds, args := a.buildWhere(req.StyleCode, req.ParentGUID, req.Keyword, req.ParaClassGUID)
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}

	// total
	var total int
	countSQL := fmt.Sprintf(`SELECT COUNT(*) FROM B_JUDGE_ITEM ji LEFT JOIN B_JUDGE j ON ji.JUDGE_GUID = j.GUID %s`, where)
	if err := a.db.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("统计参数规则数失败: %w", err)
	}

	offset := (req.Page - 1) * req.PageSize
	listSQL := fmt.Sprintf(`
		SELECT
			ji.GUID AS itemGUID,
			ISNULL(p.PARA_CODE, '') AS paraCode,
			ISNULL(p.PARA_NAME, '') AS paraName,
			ISNULL(p.PARA_UNIT, '') AS paraUnit,
			ISNULL(p.PARA_CLASS_GUID, 0) AS paraClassGUID,
			ji.ALGORITHM_GUID AS algorithmGUID,
			ISNULL(alg.ALGORITHM_NAME, '') AS algorithmName,
			ISNULL(alg.ALGORITHM_FUN, '') AS algorithmFun,
			ji.JUDGE_GUID AS judgeGUID,
			ISNULL(j.JUDGE_CODE, '') AS judgeCode,
			ISNULL(j.TIME_OUT, '') AS timeOut,
			ISNULL(j.IS_EFT_SEQ, '') AS isEftSeq,
			ISNULL(j.PRENEX_FLAG, '') AS prenexFlag,
			ISNULL(j.ORDER_BY, 0) AS orderBy,
			ji.ITEM_DESC AS itemDesc
		FROM B_JUDGE_ITEM ji
		LEFT JOIN B_JUDGE j       ON ji.JUDGE_GUID = j.GUID
		LEFT JOIN B_ALGORITHM alg ON ji.ALGORITHM_GUID = alg.GUID
		LEFT JOIN B_PARAM p       ON ji.PARA_CODE = p.PARA_CODE
		%s
		ORDER BY ji.ORDER_BY ASC, ji.GUID ASC
		OFFSET %d ROWS FETCH NEXT %d ROWS ONLY`,
		where, offset, req.PageSize)

	rows, err := a.db.QueryContext(ctx, listSQL, args...)
	if err != nil {
		return nil, fmt.Errorf("查询参数规则失败: %w", err)
	}
	defer rows.Close()

	items := make([]ParamRuleItem, 0, req.PageSize)
	for rows.Next() {
		var r ParamRuleItem
		if err := rows.Scan(
			&r.ItemGUID, &r.ParaCode, &r.ParaName, &r.ParaUnit, &r.ParaClassGUID,
			&r.AlgorithmGUID, &r.AlgorithmName, &r.AlgorithmFun,
			&r.JudgeGUID, &r.JudgeCode, &r.Timeout, &r.IsEftSeq, &r.PrenexFlag, &r.OrderBy,
			&r.ItemDesc,
		); err != nil {
			return nil, fmt.Errorf("扫描参数规则失败: %w", err)
		}
		// 关联指令
		_ = a.fillCmdInfo(ctx, &r)
		// 算法参数 VALUE01~VALUE20
		r.Values = a.fetchValues(ctx, "B_JUDGE_ITEM", "GUID", r.ItemGUID)
		items = append(items, r)
	}
	return &ParamRuleListResponse{Items: items, Total: total, Page: req.Page, PageSize: req.PageSize}, nil
}

// ParamRuleIDs 返回匹配条件的规则 itemGUID 全集（int64）。
// 用于 BulkAddItems —— 不需要规则详情，仅需要 GUID 列表。
func (a *JudgeAdapter) ParamRuleIDs(ctx context.Context, styleCode string, parentGUID int64, keyword string, paraClassGUID int64) ([]int64, error) {
	if !a.HasBackend() {
		return nil, fmt.Errorf("judge 库未启用")
	}
	conds, args := a.buildWhere(styleCode, parentGUID, keyword, paraClassGUID)
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	q := fmt.Sprintf(`
		SELECT ji.GUID
		FROM B_JUDGE_ITEM ji
		LEFT JOIN B_JUDGE j ON ji.JUDGE_GUID = j.GUID
		LEFT JOIN B_PARAM p ON ji.PARA_CODE = p.PARA_CODE
		%s
		ORDER BY ji.GUID`, where)
	rows, err := a.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("查询规则 GUID 失败: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// ParamRulesByItemGUIDs 按 itemGUID 列表回显规则详情（不限 parentGUID —— 0 表示按 GUID 全集）
func (a *JudgeAdapter) ParamRulesByItemGUIDs(ctx context.Context, styleCode string, parentGUID int64, guids []int64) ([]ParamRuleItem, error) {
	if !a.HasBackend() {
		return nil, fmt.Errorf("judge 库未启用")
	}
	if len(guids) == 0 {
		return nil, nil
	}
	conds, args := a.buildWhere(styleCode, parentGUID, "", 0)
	if len(guids) > 0 {
		in := make([]string, len(guids))
		for i, g := range guids {
			in[i] = "@p" + strconv.Itoa(len(args)+i+1)
			args = append(args, g)
		}
		conds = append(conds, "ji.GUID IN ("+strings.Join(in, ",")+")")
	}
	where := "WHERE " + strings.Join(conds, " AND ")
	q := fmt.Sprintf(`
		SELECT
			ji.GUID AS itemGUID,
			ISNULL(p.PARA_CODE, '') AS paraCode,
			ISNULL(p.PARA_NAME, '') AS paraName,
			ISNULL(p.PARA_UNIT, '') AS paraUnit,
			ISNULL(p.PARA_CLASS_GUID, 0) AS paraClassGUID,
			ji.ALGORITHM_GUID AS algorithmGUID,
			ISNULL(alg.ALGORITHM_NAME, '') AS algorithmName,
			ISNULL(alg.ALGORITHM_FUN, '') AS algorithmFun,
			ji.JUDGE_GUID AS judgeGUID,
			ISNULL(j.JUDGE_CODE, '') AS judgeCode,
			ISNULL(j.TIME_OUT, '') AS timeOut,
			ISNULL(j.IS_EFT_SEQ, '') AS isEftSeq,
			ISNULL(j.PRENEX_FLAG, '') AS prenexFlag,
			ISNULL(j.ORDER_BY, 0) AS orderBy,
			ji.ITEM_DESC AS itemDesc
		FROM B_JUDGE_ITEM ji
		LEFT JOIN B_JUDGE j       ON ji.JUDGE_GUID = j.GUID
		LEFT JOIN B_ALGORITHM alg ON ji.ALGORITHM_GUID = alg.GUID
		LEFT JOIN B_PARAM p       ON ji.PARA_CODE = p.PARA_CODE
		%s
		ORDER BY ji.GUID`, where)
	rows, err := a.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("按 GUID 回显规则失败: %w", err)
	}
	defer rows.Close()
	var items []ParamRuleItem
	for rows.Next() {
		var r ParamRuleItem
		if err := rows.Scan(
			&r.ItemGUID, &r.ParaCode, &r.ParaName, &r.ParaUnit, &r.ParaClassGUID,
			&r.AlgorithmGUID, &r.AlgorithmName, &r.AlgorithmFun,
			&r.JudgeGUID, &r.JudgeCode, &r.Timeout, &r.IsEftSeq, &r.PrenexFlag, &r.OrderBy,
			&r.ItemDesc,
		); err != nil {
			return nil, err
		}
		_ = a.fillCmdInfo(ctx, &r)
		r.Values = a.fetchValues(ctx, "B_JUDGE_ITEM", "GUID", r.ItemGUID)
		items = append(items, r)
	}
	return items, nil
}

// Algorithms 加载算法列表
func (a *JudgeAdapter) Algorithms(ctx context.Context) ([]AlgorithmDTO, error) {
	if !a.HasBackend() {
		return nil, fmt.Errorf("judge 库未启用")
	}
	rows, err := a.db.QueryContext(ctx, `
		SELECT GUID, ISNULL(ALGORITHM_NAME,''), ISNULL(ALGORITHM_FUN,''),
		       ISNULL(ALGORITHM_USE_TYPE,''), ISNULL(ALGORITHM_DESC,'')
		FROM B_ALGORITHM
		WHERE ALGORITHM_FUN IS NOT NULL AND LEN(LTRIM(RTRIM(ALGORITHM_FUN))) > 0
		ORDER BY GUID`)
	if err != nil {
		return nil, fmt.Errorf("查询算法列表失败: %w", err)
	}
	defer rows.Close()
	var out []AlgorithmDTO
	for rows.Next() {
		var x AlgorithmDTO
		if err := rows.Scan(&x.AlgorithmGUID, &x.AlgorithmName, &x.AlgorithmFun, &x.AlgorithmUseType, &x.AlgorithmDesc); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, nil
}

// Styles 列出可用型号
func (a *JudgeAdapter) Styles(ctx context.Context) ([]StyleDTO, error) {
	if !a.HasBackend() {
		return nil, fmt.Errorf("judge 库未启用")
	}
	rows, err := a.db.QueryContext(ctx, `
		SELECT GUID, ISNULL(STYLE_CODE,''), ISNULL(STYLE_NAME,'')
		FROM G_STYLE ORDER BY STYLE_CODE`)
	if err != nil {
		return nil, fmt.Errorf("查询型号失败: %w", err)
	}
	defer rows.Close()
	var out []StyleDTO
	for rows.Next() {
		var s StyleDTO
		if err := rows.Scan(&s.StyleGUID, &s.StyleCode, &s.StyleName); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

// DataVersions 列出指定型号下的批次/卫星
func (a *JudgeAdapter) DataVersions(ctx context.Context, styleCode string) ([]DataVersionDTO, error) {
	if !a.HasBackend() {
		return nil, fmt.Errorf("judge 库未启用")
	}
	rows, err := a.db.QueryContext(ctx, `
		SELECT TOP 1000 s.SATELITE_GUID, ISNULL(s.SATELITE_NAME,''), ISNULL(b.BATH_NAME, s.SATELITE_NAME)
		FROM G_SATELITE s
		LEFT JOIN G_BATH b ON s.PARENT_GUID = b.GATH_GUID
		LEFT JOIN G_STYLE st ON s.STYLE_GUID = st.GUID
		WHERE st.STYLE_CODE = @p1
		ORDER BY s.SATELITE_GUID`, styleCode)
	if err != nil {
		return nil, fmt.Errorf("查询批次/卫星失败: %w", err)
	}
	defer rows.Close()
	var out []DataVersionDTO
	for rows.Next() {
		var d DataVersionDTO
		if err := rows.Scan(&d.ParentGUID, &d.SatelliteName, &d.Label); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// ParaClasses 列出指定型号的参数包分组（系统分类 → 参数包）
func (a *JudgeAdapter) ParaClasses(ctx context.Context, styleCode string) ([]ParaClassGroup, error) {
	if !a.HasBackend() {
		return nil, fmt.Errorf("judge 库未启用")
	}
	rows, err := a.db.QueryContext(ctx, `
		SELECT sys.GUID AS sysGUID, ISNULL(sys.SYS_CLASS_NAME,''), ISNULL(sys.SYS_CLASS_CODE,''),
		       pc.GUID AS pkgGUID, ISNULL(pc.CLASS_NAME,''), ISNULL(pc.MODIFY_DESC,'')
		FROM B_PARA_CLASS pc
		LEFT JOIN B_PARA_SYS_CLASS sys ON pc.SYS_CLASS_GUID = sys.GUID
		LEFT JOIN G_STYLE st ON pc.STYLE_GUID = st.GUID
		WHERE st.STYLE_CODE = @p1
		ORDER BY sys.ORDER_BY, pc.ORDER_BY`, styleCode)
	if err != nil {
		return nil, fmt.Errorf("查询参数包分组失败: %w", err)
	}
	defer rows.Close()
	groups := map[int64]*ParaClassGroup{}
	order := []int64{}
	for rows.Next() {
		var sysGUID, pkgGUID int64
		var sysName, sysCode, pkgName, pkgDesc string
		if err := rows.Scan(&sysGUID, &sysName, &sysCode, &pkgGUID, &pkgName, &pkgDesc); err != nil {
			return nil, err
		}
		g, ok := groups[sysGUID]
		if !ok {
			g = &ParaClassGroup{SysClassGUID: sysGUID, SysClassName: sysName, SysClassCode: sysCode}
			groups[sysGUID] = g
			order = append(order, sysGUID)
		}
		g.Children = append(g.Children, ParaClassDTO{
			ParaClassGUID: pkgGUID, ClassName: pkgName, ModifyDesc: pkgDesc,
		})
	}
	out := make([]ParaClassGroup, 0, len(order))
	for _, k := range order {
		out = append(out, *groups[k])
	}
	return out, nil
}

// AuthedSatellites 授权卫星树（用于前端 /api/satellite/authed-satellites）
func (a *JudgeAdapter) AuthedSatellites(ctx context.Context) ([]SatelliteGroupNode, error) {
	if !a.HasBackend() {
		// 无判读库时返回空数组，让前端给出明确空状态
		return []SatelliteGroupNode{}, nil
	}
	rows, err := a.db.QueryContext(ctx, `
		SELECT TOP 500
			CAST(st.GUID AS BIGINT) AS styleGUID, ISNULL(st.STYLE_NAME, st.STYLE_CODE) AS styleName,
			CAST(b.GATH_GUID AS BIGINT) AS bathGUID, ISNULL(b.BATH_NAME, '') AS bathName,
			CAST(s.SATELITE_GUID AS BIGINT) AS satGUID, ISNULL(s.SATELITE_NAME, '') AS satName,
			CAST(s.SATELITE_SERIALNUM AS BIGINT) AS serial
		FROM G_STYLE st
		LEFT JOIN G_BATH b ON b.STYLE_GUID = st.GUID
		LEFT JOIN G_SATELITE s ON s.PARENT_GUID = b.GATH_GUID
		ORDER BY st.STYLE_CODE, b.BATH_NAME, s.SATELITE_NAME`)
	if err != nil {
		return nil, fmt.Errorf("查询授权卫星失败: %w", err)
	}
	defer rows.Close()

	styleMap := map[int64]*SatelliteGroupNode{}
	styleOrder := []int64{}
	bathMap := map[int64]*SatelliteGroupNode{}

	for rows.Next() {
		var styleGUID, bathGUID, satGUID, serial int64
		var styleName, bathName, satName string
		if err := rows.Scan(&styleGUID, &styleName, &bathGUID, &bathName, &satGUID, &satName, &serial); err != nil {
			return nil, err
		}
		st, ok := styleMap[styleGUID]
		if !ok {
			st = &SatelliteGroupNode{
				Label:    styleName,
				Value:    "style-" + strconv.FormatInt(styleGUID, 10),
				Children: []SatelliteGroupNode{},
			}
			styleMap[styleGUID] = st
			styleOrder = append(styleOrder, styleGUID)
		}
		if bathGUID == 0 {
			continue
		}
		bathKey := styleGUID*100000000 + bathGUID
		ba, ok := bathMap[bathKey]
		if !ok {
			ba = &SatelliteGroupNode{
				Label:    bathName,
				Value:    "bath-" + strconv.FormatInt(bathGUID, 10),
				Children: []SatelliteGroupNode{},
			}
			bathMap[bathKey] = ba
			st.Children = append(st.Children, *ba)
		}
		if satGUID == 0 {
			continue
		}
		// value 用 SERIALNUM（前端 store 用它当 selectedSatelliteIds 数组末项）
		serialStr := strconv.FormatInt(serial, 10)
		if serial == 0 {
			serialStr = strconv.FormatInt(satGUID, 10)
		}
		leaf := SatelliteGroupNode{
			Label:   satName,
			Value:   serialStr,
			SatGUID: strconv.FormatInt(satGUID, 10),
		}
		// 找到该 bath 节点追加卫星叶
		for i := range st.Children {
			if st.Children[i].Value == "bath-"+strconv.FormatInt(bathGUID, 10) {
				st.Children[i].Children = append(st.Children[i].Children, leaf)
				break
			}
		}
	}

	out := make([]SatelliteGroupNode, 0, len(styleOrder))
	for _, k := range styleOrder {
		st := styleMap[k]
		out = append(out, *st)
	}
	return out, nil
}

// ===== 内部辅助 =====

func (a *JudgeAdapter) buildWhere(styleCode string, parentGUID int64, keyword string, paraClassGUID int64) ([]string, []any) {
	var conds []string
	var args []any
	idx := 1
	if styleCode != "" {
		conds = append(conds, fmt.Sprintf("j.STYLE_CODE = @p%d", idx))
		args = append(args, styleCode)
		idx++
	}
	if parentGUID > 0 {
		conds = append(conds, fmt.Sprintf("(j.PARENT_GUID = @p%d OR j.PARENT_GUID = 0)", idx))
		args = append(args, parentGUID)
		idx++
	}
	if keyword != "" {
		conds = append(conds, fmt.Sprintf(
			"(p.PARA_CODE LIKE @p%d OR p.PARA_NAME LIKE @p%d OR j.JUDGE_CODE LIKE @p%d OR j.JUDGE_NAME LIKE @p%d)",
			idx, idx, idx, idx))
		args = append(args, "%"+keyword+"%")
		idx++
	}
	if paraClassGUID > 0 {
		conds = append(conds, fmt.Sprintf("p.PARA_CLASS_GUID = @p%d", idx))
		args = append(args, paraClassGUID)
		idx++
	}
	return conds, args
}

// fillCmdInfo 关联指令编码/名称（B_JUDGE.PARA_CODE → B_CMD.PARA_CODE）
func (a *JudgeAdapter) fillCmdInfo(ctx context.Context, r *ParamRuleItem) error {
	if r.ParaCode == "" {
		return nil
	}
	var cmdCode, cmdName string
	err := a.db.QueryRowContext(ctx, `
		SELECT TOP 1 ISNULL(PARA_CODE,''), ISNULL(PARA_NAME,'')
		FROM B_CMD WHERE PARA_CODE = @p1`, r.ParaCode).Scan(&cmdCode, &cmdName)
	if err == nil {
		r.CmdCode = cmdCode
		r.CmdName = cmdName
	}
	return nil
}

// fetchValues 取 VALUE01~VALUE20 非空项（键 "1".."20"）
func (a *JudgeAdapter) fetchValues(ctx context.Context, table, keyCol string, id int64) map[string]string {
	cols := make([]string, 0, 20)
	placeholders := make([]string, 0, 20)
	for i := 1; i <= 20; i++ {
		cols = append(cols, fmt.Sprintf("VALUE%02d", i))
	}
	_ = cols
	q := `SELECT VALUE01,VALUE02,VALUE03,VALUE04,VALUE05,VALUE06,VALUE07,VALUE08,VALUE09,VALUE10,
	             VALUE11,VALUE12,VALUE13,VALUE14,VALUE15,VALUE16,VALUE17,VALUE18,VALUE19,VALUE20
	      FROM ` + table + ` WHERE ` + keyCol + ` = @p1`
	row := a.db.QueryRowContext(ctx, q, id)
	values := make([]sql.NullString, 20)
	scanErr := row.Scan(
		&values[0], &values[1], &values[2], &values[3], &values[4],
		&values[5], &values[6], &values[7], &values[8], &values[9],
		&values[10], &values[11], &values[12], &values[13], &values[14],
		&values[15], &values[16], &values[17], &values[18], &values[19],
	)
	if scanErr != nil {
		return map[string]string{}
	}
	_ = placeholders
	out := map[string]string{}
	for i, v := range values {
		if v.Valid && strings.TrimSpace(v.String) != "" {
			// 对齐源仓 judge：键为 VALUE01~VALUE20（前端 ruleFormat / LNS 执行体均按此约定）
			out[fmt.Sprintf("VALUE%02d", i+1)] = v.String
		}
	}
	return out
}

// ParamCatalogItem 遥测参数目录项（版本统计勾选）
type ParamCatalogItem struct {
	ParaCode      string `json:"paraCode"`
	ParaName      string `json:"paraName"`
	ParaUnit      string `json:"paraUnit"`
	ParaClassGUID int64  `json:"paraClassGUID,string"`
}

// ParamListRequest 参数目录分页请求
type ParamListRequest struct {
	StyleCode         string
	ParentGUID        int64
	ParaClassGUID     int64
	Page              int
	PageSize          int
	Keyword           string
	VersionOnly       bool
	SoftwareCategory  string
}

// ParamListResponse 参数目录分页响应
type ParamListResponse struct {
	Items    []ParamCatalogItem `json:"items"`
	Total    int64              `json:"total,string"`
	Page     int                `json:"page"`
	PageSize int                `json:"pageSize"`
}

// Params 卫星下遥测参数目录（按 PARA_CODE 去重，供版本统计勾选）
func (a *JudgeAdapter) Params(ctx context.Context, req ParamListRequest) (*ParamListResponse, error) {
	if !a.HasBackend() {
		return nil, fmt.Errorf("judge 库未启用")
	}
	page, pageSize := req.Page, req.PageSize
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

	where, args := buildParamCatalogWhere(req.ParentGUID, req.ParaClassGUID, req.Keyword, req.VersionOnly, req.SoftwareCategory)
	countQ := `SELECT COUNT(*) FROM (SELECT PARA_CODE FROM B_PARAM ` + where + ` GROUP BY PARA_CODE) t`
	var total int64
	if err := a.db.QueryRowContext(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("统计 B_PARAM 失败: %w", err)
	}

	query := `
SELECT PARA_CODE,
       MAX(ISNULL(PARA_NAME, '')) AS PARA_NAME,
       MAX(ISNULL(PARA_UNIT, '')) AS PARA_UNIT,
       MAX(ISNULL(PARA_CLASS_GUID, 0)) AS PARA_CLASS_GUID
FROM B_PARAM
` + where + `
GROUP BY PARA_CODE
ORDER BY PARA_CODE
OFFSET @offset ROWS FETCH NEXT @limit ROWS ONLY`
	args = append(args, sql.Named("offset", offset), sql.Named("limit", pageSize))
	rows, err := a.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询 B_PARAM 失败: %w", err)
	}
	defer rows.Close()
	items := make([]ParamCatalogItem, 0)
	for rows.Next() {
		var it ParamCatalogItem
		if err := rows.Scan(&it.ParaCode, &it.ParaName, &it.ParaUnit, &it.ParaClassGUID); err != nil {
			return nil, fmt.Errorf("扫描 B_PARAM 失败: %w", err)
		}
		items = append(items, it)
	}
	return &ParamListResponse{Items: items, Total: total, Page: page, PageSize: pageSize}, rows.Err()
}

func buildParamCatalogWhere(parentGUID, paraClassGUID int64, keyword string, versionOnly bool, softwareCategory string) (string, []any) {
	where := "WHERE PARENT_GUID = @p1"
	args := []any{sql.Named("p1", parentGUID)}
	argIdx := 2
	if paraClassGUID > 0 {
		where += fmt.Sprintf(" AND PARA_CLASS_GUID = @p%d", argIdx)
		args = append(args, sql.Named(fmt.Sprintf("p%d", argIdx), paraClassGUID))
		argIdx++
	}
	if versionOnly {
		where += fmt.Sprintf(" AND PARA_NAME LIKE @p%d", argIdx)
		args = append(args, sql.Named(fmt.Sprintf("p%d", argIdx), "%版本%"))
		argIdx++
		switch strings.TrimSpace(softwareCategory) {
		case "FPGA":
			where += fmt.Sprintf(" AND PARA_NAME LIKE @p%d", argIdx)
			args = append(args, sql.Named(fmt.Sprintf("p%d", argIdx), "%FPGA%"))
			argIdx++
		case "CPU软件":
			where += fmt.Sprintf(" AND PARA_NAME NOT LIKE @p%d", argIdx)
			args = append(args, sql.Named(fmt.Sprintf("p%d", argIdx), "%FPGA%"))
			argIdx++
		}
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		where += fmt.Sprintf(" AND (PARA_CODE LIKE @p%d OR PARA_NAME LIKE @p%d)", argIdx, argIdx+1)
		args = append(args,
			sql.Named(fmt.Sprintf("p%d", argIdx), like),
			sql.Named(fmt.Sprintf("p%d", argIdx+1), like),
		)
	}
	_ = argIdx
	return where, args
}

// ===== 同构 DTO（给前端 API 返回用；尽量与前端 judge/types 对齐） =====

// StyleOption 型号
type StyleDTO struct {
	StyleGUID int64  `json:"styleGUID,string"`
	StyleCode string `json:"styleCode"`
	StyleName string `json:"styleName"`
}

// DataVersion 批次/卫星
type DataVersionDTO struct {
	ParentGUID   int64  `json:"parentGUID,string"`
	SatelliteName string `json:"satelliteName"`
	Label        string `json:"label"`
}

// ParaClassDTO 参数包
type ParaClassDTO struct {
	ParaClassGUID int64  `json:"paraClassGUID,string"`
	ClassName     string `json:"className"`
	ModifyDesc    string `json:"modifyDesc"`
}

// ParaClassGroup 参数包分组
type ParaClassGroup struct {
	SysClassGUID  int64          `json:"sysClassGUID,string"`
	SysClassName  string         `json:"sysClassName"`
	SysClassCode  string         `json:"sysClassCode"`
	Children      []ParaClassDTO `json:"children"`
}

// SatelliteGroupNode 卫星树节点
type SatelliteGroupNode struct {
	Label    string                `json:"label"`
	Value    string                `json:"value"`
	SatGUID  string                `json:"satGUID,omitempty"`
	Children []SatelliteGroupNode  `json:"children,omitempty"`
}