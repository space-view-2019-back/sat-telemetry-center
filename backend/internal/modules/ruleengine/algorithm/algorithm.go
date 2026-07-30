// Package algorithm 定义所有规则算法需实现的接口与分类常量。
package algorithm

import "context"

// Category 算法分类。
type Category string

const (
	CategoryCount    Category = "count"    // 计数
	CategoryChange   Category = "change"   // 变化
	CategoryTrend    Category = "trend"    // 趋势
	CategoryState    Category = "state"    // 状态
	CategoryThresh   Category = "threshold"// 阈值
	CategoryStat     Category = "stat"     // 统计
	CategoryMulti    Category = "multi"    // 多参数
)

// Input 是算法输入。
type Input struct {
	Param string                 `json:"param"`
	Value float64                `json:"value"`
	Time  int64                  `json:"time"`
	Extra map[string]any         `json:"extra,omitempty"`
	Multi map[string]float64     `json:"multi,omitempty"`
}

// Output 是算法输出。
type Output struct {
	Result  string         `json:"result"`  // "ok" | "warn" | "fail"
	Score   float64        `json:"score"`   // 0-1 置信度
	Message string         `json:"message"` // 人类可读描述
	Detail  map[string]any `json:"detail,omitempty"`
}

// Algorithm 是所有算法的统一接口。
type Algorithm interface {
	Name() string
	Category() Category
	Run(ctx context.Context, in Input) (Output, error)
}

// Registry 维护所有算法的注册表。
type Registry struct {
	items map[string]Algorithm
}

// NewRegistry 创建一个空注册表。
func NewRegistry() *Registry {
	return &Registry{items: map[string]Algorithm{}}
}

// Register 注册一个算法。
func (r *Registry) Register(a Algorithm) {
	r.items[a.Name()] = a
}

// Get 返回名称对应的算法。
func (r *Registry) Get(name string) (Algorithm, bool) {
	a, ok := r.items[name]
	return a, ok
}

// All 返回所有已注册算法。
func (r *Registry) All() []Algorithm {
	out := make([]Algorithm, 0, len(r.items))
	for _, a := range r.items {
		out = append(out, a)
	}
	return out
}
