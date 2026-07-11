package base

import (
	"context"
	"testing"
)

// WithStore 应当幂等: 重复挂载返回同一个存储袋
func TestWithStoreIdempotent(t *testing.T) {
	ctx := WithStore(context.Background())
	s1 := storeFrom(ctx)

	ctx2 := WithStore(ctx) // 再次挂载
	s2 := storeFrom(ctx2)

	if s1 != s2 {
		t.Fatalf("WithStore 非幂等: 第二次挂载产生了新的存储袋")
	}
}

// nil ctx 不应 panic, 且能正常读写
func TestWithStoreNilCtx(t *testing.T) {
	var nilCtx context.Context // 故意为 nil, 验证降级逻辑
	ctx := WithStore(nilCtx)
	storeFrom(ctx).Set("k", "v")
	if v, ok := storeFrom(ctx).Get("k"); !ok || v != "v" {
		t.Fatalf("nil ctx 挂载后读写失败, got=%v ok=%v", v, ok)
	}
}

// 未挂载存储袋时 storeFrom 返回临时袋, 读不到值但不 panic
func TestStoreFromWithoutStore(t *testing.T) {
	if _, ok := storeFrom(context.Background()).Get("txDb"); ok {
		t.Fatalf("未挂载存储袋却读到了值")
	}
}

// 核心场景: 共享同一个挂载后的 ctx, 写入对彼此可见(模拟跨实体共享事务 txDb)
func TestSharedStoreVisibility(t *testing.T) {
	ctx := WithStore(context.Background())

	// 实体A 视角
	storeFrom(ctx).Set("txDb", "tx-conn")
	// 实体B 视角(拿到的是同一个 ctx)
	v, ok := storeFrom(ctx).Get("txDb")
	if !ok || v != "tx-conn" {
		t.Fatalf("共享 ctx 下写入不可见, got=%v ok=%v", v, ok)
	}

	// Set(nil) 应删除, 模拟事务回收
	storeFrom(ctx).Set("txDb", nil)
	if _, ok := storeFrom(ctx).Get("txDb"); ok {
		t.Fatalf("Set(nil) 未删除键")
	}
}

// 反例场景: 各自独立派生 ctx 时存储袋不共享(说明必须在入口处统一 WithStore)
func TestSeparateCtxNotShared(t *testing.T) {
	base := context.Background()
	ctxA := WithStore(base)
	ctxB := WithStore(base) // 从原始 ctx 各自派生

	if storeFrom(ctxA) == storeFrom(ctxB) {
		t.Fatalf("从同一原始 ctx 独立派生却共享了存储袋, 与预期不符")
	}
}

// 导出的缓存辅助函数应基于存储袋工作
func TestCtxCacheHelpers(t *testing.T) {
	ctx := WithStore(context.Background())

	calls := 0
	get := func() (int, error) { calls++; return 42, nil }

	v, err := GetDataWithCtxCache(ctx, "num", get)
	if err != nil || v != 42 {
		t.Fatalf("首次取值失败 v=%d err=%v", v, err)
	}
	// 第二次应命中缓存, 不再调用 fn
	v, _ = GetDataWithCtxCache(ctx, "num", get)
	if v != 42 || calls != 1 {
		t.Fatalf("缓存未命中, calls=%d", calls)
	}

	// Reset 覆盖
	ResetDataWithCtxCache(ctx, "num", 100)
	v, _ = GetDataWithCtxCache(ctx, "num", get)
	if v != 100 || calls != 1 {
		t.Fatalf("Reset 后取值错误 v=%d calls=%d", v, calls)
	}
}

// ctxString 缺失/空值时应回退默认值
func TestCtxStringDefaults(t *testing.T) {
	if got := ctxString(context.Background(), CtxKeyCurrUserId, DefaultCurrUserId); got != DefaultCurrUserId {
		t.Fatalf("缺失时未回退默认值, got=%s", got)
	}
	ctx := context.WithValue(context.Background(), CtxKeyCurrUserId, "u1")
	if got := ctxString(ctx, CtxKeyCurrUserId, DefaultCurrUserId); got != "u1" {
		t.Fatalf("存在时未取到实际值, got=%s", got)
	}
	var nilCtx context.Context // 故意为 nil, 验证降级逻辑
	if got := ctxString(nilCtx, CtxKeyCurrUserId, DefaultCurrUserId); got != DefaultCurrUserId {
		t.Fatalf("nil ctx 未回退默认值, got=%s", got)
	}
}
