// Package exprhost 提供 Expr 运行时的 Go 宿主函数注册。
//
// 顶层 options.go：构造 judge.ExprOptions 给 expr.Compile 使用。
//
// 新结构（2026-08 重构）：仅注册 11 个新算子；删除 eq/neq/gt/gte/lt/lte/between/outside。
// HostRegistryVersion / CompilerVersion 升到 v2。
package exprhost

import (
	"github.com/expr-lang/expr"

	"sat-telemetry-eval/backend/internal/modules/judge/model"
)

// ExprVersion 锁定的 expr-lang/expr 版本（与 go.mod 保持一致，由 build 校验）。
//
// 升级时同步修改本字符串并 bump rule_revision.compiler_version。
const ExprVersion = "1.16.7"

// HostRegistryVersion 宿主函数注册表版本。
//
// 修改 functions.go 后必须同步 +1；否则运行中的 Program 仍会拿到旧实现。
// 2026-08 重构：从 v1 升级到 v2（新算子）。
const HostRegistryVersion = "v2"

// NormalizationPolicyVersion NUMBER 标准化策略版本。
//
// 2026-08 重构：从 v1 升级到 v2（删除 accessType / right type 归一化）。
const NormalizationPolicyVersion = "v2"

// CompilerVersion 条件树编译器版本。
//
// 2026-08 重构：从 v1 升级到 v2（删除 BETWEEN/OUTSIDE / Right 结构）。
const CompilerVersion = "v2"

// JudgeExprOptions 返回 expr.Compile 使用的所有 Option：
//   - env 类型：model.JudgeEnv（只暴露 C 切片，已删除 P）
//   - AsBool：要求表达式结果为 bool
//   - 11 个宿主函数
//
// 任何函数 / 类型的修改都必须 bump HostRegistryVersion / CompilerVersion。
func JudgeExprOptions() []expr.Option {
	return []expr.Option{
		expr.Env(model.JudgeEnv{}),
		expr.AsBool(),

		// 计数类
		expr.Function("mod_add", hostModAdd,
			new(func(model.JudgeValue, float64, float64, float64) bool),
		),

		// 阈值类
		expr.Function("in_range", hostInRange,
			new(func(model.JudgeValue, float64, float64) bool),
		),
		expr.Function("out_of_range", hostOutOfRange,
			new(func(model.JudgeValue, float64, float64) bool),
		),
		expr.Function("gte", hostGte,
			new(func(model.JudgeValue, float64) bool),
		),
		expr.Function("lte", hostLte,
			new(func(model.JudgeValue, float64) bool),
		),

		// 状态类（v01 走 string 路径，由 host 内 parseValueList 解析）
		expr.Function("in_values", hostInValues,
			new(func(model.JudgeValue, string) bool),
		),
		expr.Function("not_in_values", hostNotInValues,
			new(func(model.JudgeValue, string) bool),
		),

		// 趋势类（本期占位）
		expr.Function("increasing", hostIncreasing,
			new(func(model.JudgeValue) bool),
		),
		expr.Function("decreasing", hostDecreasing,
			new(func(model.JudgeValue) bool),
		),

		// 更新类
		expr.Function("update", hostUpdate,
			new(func(model.JudgeValue) bool),
		),
		expr.Function("skip_update", hostSkipUpdate,
			new(func(model.JudgeValue) bool),
		),
	}
}