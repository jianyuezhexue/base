package base

import (
	"context"
	"testing"
	"time"

	"gorm.io/gorm"
)

// 编译期断言:BaseContext 必须实现 context.Context
var _ context.Context = (*BaseContext)(nil)

type testEntity struct {
	ID uint64
}

// newTestDB 构造一个最小可用的 *gorm.DB,不连接真实数据库(避免单元测试依赖 MySQL)。
// WithContext 仅操作 Statement.Context,不触发任何连接。
func newTestDB() *gorm.DB {
	return &gorm.DB{
		Config:    &gorm.Config{},
		Statement: &gorm.Statement{},
	}
}

// ---------- BaseContext 字面量构造 ----------

// 内嵌父 context 为 nil 时,Deadline/Done/Err 应安全降级,不 panic
func TestBaseContextNilEmbeddedSafe(t *testing.T) {
	bc := &BaseContext{}
	if _, ok := bc.Deadline(); ok {
		t.Fatal("内嵌 context 为 nil 时 Deadline 应返回 ok=false")
	}
	if bc.Done() != nil {
		t.Fatal("内嵌 context 为 nil 时 Done 应返回 nil")
	}
	if bc.Err() != nil {
		t.Fatal("内嵌 context 为 nil 时 Err 应返回 nil")
	}
}

// 内嵌父 context 时应继承 deadline/done/err
func TestBaseContextDeadlineFromParent(t *testing.T) {
	parent, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()

	bc := &BaseContext{Context: parent}
	if _, ok := bc.Deadline(); !ok {
		t.Fatal("未从父 context 继承 deadline")
	}
	if bc.Err() != nil {
		t.Fatalf("未继承父 context 的 Err, got=%v", bc.Err())
	}
}

// Value 应返回类型化用户信息, 其余键委托父 context
func TestBaseContextValue(t *testing.T) {
	bc := &BaseContext{CurrUserId: "u1", CurrUserName: "张三"}
	if v, ok := bc.Value(CtxKeyCurrUserId).(string); !ok || v != "u1" {
		t.Fatalf("Value(currUserId) 错误, got=%v", bc.Value(CtxKeyCurrUserId))
	}
	if v, ok := bc.Value(CtxKeyCurrUserName).(string); !ok || v != "张三" {
		t.Fatalf("Value(currUserName) 错误, got=%v", bc.Value(CtxKeyCurrUserName))
	}

	parent := context.WithValue(context.Background(), "customKey", "customVal")
	bc2 := &BaseContext{Context: parent}
	if v, ok := bc2.Value("customKey").(string); !ok || v != "customVal" {
		t.Fatalf("Value 未委托父 context, got=%v", bc2.Value("customKey"))
	}
}

// ---------- 跨实体共享存储 ----------

// storeOf 应惰性初始化并回写到 ctx, 复用同一个 *BaseContext 时共享
func TestStoreOfLazyInitAndReuse(t *testing.T) {
	bc := &BaseContext{}
	if bc.store != nil {
		t.Fatal("store 初始应为零值 nil")
	}
	s1 := storeOf(bc)
	s2 := storeOf(bc)
	if s1 == nil || s1 != s2 {
		t.Fatal("storeOf 未惰性初始化并复用同一个 store")
	}
	if bc.store != s1 {
		t.Fatal("store 未回写到 ctx")
	}
}

// 共享同一个 *BaseContext 时, 写入对彼此可见(模拟跨实体共享事务 txDb)
func TestSharedStoreVisibility(t *testing.T) {
	bc := &BaseContext{}
	storeOf(bc).Set("txDb", "tx-conn")

	v, ok := storeOf(bc).Get("txDb")
	if !ok || v != "tx-conn" {
		t.Fatalf("共享 *BaseContext 下写入不可见, got=%v ok=%v", v, ok)
	}

	// Set(nil) 应删除
	storeOf(bc).Set("txDb", nil)
	if _, ok := storeOf(bc).Get("txDb"); ok {
		t.Fatal("Set(nil) 未删除键")
	}
}

// 各自独立的 BaseContext 不应共享存储
func TestSeparateBaseContextNotShared(t *testing.T) {
	a := &BaseContext{}
	b := &BaseContext{}
	if storeOf(a) == storeOf(b) {
		t.Fatal("独立 BaseContext 却共享了存储, 与预期不符")
	}
}

// storeOf 对 nil 安全
func TestStoreOfNilSafe(t *testing.T) {
	if _, ok := storeOf(nil).Get("txDb"); ok {
		t.Fatal("nil 时应返回空临时袋")
	}
}

// ---------- 请求级缓存 ----------

// 导出缓存辅助函数应基于 *BaseContext 工作
func TestCtxCacheHelpers(t *testing.T) {
	bc := &BaseContext{}

	calls := 0
	get := func() (int, error) { calls++; return 42, nil }

	v, err := GetDataWithCtxCache(bc, "num", get)
	if err != nil || v != 42 {
		t.Fatalf("首次取值失败 v=%d err=%v", v, err)
	}
	v, _ = GetDataWithCtxCache(bc, "num", get)
	if v != 42 || calls != 1 {
		t.Fatalf("缓存未命中, calls=%d", calls)
	}

	ResetDataWithCtxCache(bc, "num", 100)
	v, _ = GetDataWithCtxCache(bc, "num", get)
	if v != 100 || calls != 1 {
		t.Fatalf("Reset 后取值错误 v=%d calls=%d", v, calls)
	}
}

// ---------- NewBaseModel ----------

// NewBaseModel 应透传 BaseContext 并正确读取用户信息
func TestNewBaseModelWithBaseContext(t *testing.T) {
	bc := &BaseContext{CurrUserId: "u1", CurrUserName: "张三"}
	var entity testEntity
	bm := NewBaseModel(bc, newTestDB(), "test_table", &entity)

	if bm.Ctx != bc {
		t.Fatal("NewBaseModel 未透传 BaseContext")
	}
	if bm.OperatorId != "u1" || bm.OperatorName != "张三" {
		t.Fatalf("OperatorId/OperatorName 错误: id=%s name=%s", bm.OperatorId, bm.OperatorName)
	}
	if bm.Db == nil {
		t.Fatal("Db 不应为 nil")
	}
	if bm.TableName != "test_table" {
		t.Fatalf("TableName 错误: %s", bm.TableName)
	}
	if bm.DefaultSearchConditon == nil {
		t.Fatal("DefaultSearchConditon 未初始化")
	}
}

// NewBaseModel 传入 nil ctx 时应降级为默认 BaseContext
func TestNewBaseModelNilCtx(t *testing.T) {
	var entity testEntity
	bm := NewBaseModel[testEntity](nil, newTestDB(), "test_table", &entity)

	if bm.Ctx == nil {
		t.Fatal("nil ctx 时应自动创建 BaseContext")
	}
	if bm.Ctx.store == nil {
		t.Fatal("nil ctx 时 store 应被惰性初始化")
	}
	if bm.OperatorId != DefaultCurrUserId || bm.OperatorName != DefaultCurrUserName {
		t.Fatalf("nil ctx 时应使用默认用户信息: id=%s name=%s", bm.OperatorId, bm.OperatorName)
	}
}

// 用户字段留空时应回填默认值到 ctx
func TestNewBaseModelEmptyUserDefaults(t *testing.T) {
	bc := &BaseContext{}
	var entity testEntity
	bm := NewBaseModel(bc, newTestDB(), "test_table", &entity)

	if bm.OperatorId != DefaultCurrUserId || bm.OperatorName != DefaultCurrUserName {
		t.Fatalf("空用户字段未回填默认值: id=%s name=%s", bm.OperatorId, bm.OperatorName)
	}
	if bc.CurrUserId != DefaultCurrUserId || bc.CurrUserName != DefaultCurrUserName {
		t.Fatalf("默认值未回写到 ctx 字段: id=%s name=%s", bc.CurrUserId, bc.CurrUserName)
	}
}

// NewBaseModel 传入 nil entity 应 panic
func TestNewBaseModelNilEntityPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("nil entity 应 panic")
		}
	}()
	bc := &BaseContext{}
	NewBaseModel[testEntity](bc, newTestDB(), "test_table", nil)
}
