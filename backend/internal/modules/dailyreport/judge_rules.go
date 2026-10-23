package dailyreport

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"sat-telemetry-eval/backend/internal/modules/paramjudge"
	"sat-telemetry-eval/backend/internal/platform/telemetrycache"
)

// RuleJudgeResult 单条规则判读结果
type RuleJudgeResult struct {
	ItemGUID      int64
	ParaCode      string
	ParaName      string
	ParaUnit      string
	CmdCode       string
	CmdName       string
	AlgorithmName string
	Values        map[string]string
	Remark        string
	ActualValue   string
	Passed        bool
	Message       string
	// EventTime 首个异常点时间（RFC3339；通过时为空）
	EventTime string
}

// buildAlgorithmFunMap 从算法列表构建 GUID → AlgorithmFun 映射（仅含非空脚本）
func buildAlgorithmFunMap(algorithms []AlgorithmDTO) map[int64]string {
	m := make(map[int64]string, len(algorithms))
	for _, alg := range algorithms {
		if alg.AlgorithmFun != "" {
			m[alg.AlgorithmGUID] = alg.AlgorithmFun
		}
	}
	return m
}

func buildItemRemarkMap(items []ConfigItemDTO) map[int64]string {
	m := make(map[int64]string, len(items))
	for _, it := range items {
		if g, err := strconv.ParseInt(it.ItemGUID, 10, 64); err == nil {
			m[g] = it.Remark
		}
	}
	return m
}

// judgeParamRules 同步判读规则列表，返回逐条明细
func judgeParamRules(
	rules []ParamRuleItem,
	algoMap map[int64]string,
	remarks map[int64]string,
	runner *paramjudge.ParamJudgeRunner,
) ([]RuleJudgeResult, int, int) {
	results := make([]RuleJudgeResult, 0, len(rules))
	passedCnt, failedCnt := 0, 0

	for _, rule := range rules {
		res := RuleJudgeResult{
			ItemGUID:      rule.ItemGUID,
			ParaCode:      rule.ParaCode,
			ParaName:      rule.ParaName,
			ParaUnit:      rule.ParaUnit,
			CmdCode:       rule.CmdCode,
			CmdName:       rule.CmdName,
			AlgorithmName: rule.AlgorithmName,
			Values:        rule.Values,
			Remark:        remarks[rule.ItemGUID],
		}

		algoFun, ok := algoMap[rule.AlgorithmGUID]
		if !ok {
			// 规则行已带 AlgorithmFun 时兜底（adapter 联表已取回）
			if strings.TrimSpace(rule.AlgorithmFun) != "" {
				algoFun = rule.AlgorithmFun
				ok = true
			}
		}
		if !ok {
			res.Passed = false
			res.Message = fmt.Sprintf("未找到有效算法 algorithmGUID=%d", rule.AlgorithmGUID)
			fmt.Printf("[DailyReport] 规则 itemGUID=%d 未找到有效算法 algorithmGUID=%d\n", rule.ItemGUID, rule.AlgorithmGUID)
			failedCnt++
			results = append(results, res)
			continue
		}

		passed, err := runner.Execute(rule.AlgorithmGUID, rule.Values, algoFun)
		if err != nil {
			res.Passed = false
			res.Message = err.Error()
			fmt.Printf("[DailyReport] 规则 itemGUID=%d algorithmGUID=%d 判读失败: %v\n", rule.ItemGUID, rule.AlgorithmGUID, err)
			failedCnt++
			results = append(results, res)
			continue
		}
		res.Passed = passed
		paraCode := rule.ParaCode
		if paraCode == "" {
			paraCode = rule.Values["VALUE01"]
		}
		series := runner.GetSeries(paraCode)
		if len(series) > 0 {
			res.ActualValue = formatSeriesRange(series)
		} else if v, ok := runner.GetEngValue(paraCode); ok {
			res.ActualValue = formatEngValue(v)
		} else if s, ok := telemetrycache.Default.Get(paraCode); ok {
			res.ActualValue = s
		}
		if passed {
			if len(series) > 0 {
				res.Message = fmt.Sprintf("判读正常（周期内 %d 点）", len(series))
			} else {
				res.Message = "判读正常"
			}
			passedCnt++
		} else {
			if len(series) > 0 {
				res.Message = fmt.Sprintf("判读异常（周期内 %d 点，实测 %s）", len(series), res.ActualValue)
			} else {
				res.Message = "判读异常"
			}
			if t := runner.LastFailAt(); !t.IsZero() {
				res.EventTime = t.In(time.Local).Format(time.RFC3339)
			}
			failedCnt++
		}
		results = append(results, res)
	}
	return results, passedCnt, failedCnt
}

// formatEngValue 格式化工程值为展示字符串
func formatEngValue(v float64) string {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if idx := strings.LastIndex(s, "."); idx >= 0 {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	return s
}

// formatSeriesRange 周期内实测范围：单值或 min ~ max（对齐日报页展示）
func formatSeriesRange(series []float64) string {
	if len(series) == 0 {
		return ""
	}
	minV, maxV := series[0], series[0]
	for _, v := range series[1:] {
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	if minV == maxV {
		return formatEngValue(minV)
	}
	return formatEngValue(minV) + " ~ " + formatEngValue(maxV)
}
