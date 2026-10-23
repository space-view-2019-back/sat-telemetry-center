package dailyreport

import "strings"

// 星上软件类别（对齐甲方模板：CPU软件 / FPGA）
const (
	SoftwareCategoryCPU  = "CPU软件"
	SoftwareCategoryFPGA = "FPGA"
)

// InferSoftwareCategory 根据参数名称推断软件类别（供添加时默认填充，可被用户覆盖）
func InferSoftwareCategory(paraName string) string {
	name := strings.TrimSpace(paraName)
	if name == "" {
		return ""
	}
	upper := strings.ToUpper(name)
	if strings.Contains(upper, "FPGA") {
		return SoftwareCategoryFPGA
	}
	if strings.Contains(name, "软件") || strings.Contains(upper, "CPU") || strings.Contains(name, "引导") {
		return SoftwareCategoryCPU
	}
	return ""
}

// DefaultSoftwareName 默认软件显示名：优先参数名，空则退回代号
func DefaultSoftwareName(paraCode, paraName string) string {
	if n := strings.TrimSpace(paraName); n != "" {
		return n
	}
	return strings.TrimSpace(paraCode)
}
