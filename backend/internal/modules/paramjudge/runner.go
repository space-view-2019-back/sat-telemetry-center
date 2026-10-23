package paramjudge

import (
	"fmt"
	"sync"
	"time"

	"github.com/dop251/goja"
)

// ParamAlgorithmExecutor 每日报告参数判读执行器（对接 B_ALGORITHM.AlgorithmFun）。
// 与 algorithm.AlgorithmExecutor（Facts 型内置算法）独立，便于后续接入 Go/Python 等实现。
type ParamAlgorithmExecutor interface {
	Execute(values map[string]string, algorithmFun string) (passed bool, err error)
}

// GojaParamAlgorithmExecutor 基于 goja 的 JS 算法执行器
type GojaParamAlgorithmExecutor struct {
	mu          sync.RWMutex
	programs    map[string]*goja.Program
	compileErrs map[string]error
}

// NewGojaParamAlgorithmExecutor 创建 JS 参数判读执行器
func NewGojaParamAlgorithmExecutor() *GojaParamAlgorithmExecutor {
	return &GojaParamAlgorithmExecutor{
		programs:    make(map[string]*goja.Program),
		compileErrs: make(map[string]error),
	}
}

func (e *GojaParamAlgorithmExecutor) compile(algorithmFun string) (*goja.Program, error) {
	e.mu.RLock()
	if prog, ok := e.programs[algorithmFun]; ok {
		e.mu.RUnlock()
		return prog, nil
	}
	if err, ok := e.compileErrs[algorithmFun]; ok {
		e.mu.RUnlock()
		return nil, err
	}
	e.mu.RUnlock()

	e.mu.Lock()
	defer e.mu.Unlock()

	if prog, ok := e.programs[algorithmFun]; ok {
		return prog, nil
	}
	if err, ok := e.compileErrs[algorithmFun]; ok {
		return nil, err
	}

	prog, err := goja.Compile("algorithm.js", algorithmFun, false)
	if err != nil {
		e.compileErrs[algorithmFun] = fmt.Errorf("编译算法脚本失败: %w", err)
		return nil, e.compileErrs[algorithmFun]
	}
	e.programs[algorithmFun] = prog
	return prog, nil
}

// Execute 编译并运行 AlgorithmFun，将 values 注入运行时（VALUE01、VALUE02 …）
func (e *GojaParamAlgorithmExecutor) Execute(values map[string]string, algorithmFun string) (bool, error) {
	prog, err := e.compile(algorithmFun)
	if err != nil {
		return false, err
	}

	vm := goja.New()
	for k, v := range values {
		vm.Set(k, v)
	}

	if _, err := vm.RunProgram(prog); err != nil {
		return false, fmt.Errorf("运行算法脚本失败: %w", err)
	}

	result := vm.Get("result")
	if result != nil && !goja.IsUndefined(result) && !goja.IsNull(result) {
		if b, ok := result.Export().(bool); ok {
			return b, nil
		}
		return false, fmt.Errorf("脚本 result 非布尔值: %v", result.Export())
	}
	// 脚本无异常且未设置 result 时默认通过
	return true, nil
}

// ParamJudgeRunner 按 AlgorithmGUID 选择执行器（legacy LNS 函数名 / goja JS）
type ParamJudgeRunner struct {
	byGUID        map[int64]ParamAlgorithmExecutor
	legacyExec    ParamAlgorithmExecutor
	defaultExec   ParamAlgorithmExecutor
	factsProvider TelemetryFactsProvider
}

// NewParamJudgeRunner 创建参数判读运行器
func NewParamJudgeRunner() *ParamJudgeRunner {
	return &ParamJudgeRunner{
		byGUID:      make(map[int64]ParamAlgorithmExecutor),
		legacyExec:  NewLegacyLNSParamAlgorithmExecutor(nil),
		defaultExec: NewGojaParamAlgorithmExecutor(),
	}
}

// SetTelemetryFactsProvider 注入遥测工程值提供者（未设置时仅做配置校验）
func (r *ParamJudgeRunner) SetTelemetryFactsProvider(provider TelemetryFactsProvider) {
	if provider == nil {
		provider = NopTelemetryFactsProvider{}
	}
	r.factsProvider = provider
	r.legacyExec = NewLegacyLNSParamAlgorithmExecutor(provider)
}

// HasTelemetry 是否已接入遥测数据源
func (r *ParamJudgeRunner) HasTelemetry() bool {
	return r.factsProvider != nil && r.factsProvider.HasTelemetry()
}

// GetEngValue 按参数代号取工程值（不存在返回 false）
func (r *ParamJudgeRunner) GetEngValue(paraCode string) (float64, bool) {
	if r.factsProvider == nil {
		return 0, false
	}
	return r.factsProvider.GetEngValue(paraCode)
}

// GetSeries 按参数代号取时间序列（无数据返回 nil）
func (r *ParamJudgeRunner) GetSeries(paraCode string) []float64 {
	if r.factsProvider == nil {
		return nil
	}
	return r.factsProvider.GetSeries(paraCode)
}

// Register 为指定算法 GUID 注册专用执行器（如 Go 原生实现）
func (r *ParamJudgeRunner) Register(guid int64, exec ParamAlgorithmExecutor) {
	r.byGUID[guid] = exec
}

// Execute 执行单条规则判读
func (r *ParamJudgeRunner) Execute(guid int64, values map[string]string, algorithmFun string) (bool, error) {
	if exec, ok := r.byGUID[guid]; ok {
		return exec.Execute(values, algorithmFun)
	}
	if IsLegacyAlgorithmFun(algorithmFun) {
		return r.legacyExec.Execute(values, algorithmFun)
	}
	return r.defaultExec.Execute(values, algorithmFun)
}

// LastFailAt 最近一次 legacy 判读捕获的异常点时间（非 legacy / 无时间则为零）
func (r *ParamJudgeRunner) LastFailAt() time.Time {
	if r == nil {
		return time.Time{}
	}
	if leg, ok := r.legacyExec.(*LegacyLNSParamAlgorithmExecutor); ok {
		return leg.LastFailAt()
	}
	return time.Time{}
}
