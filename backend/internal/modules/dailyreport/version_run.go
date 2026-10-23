package dailyreport

import (
	"strings"
	"time"

	"sat-telemetry-eval/backend/internal/modules/paramjudge"
)

// buildVersionRunRows 按配置项拉取周期内全部遥测点，每点一行（含出现时刻）
func buildVersionRunRows(cfgs []VersionItemDTO, facts *periodFactsProvider) []RunVersionItemDTO {
	if len(cfgs) == 0 {
		return nil
	}
	rows := make([]RunVersionItemDTO, 0)
	for i, it := range cfgs {
		softName := trimOrDefault(it.SoftwareName, DefaultSoftwareName(it.ParaCode, it.ParaName))
		cat := it.SoftwareCategory
		if cat == "" {
			cat = InferSoftwareCategory(it.ParaName)
		}
		baseSort := (i + 1) * 100000
		pts := facts.GetSeriesPoints(it.ParaCode)
		if len(pts) == 0 {
			rows = append(rows, RunVersionItemDTO{
				ParaCode:         it.ParaCode,
				ParaName:         it.ParaName,
				SoftwareName:     softName,
				SoftwareCategory: cat,
				Remark:           it.Remark,
				ActualValue:      "",
				EventTime:        "",
				SortOrder:        baseSort,
			})
			continue
		}
		for j, pt := range pts {
			rows = append(rows, RunVersionItemDTO{
				ParaCode:         it.ParaCode,
				ParaName:         it.ParaName,
				SoftwareName:     softName,
				SoftwareCategory: cat,
				Remark:           it.Remark,
				ActualValue:      formatEngValue(pt.Value),
				EventTime:        formatSeriesPointTime(pt),
				SortOrder:        baseSort + j,
			})
		}
	}
	return rows
}

func trimOrDefault(s, fallback string) string {
	if t := strings.TrimSpace(s); t != "" {
		return t
	}
	return fallback
}

func formatSeriesPointTime(pt paramjudge.SeriesPoint) string {
	if pt.Time.IsZero() {
		return ""
	}
	return pt.Time.Format(time.RFC3339)
}
