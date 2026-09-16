// Package rule - checksum.go: 表达式 Checksum 计算（文档 §21）。
package rule

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
)

// ChecksumInput 校验和所需输入。
type ChecksumInput struct {
	NormalizedTreeJSON  string
	SlotExpression      string
	SlotMappingJSON     string
	MissingDataPolicy   string
	EngineType          string
	ExprVersion         string
	CompilerVersion     string
	HostRegistryVersion string
	NormalizationPolicyVersion string
}

// ComputeChecksum 计算 SHA-256。
//
// 与文档 §21 一致：覆盖所有影响执行语义的内容；不只对显示表达式做。
func ComputeChecksum(in ChecksumInput) string {
	parts := []string{
		in.NormalizedTreeJSON,
		in.SlotExpression,
		in.SlotMappingJSON,
		in.MissingDataPolicy,
		in.EngineType,
		in.ExprVersion,
		in.CompilerVersion,
		in.HostRegistryVersion,
		in.NormalizationPolicyVersion,
	}
	sum := sha256.Sum256([]byte(joinLines(parts)))
	return hex.EncodeToString(sum[:])
}

func joinLines(ss []string) string {
	out := ""
	for i, s := range ss {
		if i > 0 {
			out += "\n"
		}
		out += s
	}
	return out
}

// I64ToStr 数字 ID 转字符串（仅在测试中用到，方便对照）。
func I64ToStr(i int64) string { return strconv.FormatInt(i, 10) }
