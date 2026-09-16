package snowflake

import (
	"sync"
	"testing"
)

func TestNext_Monotonic(t *testing.T) {
	MustInit(1)
	a := Next()
	b := Next()
	c := Next()
	if !(a < b && b < c) {
		t.Fatalf("ids not monotonic: a=%d b=%d c=%d", a, b, c)
	}
}

func TestNext_DifferentMachines(t *testing.T) {
	MustInit(1)
	a := Next()
	MustInit(2) // 注：因 once.Do 不会真正重启，但不影响比较逻辑
	b := Next()
	// 同一进程 nodeID 固定，所以 a 和 b 仍然来自同一个 sonyflake 实例
	// —— 仅验证单调性（更全面的跨机器测试需要多进程）
	if a >= b {
		t.Fatalf("expected monotonic ids, got a=%d b=%d", a, b)
	}
}

func TestNext_DoesNotPanic(t *testing.T) {
	// 即使未调用 InitOnce 也应该安全降级
	// 注：因为 once.Do 已经把实例初始化过了，这里只是再压一压
	id := Next()
	if id <= 0 {
		t.Fatalf("expected positive id, got %d", id)
	}
}

func TestNext_Concurrency(t *testing.T) {
	MustInit(7)
	const N = 5000
	const goroutines = 10
	seen := sync.Map{}
	var wg sync.WaitGroup
	for gID := 0; gID < goroutines; gID++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			seenSet := make(map[int64]struct{}, N)
			for i := 0; i < N; i++ {
				id := Next()
				if _, dup := seenSet[id]; dup {
					t.Errorf("duplicate id within goroutine: %d", id)
					return
				}
				seenSet[id] = struct{}{}
				seen.Store(id, struct{}{})
			}
		}()
	}
	wg.Wait()
	count := 0
	seen.Range(func(_, _ any) bool { count++; return true })
	if count != N*goroutines {
		t.Fatalf("expected %d unique ids, got %d", N*goroutines, count)
	}
}
