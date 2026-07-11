package base

import (
	"context"
	"sync"
	"testing"
)

// TestGetDataWithCtxCacheConcurrent 并发场景下不应重复调用 fn（验证双检锁正确性）
func TestGetDataWithCtxCacheConcurrent(t *testing.T) {
	ctx := WithStore(context.Background())
	var mu sync.Mutex
	callCount := 0

	fn := func() (int, error) {
		mu.Lock()
		callCount++
		mu.Unlock()
		return 42, nil
	}

	var wg sync.WaitGroup
	const goroutines = 100

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := GetDataWithCtxCache(ctx, "concurrent-key", fn)
			if err != nil || v != 42 {
				t.Errorf("unexpected result: v=%d err=%v", v, err)
			}
		}()
	}
	wg.Wait()

	if callCount != 1 {
		t.Fatalf("fn 被调用了 %d 次(期望 1 次), 双检锁并发保护失败", callCount)
	}
}

// TestResetDataWithCtxCacheConcurrent 并发读写不应 panic, 最终读到的值应完整
func TestResetDataWithCtxCacheConcurrent(t *testing.T) {
	ctx := WithStore(context.Background())

	// 预热缓存
	ResetDataWithCtxCache(ctx, "key", 0)

	var wg sync.WaitGroup
	const goroutines = 50

	// 一半写一半读
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(val int) {
			defer wg.Done()
			ResetDataWithCtxCache(ctx, "key", val)
		}(i)
	}
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := GetDataWithCtxCache(ctx, "key", func() (int, error) { return -1, nil })
			if err != nil {
				t.Errorf("GetDataWithCtxCache failed: %v", err)
			}
		}()
	}
	wg.Wait()

	// 最终读取不应 panic（验证类型断言安全）
	finalV, err := GetDataWithCtxCache(ctx, "key", func() (int, error) { return -1, nil })
	if err != nil {
		t.Fatalf("final read failed: %v", err)
	}
	_ = finalV
}

// TestCtxCacheTypeAssertionSafety 缓存值类型不匹配时不应 panic
func TestCtxCacheTypeAssertionSafety(t *testing.T) {
	ctx := WithStore(context.Background())

	// 存入 string 类型
	storeFrom(ctx).Set("typed-key", "hello")

	// 以 int 类型读取（旧代码会 panic: data.(int)）
	// 修复后应返回 fn 的计算结果作为降级
	v, err := GetDataWithCtxCache(ctx, "typed-key", func() (int, error) { return 99, nil })
	if err != nil {
		t.Fatalf("类型不匹配时应降级到 fn 而不是报错: %v", err)
	}
	if v != 99 {
		t.Fatalf("expected 99, got %d", v)
	}
}

// TestCtxCacheWithoutStore 未挂载 store 时不应 panic
func TestCtxCacheWithoutStore(t *testing.T) {
	// 不调用 WithStore，直接使用 Background
	ctx := context.Background()

	v, err := GetDataWithCtxCache(ctx, "no-store-key", func() (int, error) { return 7, nil })
	if err != nil {
		t.Fatalf("no store should still work: %v", err)
	}
	if v != 7 {
		t.Fatalf("expected 7, got %d", v)
	}
}
