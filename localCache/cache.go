package localCache

import (
	"sync"
	"sync/atomic"
	"time"
)

// 定义缓存项结构
type item struct {
	value  any         // 存储的值
	expiry time.Time   // 过期时间
	timer  *time.Timer // 定时器（用于自动删除）
	gen    uint64      // 代数计数器：Set 时递增，timer 回调中比对以防止误删新值
}

// 缓存对象结构
type Cache struct {
	mu   sync.RWMutex     // 读写锁
	data map[string]*item // 数据存储
}

var (
	instance *Cache    // 单例实例
	once     sync.Once // 单例控制
)

// 全局自增 ID，为每个缓存项分配唯一代数。
var globalGen uint64

// 获取缓存实例（单例模式）
func NewCache() *Cache {
	once.Do(func() {
		instance = &Cache{
			data: make(map[string]*item),
		}
	})
	return instance
}

// Set 设置缓存（永不过期时expiration传0）
func (c *Cache) Set(key string, value any, expiration time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// 如果已存在则停止原有定时器
	if existing, found := c.data[key]; found && existing.timer != nil {
		existing.timer.Stop()
	}

	// 创建新缓存项，分配唯一代数
	gen := atomic.AddUint64(&globalGen, 1)
	newItem := &item{
		value:  value,
		expiry: time.Now().Add(expiration),
		gen:    gen,
	}

	// 设置自动删除定时器
	// 通过 gen 代数比对防止 timer 误删后续 Set 写入的新值：
	// 若 timer 触发时 data[key] 的代数与创建时的代数不一致，说明已被覆盖，跳过删除。
	if expiration > 0 {
		captureGen := gen
		newItem.timer = time.AfterFunc(expiration, func() {
			c.mu.Lock()
			if cur, ok := c.data[key]; ok && cur.gen == captureGen {
				delete(c.data, key)
			}
			c.mu.Unlock()
		})
	}

	c.data[key] = newItem
}

// Get 获取缓存值
func (c *Cache) Get(key string) (any, bool) {
	c.mu.RLock()
	item, found := c.data[key]
	c.mu.RUnlock()

	if !found {
		return nil, false
	}

	// 检查是否过期
	if item.expiry.IsZero() || time.Now().Before(item.expiry) {
		return item.value, true
	}

	// 已过期则删除
	c.Delete(key)
	return nil, false
}

// Delete 删除缓存项
func (c *Cache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if item, found := c.data[key]; found {
		// 停止定时器（如果存在）
		if item.timer != nil {
			item.timer.Stop()
		}
		delete(c.data, key)
	}
}
