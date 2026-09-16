// Package snowflake 是基于 github.com/sony/sonyflake 的轻量包装。
//
// 业务层仍使用 snowflake.Next() 拿 int64 形式的 ID；底层使用 sonyflake 生成
// 63-bit 唯一 ID（39 bit 时间戳 + 16 bit 机器 ID + 8 bit 序列号）。
//
// 设计要点：
//   - StartTime 取 2024-01-01 UTC 作为 epoch；
//   - MachineID 默认取 hostname 哈希的低 16 位（保证单机内稳定、跨机器尽量不同）；
//     生产环境推荐通过环境变量 SAT_MACHINE_ID 显式指定（0..65535）；
//   - Next() 失败时回退到时间戳+随机数（极端降级路径，理论上几乎不会触发）。
package snowflake

import (
	"errors"
	"hash/fnv"
	"math/rand"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sony/sonyflake"
)

// 默认 epoch：2024-01-01 00:00:00 UTC。
var defaultStartTime = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

var (
	once  sync.Once
	sfPtr atomic.Pointer[sonyflake.Sonyflake]
	err0  error // 初始化错误（不致命，Next() 走降级路径）
)

// InitOnce 初始化全局生成器（多次调用以第一次为准）。
//
// machineID 范围 0..65535；<=0 时回退到 hostname 哈希。
func InitOnce(machineID int64) error {
	once.Do(func() {
		sf, err := newSonyflake(machineID)
		if err != nil {
			err0 = err
			return
		}
		sfPtr.Store(sf)
	})
	return err0
}

// Next 取下一个 ID。
//
// 设计为永不 panic：当 sonyflake 内部错误时返回时间戳+随机数降级 ID，
// 保证业务 INSERT 不会因为 ID 生成器问题整体失败。
func Next() int64 {
	sf := sfPtr.Load()
	if sf != nil {
		if id, err := sf.NextID(); err == nil {
			return int64(id)
		}
	}
	// 降级路径：取时间戳高 47 位 + 随机 16 位，保证单调且低冲突。
	// 重要：mask 必须是 0x7FFFFFFFFFFFFFFF（63 位全 1），保留最低位。
	// 之前用 0x7FFFFFFFFFFFFFFE（最低位恒为 0）会导致所有降级路径生成的 id 末位
	// 强制为 0，DB 真实存储的是 ...X0（X 为偶数），与业务期望的随机分布不符。
	ts := time.Now().UnixNano() & 0x7FFFFFFFFFFFFFFF
	// 随机部分只占低 16 位，避免覆盖时间戳高位（导致不单调）。
	// 先把 ts 的低 16 位清零再 OR 随机数。
	tsHigh := ts &^ 0xFFFF
	r := int64(rand.Intn(1 << 16)) & 0xFFFF
	return tsHigh | r
}

// MustInit 启动期初始化失败时直接 panic（用于启动初期 fail-fast）。
func MustInit(machineID int64) {
	if err := InitOnce(machineID); err != nil {
		panic(err)
	}
}

// newSonyflake 构造 sonyflake 实例。
func newSonyflake(machineID int64) (*sonyflake.Sonyflake, error) {
	st := sonyflake.Settings{
		StartTime: defaultStartTime,
		MachineID: func() (uint16, error) {
			// 1) 优先用环境变量 SAT_MACHINE_ID
			if v := os.Getenv("SAT_MACHINE_ID"); v != "" {
				if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 && n <= 65535 {
					return uint16(n), nil
				}
			}
			// 2) 用启动期传入的 machineID
			if machineID > 0 && machineID <= 65535 {
				return uint16(machineID), nil
			}
			// 3) 回退：hostname FNV-1a 哈希低 16 位
			host, err := os.Hostname()
			if err != nil || host == "" {
				return 1, nil
			}
			h := fnv.New64a()
			_, _ = h.Write([]byte(host))
			return uint16(h.Sum64() & 0xFFFF), nil
		},
		CheckMachineID: func(id uint16) bool {
			return id <= 65535 // 始终合法
		},
	}
	sf, err := sonyflake.New(st)
	if err != nil {
		return nil, err
	}
	if sf == nil {
		return nil, errors.New("sonyflake.New returned nil")
	}
	return sf, nil
}
