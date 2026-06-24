# 操作日志系统技术方案

## 1. 设计目标

### 1.1 核心理念

**零配置启动，开箱即用**

- 业务开发只需传入 `logDb`（日志数据库连接），nil 则不启用日志
- 底层自动检测并创建日志表
- 所有高级配置都有合理默认值
- 保留 Option 模式支持可选配置

---

## 2. 快速开始

### 2.1 最简使用（推荐）

```go
package main

import (
    "github.com/gin-gonic/gin"
    "github.com/jianyuezhexue/base"
    "github.com/jianyuezhexue/base/log"
    "gorm.io/gorm"
)

func main() {
    // 1. 初始化业务数据库
    db := initDB()

    // 2. 初始化日志数据库（可以是同一个数据库，也可以是独立的日志库）
    logDb := initLogDB() // 传入 nil 则不启用日志功能

    // 3. 创建 Gin 引擎，一行代码启用日志
    r := gin.New()
    r.Use(log.Middleware(logDb)) // 仅此一行！

    // 4. 业务路由
    setupRoutes(r, db)

    r.Run(":8080")
}
```

**就这么简单！** 底层会自动：
- 检测并创建日志表
- 获取/生成 TraceId（优先从 Header 读取 `X-Trace-Id` 或 `X-Request-Id`，没有则自动生成）
- 记录 API 请求日志
- 记录数据变更日志（通过 GORM 回调）
- 处理事务中的日志

---

## 3. 配置选项

### 3.1 可选配置（使用 Option 模式）

```go
// 使用可选配置
r.Use(log.Middleware(logDb,
    log.WithApiLog(true),           // 开启API日志（默认true）
    log.WithDataLog(true),          // 开启数据变更日志（默认true）
    log.WithAsyncWrite(true),       // 异步写入（默认true）
    log.WithBufferSize(1000),       // 异步缓冲区大小（默认1000）
    log.WithSensitiveFields([]log.SensitiveField{
        {Table: "users", Fields: []string{"password"}, MaskType: "hidden"},
        {Table: "users", Fields: []string{"phone"}, MaskType: "partial"},
    }),
))
```

### 3.2 配置项说明

```go
// Option 配置函数类型
type Option func(*Config)

// WithApiLog 是否记录API日志
func WithApiLog(enabled bool) Option

// WithDataLog 是否记录数据变更日志
func WithDataLog(enabled bool) Option

// WithSqlLog 是否记录SQL执行日志
func WithSqlLog(enabled bool) Option

// WithAsyncWrite 是否异步写入
func WithAsyncWrite(enabled bool) Option

// WithBufferSize 异步缓冲区大小
func WithBufferSize(size int) Option

// WithBatchSize 批量写入数量
func WithBatchSize(size int) Option

// WithFlushInterval 刷新间隔（秒）
func WithFlushInterval(seconds int) Option

// WithSensitiveFields 敏感字段脱敏配置
func WithSensitiveFields(fields []SensitiveField) Option

// WithTableName 自定义日志表名（默认 operation_logs）
func WithTableName(name string) Option

// WithRetainDays 日志保留天数（默认15天，0表示永久保留）
func WithRetainDays(days int) Option
```

---

## 4. 架构设计

### 4.1 核心组件

```
┌─────────────────────────────────────────────────────────────┐
│                    log.Middleware(logDb)                    │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────────────┐  │
│  │  TraceId    │  │  API日志    │  │   GORM 回调注册      │  │
│  │  获取/生成   │  │  记录拦截   │  │  (自动数据变更日志)   │  │
│  └─────────────┘  └─────────────┘  └─────────────────────┘  │
│                         │                                   │
│                         ▼                                   │
│  ┌─────────────────────────────────────────────────────┐   │
│  │                    LogService                        │   │
│  │  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐  │   │
│  │  │ 表自动创建   │  │ 异步写入队列 │  │ 敏感字段脱敏 │  │   │
│  │  └─────────────┘  └─────────────┘  └─────────────┘  │   │
│  │  ┌─────────────────────────────────────────────────┐│   │
│  │  │ 定时清理任务（每天凌晨2点，清理过期日志）        ││   │
│  │  └─────────────────────────────────────────────────┘│   │
│  └─────────────────────────────────────────────────────┘   │
│                         │                                   │
│                         ▼                                   │
│  ┌─────────────────────────────────────────────────────┐   │
│  │                    logDb (GORM)                      │   │
│  │              operation_logs 表                       │   │
│  └─────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────┘
```

### 4.2 工作流程

```
HTTP 请求
    │
    ▼
┌─────────────────┐
│ TraceId 获取    │ ← 优先从 Header 读取，没有则生成
│ X-Trace-Id     │
│ X-Request-Id   │
└─────────────────┘
    │
    ▼
┌─────────────────┐
│ 业务处理        │ ← GORM 回调自动记录数据变更
└─────────────────┘
    │
    ▼
┌─────────────────┐
│ API 日志记录    │ ← 记录请求/响应/耗时
└─────────────────┘
    │
    ▼
┌─────────────────┐
│ 异步写入队列    │ ← 批量写入，提升性能
└─────────────────┘
    │
    ▼
┌─────────────────┐
│  日志表         │
└─────────────────┘
```

---

## 5. 日志表结构

### 5.1 统一日志表（简化版）

只用一张表，结构简化但足够使用：

```sql
CREATE TABLE `operation_logs` (
    `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',

    -- 链路追踪
    `trace_id` VARCHAR(64) NOT NULL COMMENT '链路追踪ID',

    -- 日志类型
    `log_type` VARCHAR(32) NOT NULL COMMENT '日志类型：API/DATA/SQL/STATE/CUSTOM/ACTION',
    `log_type_name` VARCHAR(64) DEFAULT NULL COMMENT '日志类型名称',

    -- 关联关系（支持嵌套日志）
    `parent_log_id` BIGINT UNSIGNED DEFAULT 0 COMMENT '父日志ID，0表示主日志',
    `relation_type` VARCHAR(32) DEFAULT NULL COMMENT '关联类型：main(主表)/detail(明细)/relation(关联)',

    -- 操作对象
    `table_name` VARCHAR(128) DEFAULT NULL COMMENT '操作的表名',
    `record_id` BIGINT UNSIGNED DEFAULT NULL COMMENT '记录ID',
    `business_code` VARCHAR(128) DEFAULT NULL COMMENT '业务编码',

    -- 前端操作日志专用字段
    `page` VARCHAR(256) DEFAULT NULL COMMENT '页面路径/名称（前端操作日志）',
    `button` VARCHAR(128) DEFAULT NULL COMMENT '按钮名称（前端操作日志）',

    -- 变更数据
    `old_value` JSON DEFAULT NULL COMMENT '旧值',
    `new_value` JSON DEFAULT NULL COMMENT '新值',
    `changed_fields` JSON DEFAULT NULL COMMENT '变更字段',

    -- API 日志专用字段
    `method` VARCHAR(16) DEFAULT NULL COMMENT 'HTTP方法',
    `path` VARCHAR(512) DEFAULT NULL COMMENT '请求路径',
    `status_code` INT DEFAULT NULL COMMENT 'HTTP状态码',
    `duration` BIGINT DEFAULT NULL COMMENT '耗时(毫秒)',
    `request_body` JSON DEFAULT NULL COMMENT '请求体',
    `response_body` JSON DEFAULT NULL COMMENT '响应体',
    `error_message` TEXT DEFAULT NULL COMMENT '错误信息',

    -- 操作信息
    `operator_id` VARCHAR(64) DEFAULT NULL COMMENT '操作人ID',
    `operator_name` VARCHAR(128) DEFAULT NULL COMMENT '操作人名称',
    `client_ip` VARCHAR(64) DEFAULT NULL COMMENT '客户端IP',

    -- 扩展
    `extra` JSON DEFAULT NULL COMMENT '扩展信息',
    `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) COMMENT '创建时间',

    PRIMARY KEY (`id`),
    INDEX `idx_trace_id` (`trace_id`),
    INDEX `idx_parent_log_id` (`parent_log_id`),
    INDEX `idx_table_record` (`table_name`, `record_id`),
    INDEX `idx_business_code` (`business_code`),
    INDEX `idx_created_at` (`created_at`),
    INDEX `idx_log_type` (`log_type`),
    INDEX `idx_page_button` (`page`, `button`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='操作日志表';
```

---

## 6. 实现代码

### 6.1 核心文件结构

```
log/
├── README.md           # 文档
├── config.go           # 配置定义
├── log.go              # 核心服务
├── middleware.go       # Gin 中间件
├── model.go            # 日志模型
├── sensitive.go        # 敏感字段处理
├── storage.go          # 存储层
└── table.sql           # 建表SQL
```

### 6.2 config.go

```go
package log

// Config 日志配置（扁平化，所有字段都有默认值）
type Config struct {
    // 基础配置
    LogDb       *gorm.DB // 日志数据库，nil 则不启用
    TableName   string   // 日志表名，默认 "operation_logs"

    // 功能开关（默认全部开启）
    ApiLogEnabled  bool // API 日志开关
    DataLogEnabled bool // 数据变更日志开关
    SqlLogEnabled  bool // SQL 日志开关

    // 异步配置
    AsyncEnabled    bool // 异步写入开关
    BufferSize      int  // 缓冲区大小，默认 1000
    BatchSize       int  // 批量写入数量，默认 100
    FlushInterval   int  // 刷新间隔（秒），默认 1

    // 日志清理
    RetainDays int // 日志保留天数，默认15天，0表示永久保留

    // 敏感字段
    SensitiveFields []SensitiveField
}

// SensitiveField 敏感字段配置
type SensitiveField struct {
    Table    string   // 表名
    Fields   []string // 字段列表
    MaskType string   // 脱敏类型：hidden（完全隐藏）、partial（部分隐藏）
}

// 默认配置
var defaultConfig = Config{
    TableName:       "operation_logs",
    ApiLogEnabled:   true,
    DataLogEnabled:  true,
    SqlLogEnabled:   false, // SQL日志量大，默认关闭
    AsyncEnabled:    true,
    BufferSize:      1000,
    BatchSize:       100,
    FlushInterval:   1,
    RetainDays:      15,    // 默认保留15天
    SensitiveFields: []SensitiveField{},
}

// Option 配置函数
type Option func(*Config)

// WithApiLog API日志开关
func WithApiLog(enabled bool) Option {
    return func(c *Config) {
        c.ApiLogEnabled = enabled
    }
}

// WithDataLog 数据变更日志开关
func WithDataLog(enabled bool) Option {
    return func(c *Config) {
        c.DataLogEnabled = enabled
    }
}

// WithSqlLog SQL日志开关
func WithSqlLog(enabled bool) Option {
    return func(c *Config) {
        c.SqlLogEnabled = enabled
    }
}

// WithAsyncWrite 异步写入开关
func WithAsyncWrite(enabled bool) Option {
    return func(c *Config) {
        c.AsyncEnabled = enabled
    }
}

// WithBufferSize 缓冲区大小
func WithBufferSize(size int) Option {
    return func(c *Config) {
        c.BufferSize = size
    }
}

// WithBatchSize 批量写入数量
func WithBatchSize(size int) Option {
    return func(c *Config) {
        c.BatchSize = size
    }
}

// WithFlushInterval 刷新间隔
func WithFlushInterval(seconds int) Option {
    return func(c *Config) {
        c.FlushInterval = seconds
    }
}

// WithSensitiveFields 敏感字段配置
func WithSensitiveFields(fields []SensitiveField) Option {
    return func(c *Config) {
        c.SensitiveFields = fields
    }
}

// WithTableName 自定义表名
func WithTableName(name string) Option {
    return func(c *Config) {
        c.TableName = name
    }
}

// WithRetainDays 日志保留天数
func WithRetainDays(days int) Option {
    return func(c *Config) {
        c.RetainDays = days
    }
}
```

### 6.3 model.go

```go
package log

import (
    "time"
    "gorm.io/gorm"
)

// OperationLog 操作日志模型
type OperationLog struct {
    Id             uint64          `gorm:"primarykey"`
    TraceId        string          `gorm:"column:trace_id;type:varchar(64);not null;index:idx_trace_id"`
    LogType        string          `gorm:"column:log_type;type:varchar(32);not null;index:idx_log_type"`
    LogTypeName    string          `gorm:"column:log_type_name;type:varchar(64)"`

    // 关联关系（支持嵌套日志）
    ParentLogId    uint64          `gorm:"column:parent_log_id;index:idx_parent_log_id"` // 父日志ID，0表示主日志
    RelationType   string          `gorm:"column:relation_type;type:varchar(32)"`        // 关联类型：main/detail/relation

    // 操作对象
    TableName      string          `gorm:"column:table_name;type:varchar(128);index:idx_table_record"`
    RecordId       uint64          `gorm:"column:record_id;index:idx_table_record"`
    BusinessCode   string          `gorm:"column:business_code;type:varchar(128);index:idx_business_code"`

    // 前端操作日志专用
    Page           string          `gorm:"column:page;type:varchar(256);index:idx_page_button"`  // 页面路径/名称
    Button         string          `gorm:"column:button;type:varchar(128);index:idx_page_button"` // 按钮名称

    // 变更数据
    OldValue       any             `gorm:"column:old_value;type:json"`
    NewValue       any             `gorm:"column:new_value;type:json"`
    ChangedFields  any             `gorm:"column:changed_fields;type:json"`

    // API 日志专用
    Method         string          `gorm:"column:method;type:varchar(16)"`
    Path           string          `gorm:"column:path;type:varchar(512)"`
    StatusCode     int             `gorm:"column:status_code"`
    Duration       int64           `gorm:"column:duration"`
    RequestBody    any             `gorm:"column:request_body;type:json"`
    ResponseBody   any             `gorm:"column:response_body;type:json"`
    ErrorMessage   string          `gorm:"column:error_message;type:text"`

    // 操作信息
    OperatorId     string          `gorm:"column:operator_id;type:varchar(64);index:idx_operator_id"`
    OperatorName   string          `gorm:"column:operator_name;type:varchar(128)"`
    ClientIp       string          `gorm:"column:client_ip;type:varchar(64)"`
    Extra          any             `gorm:"column:extra;type:json"`
    CreatedAt      time.Time       `gorm:"column:created_at;index:idx_created_at"`

    // 查询时填充（非数据库字段）
    Children       []*OperationLog `gorm:"-" json:"children,omitempty"` // 子日志列表
}

// TableName 表名
func (OperationLog) TableName() string {
    return "operation_logs"
}

// 日志类型常量
const (
    LogTypeAPI     = "API"     // 接口请求日志
    LogTypeDATA    = "DATA"    // 数据变更日志（Create/Update/Delete）
    LogTypeSQL     = "SQL"     // SQL执行日志
    LogTypeSTATE   = "STATE"   // 状态机事件日志
    LogTypeCUSTOM  = "CUSTOM"  // 自定义业务日志
    LogTypeACTION  = "ACTION"  // 前端操作日志（页面+按钮）
)

// 日志类型说明
// +----------+------------------+----------------------------------------+
// | 类型编码  | 类型名称          | 触发场景                               |
// +----------+------------------+----------------------------------------+
// | API      | 接口请求日志      | HTTP请求自动记录                       |
// | DATA     | 数据变更日志      | Create/Update/Delete 操作自动记录      |
// | SQL      | SQL执行日志       | SQL语句执行记录（默认关闭）            |
// | STATE    | 状态机事件日志    | EventExecution 状态流转自动记录        |
// | CUSTOM   | 自定义业务日志    | 业务代码调用 RecordCustom 手动记录     |
// | ACTION   | 前端操作日志      | 前端页面按钮点击，记录页面+按钮信息    |
// +----------+------------------+----------------------------------------+

// 关联类型常量
const (
    RelationTypeMain     = "main"     // 主表日志
    RelationTypeDetail   = "detail"   // 明细表日志
    RelationTypeRelation = "relation" // 关联表日志
)
```

### 6.4 log.go（核心服务）

```go
package log

import (
    "context"
    "encoding/json"
    "fmt"
    "reflect"
    "sync"
    "time"

    "github.com/gin-gonic/gin"
    "gorm.io/gorm"
)

// LogService 日志服务
type LogService struct {
    config  Config
    db      *gorm.DB
    buffer  chan *OperationLog
    stop    chan struct{}
    masker  *SensitiveMasker
    initOnce sync.Once
}

// 全局日志服务实例
var globalService *LogService

// New 创建日志服务
func New(logDb *gorm.DB, opts ...Option) *LogService {
    // 如果 logDb 为 nil，返回空服务
    if logDb == nil {
        return nil
    }

    // 应用默认配置
    config := defaultConfig
    config.LogDb = logDb

    // 应用可选配置
    for _, opt := range opts {
        opt(&config)
    }

    // 创建服务
    service := &LogService{
        config: config,
        db:     logDb,
        buffer: make(chan *OperationLog, config.BufferSize),
        stop:   make(chan struct{}),
        masker: NewSensitiveMasker(config.SensitiveFields),
    }

    // 自动创建表
    service.initTable()

    // 启动异步写入
    if config.AsyncEnabled {
        go service.runAsyncWriter()
    }

    // 启动定时清理任务（保留天数 > 0 时生效）
    if config.RetainDays > 0 {
        go service.runCleanupScheduler()
    }

    // 设置全局实例
    globalService = service

    return service
}

// initTable 自动创建日志表
func (s *LogService) initTable() {
    s.initOnce.Do(func() {
        // 检查表是否存在
        if s.db.Migrator().HasTable(s.config.TableName) {
            return
        }

        // 创建表
        err := s.db.Table(s.config.TableName).AutoMigrate(&OperationLog{})
        if err != nil {
            // 创建失败，打印警告但不中断
            fmt.Printf("[log] 自动创建日志表失败: %v\n", err)
        }
    })
}

// Record 记录日志（核心方法）
func (s *LogService) Record(log *OperationLog) error {
    if s == nil {
        return nil // 服务未启用，直接返回
    }

    // 敏感字段脱敏
    s.masker.Mask(log)

    // 异步写入
    if s.config.AsyncEnabled {
        select {
        case s.buffer <- log:
        default:
            // 缓冲区满，丢弃日志（生产环境可考虑降级为同步）
            fmt.Printf("[log] 日志缓冲区已满，丢弃日志: %s\n", log.TraceId)
        }
        return nil
    }

    // 同步写入
    return s.db.Table(s.config.TableName).Create(log).Error
}

// RecordAPI 记录API日志
func (s *LogService) RecordAPI(ctx *gin.Context, method, path string,
    statusCode int, duration time.Duration, reqBody, respBody any, errMsg string) error {

    if s == nil || !s.config.ApiLogEnabled {
        return nil
    }

    traceId, _ := ctx.Get("traceId")
    userId, _ := ctx.Get("currUserId")
    userName, _ := ctx.Get("currUserName")

    log := &OperationLog{
        TraceId:      fmt.Sprintf("%v", traceId),
        LogType:      LogTypeAPI,
        LogTypeName:  "接口请求",
        Method:       method,
        Path:         path,
        StatusCode:   statusCode,
        Duration:     duration.Milliseconds(),
        RequestBody:  reqBody,
        ResponseBody: respBody,
        ErrorMessage: errMsg,
        OperatorId:   fmt.Sprintf("%v", userId),
        OperatorName: fmt.Sprintf("%v", userName),
        ClientIp:     ctx.ClientIP(),
        CreatedAt:    time.Now(),
    }

    return s.Record(log)
}

// RecordData 记录数据变更日志
func (s *LogService) RecordData(ctx context.Context, tableName string, recordId uint64,
    businessCode, operatorType, operatorTypeName string, oldValue, newValue any) error {

    if s == nil || !s.config.DataLogEnabled {
        return nil
    }

    traceId, _ := ctx.Value("traceId").(string)
    userId, _ := ctx.Value("currUserId").(string)
    userName, _ := ctx.Value("currUserName").(string)

    // 计算变更字段
    changedFields := s.computeChangedFields(oldValue, newValue)

    log := &OperationLog{
        TraceId:        traceId,
        LogType:        LogTypeDATA,
        LogTypeName:    operatorTypeName,
        TableName:      tableName,
        RecordId:       recordId,
        BusinessCode:   businessCode,
        OldValue:       oldValue,
        NewValue:       newValue,
        ChangedFields:  changedFields,
        OperatorId:     userId,
        OperatorName:   userName,
        CreatedAt:      time.Now(),
    }

    return s.Record(log)
}

// computeChangedFields 计算变更字段
func (s *LogService) computeChangedFields(oldValue, newValue any) []string {
    if oldValue == nil || newValue == nil {
        return nil
    }

    oldMap := s.toMap(oldValue)
    newMap := s.toMap(newValue)
    if oldMap == nil || newMap == nil {
        return nil
    }

    var changed []string
    for key := range newMap {
        if !reflect.DeepEqual(oldMap[key], newMap[key]) {
            changed = append(changed, key)
        }
    }
    return changed
}

// toMap 转换为map
func (s *LogService) toMap(v any) map[string]any {
    if v == nil {
        return nil
    }

    data, err := json.Marshal(v)
    if err != nil {
        return nil
    }

    var m map[string]any
    if err := json.Unmarshal(data, &m); err != nil {
        return nil
    }
    return m
}

// runAsyncWriter 异步写入协程
func (s *LogService) runAsyncWriter() {
    ticker := time.NewTicker(time.Duration(s.config.FlushInterval) * time.Second)
    defer ticker.Stop()

    var batch []*OperationLog

    for {
        select {
        case log := <-s.buffer:
            batch = append(batch, log)
            if len(batch) >= s.config.BatchSize {
                s.flush(batch)
                batch = nil
            }
        case <-ticker.C:
            if len(batch) > 0 {
                s.flush(batch)
                batch = nil
            }
        case <-s.stop:
            if len(batch) > 0 {
                s.flush(batch)
            }
            return
        }
    }
}

// flush 批量写入
func (s *LogService) flush(batch []*OperationLog) {
    if len(batch) == 0 {
        return
    }
    s.db.Table(s.config.TableName).CreateInBatches(batch, len(batch))
}

// Stop 停止服务
func (s *LogService) Stop() {
    if s != nil && s.stop != nil {
        close(s.stop)
    }
}

// runCleanupScheduler 定时清理任务调度器
// 每天凌晨2点执行日志清理
func (s *LogService) runCleanupScheduler() {
    for {
        // 计算到下一个凌晨2点的时间
        now := time.Now()
        next := time.Date(now.Year(), now.Month(), now.Day()+1, 2, 0, 0, 0, now.Location())
        duration := next.Sub(now)

        select {
        case <-time.After(duration):
            // 执行清理
            s.cleanupLogs()
        case <-s.stop:
            return
        }
    }
}

// cleanupLogs 清理过期日志
func (s *LogService) cleanupLogs() {
    if s == nil || s.config.RetainDays <= 0 {
        return
    }

    // 计算过期时间点
    expireTime := time.Now().AddDate(0, 0, -s.config.RetainDays)

    // 删除过期日志
    result := s.db.Table(s.config.TableName).
        Where("created_at < ?", expireTime).
        Delete(nil)

    if result.Error != nil {
        fmt.Printf("[log] 清理过期日志失败: %v\n", result.Error)
        return
    }

    if result.RowsAffected > 0 {
        fmt.Printf("[log] 清理了 %d 条过期日志（保留%d天）\n", result.RowsAffected, s.config.RetainDays)
    }
}

// GetService 获取全局服务实例
func GetService() *LogService {
    return globalService
}
```

### 6.5 middleware.go

```go
package log

import (
    "bytes"
    "encoding/json"
    "io"
    "time"

    "github.com/gin-gonic/gin"
    "gorm.io/gorm"
)

// Middleware 一行代码启用日志中间件
// logDb: 日志数据库连接，nil 则不启用日志功能
// opts: 可选配置项
func Middleware(logDb *gorm.DB, opts ...Option) gin.HandlerFunc {
    // 创建日志服务
    service := New(logDb, opts...)

    // 如果服务为nil（logDb为nil），返回空中间件
    if service == nil {
        return func(ctx *gin.Context) {
            ctx.Next()
        }
    }

    return func(ctx *gin.Context) {
        // 1. 获取 TraceId（优先从 Header 读取，支持前端/上游服务传入）
        traceId := ctx.GetHeader("X-Trace-Id")
        if traceId == "" {
            traceId = ctx.GetHeader("X-Request-Id") // 兼容常见的 Request-Id 头
        }
        if traceId == "" {
            traceId = GenerateTraceId() // 没有则主动生成
        }
        ctx.Set("traceId", traceId)

        // 2. 注入日志服务到上下文
        ctx.Set("logService", service)

        // 3. 记录请求开始时间
        startTime := time.Now()

        // 4. 读取请求体（用于日志记录）
        var reqBody any
        if ctx.Request.Body != nil {
            bodyBytes, _ := io.ReadAll(ctx.Request.Body)
            ctx.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
            if len(bodyBytes) > 0 {
                var m map[string]any
                if err := json.Unmarshal(bodyBytes, &m); err == nil {
                    reqBody = m
                }
            }
        }

        // 5. 包装响应写入器
        writer := &responseWriter{
            ResponseWriter: ctx.Writer,
            body:          &bytes.Buffer{},
        }
        ctx.Writer = writer

        // 6. 执行请求
        ctx.Next()

        // 7. 记录 API 日志
        if service.config.ApiLogEnabled {
            duration := time.Since(startTime)

            var respBody any
            if len(writer.body.Bytes()) > 0 {
                var m map[string]any
                if err := json.Unmarshal(writer.body.Bytes(), &m); err == nil {
                    respBody = m
                }
            }

            var errMsg string
            if len(ctx.Errors) > 0 {
                errMsg = ctx.Errors.String()
            }

            service.RecordAPI(ctx, ctx.Request.Method, ctx.Request.URL.Path,
                ctx.Writer.Status(), duration, reqBody, respBody, errMsg)
        }
    }
}

// responseWriter 响应写入器包装
type responseWriter struct {
    gin.ResponseWriter
    body *bytes.Buffer
}

func (w *responseWriter) Write(data []byte) (int, error) {
    w.body.Write(data)
    return w.ResponseWriter.Write(data)
}

// GenerateTraceId 生成追踪ID
func GenerateTraceId() string {
    return time.Now().Format("20060102150405") + randomString(8)
}

func randomString(n int) string {
    const letters = "abcdefghijklmnopqrstuvwxyz0123456789"
    b := make([]byte, n)
    for i := range b {
        b[i] = letters[time.Now().Nanosecond()%len(letters)]
    }
    return string(b)
}
```

### 6.6 sensitive.go

```go
package log

import (
    "encoding/json"
    "reflect"
    "strings"
)

// SensitiveMasker 敏感字段脱敏器
type SensitiveMasker struct {
    fields map[string]map[string]string // table -> field -> maskType
}

// NewSensitiveMasker 创建脱敏器
func NewSensitiveMasker(configs []SensitiveField) *SensitiveMasker {
    m := &SensitiveMasker{
        fields: make(map[string]map[string]string),
    }
    for _, c := range configs {
        if m.fields[c.Table] == nil {
            m.fields[c.Table] = make(map[string]string)
        }
        for _, f := range c.Fields {
            m.fields[c.Table][f] = c.MaskType
        }
    }
    return m
}

// Mask 脱敏处理
func (m *SensitiveMasker) Mask(log *OperationLog) {
    if m == nil || len(m.fields) == 0 {
        return
    }

    // 脱敏请求体
    if log.RequestBody != nil {
        log.RequestBody = m.maskMap(log.RequestBody)
    }

    // 脱敏响应体
    if log.ResponseBody != nil {
        log.ResponseBody = m.maskMap(log.ResponseBody)
    }

    // 脱敏旧值
    if log.OldValue != nil {
        log.OldValue = m.maskValue(log.TableName, log.OldValue)
    }

    // 脱敏新值
    if log.NewValue != nil {
        log.NewValue = m.maskValue(log.TableName, log.NewValue)
    }
}

// maskMap 脱敏map
func (m *SensitiveMasker) maskMap(v any) any {
    data, err := json.Marshal(v)
    if err != nil {
        return v
    }

    var result map[string]any
    if err := json.Unmarshal(data, &result); err != nil {
        return v
    }

    m.maskMapFields(result)
    return result
}

// maskMapFields 脱敏map字段
func (m *SensitiveMasker) maskMapFields(data map[string]any) {
    for key, value := range data {
        if nested, ok := value.(map[string]any); ok {
            m.maskMapFields(nested)
            continue
        }

        if str, ok := value.(string); ok {
            data[key] = m.maskField("", key, str)
        }
    }
}

// maskValue 脱敏值
func (m *SensitiveMasker) maskValue(table string, v any) any {
    data, err := json.Marshal(v)
    if err != nil {
        return v
    }

    var result map[string]any
    if err := json.Unmarshal(data, &result); err != nil {
        return v
    }

    tableFields := m.fields[table]
    allFields := m.fields["*"] // 通配符表

    for key, value := range result {
        if str, ok := value.(string); ok {
            maskType := ""
            if tableFields != nil {
                maskType = tableFields[key]
            }
            if maskType == "" && allFields != nil {
                maskType = allFields[key]
            }
            if maskType != "" {
                result[key] = m.applyMask(maskType, str)
            }
        }
    }

    return result
}

// maskField 脱敏字段
func (m *SensitiveMasker) maskField(table, field, value string) string {
    maskType := ""
    if m.fields[table] != nil {
        maskType = m.fields[table][field]
    }
    if maskType == "" && m.fields["*"] != nil {
        maskType = m.fields["*"][field]
    }
    if maskType == "" {
        return value
    }
    return m.applyMask(maskType, value)
}

// applyMask 应用脱敏
func (m *SensitiveMasker) applyMask(maskType, value string) string {
    switch maskType {
    case "hidden":
        return "***"
    case "partial":
        if len(value) <= 4 {
            return "****"
        }
        return value[:2] + "****" + value[len(value)-2:]
    case "phone":
        if len(value) != 11 {
            return value[:3] + "****" + value[len(value)-2:]
        }
        return value[:3] + "****" + value[len(value)-4:]
    case "idcard":
        if len(value) != 18 {
            return value[:4] + "****" + value[len(value)-2:]
        }
        return value[:6] + "********" + value[len(value)-4:]
    default:
        return "***"
    }
}
```

### 6.7 storage.go

```go
package log

import (
    "context"
    "time"

    "github.com/gin-gonic/gin"
    "gorm.io/gorm"
)

// QueryByTraceId 按链路ID查询日志
func (s *LogService) QueryByTraceId(ctx context.Context, traceId string) ([]*OperationLog, error) {
    if s == nil {
        return nil, nil
    }

    var logs []*OperationLog
    err := s.db.Table(s.config.TableName).
        Where("trace_id = ?", traceId).
        Order("id asc").
        Find(&logs).Error
    return logs, err
}

// QueryByRecord 按业务记录查询日志
func (s *LogService) QueryByRecord(ctx context.Context, tableName string, recordId uint64, page, pageSize int) ([]*OperationLog, int64, error) {
    if s == nil {
        return nil, 0, nil
    }

    var total int64
    s.db.Table(s.config.TableName).
        Where("table_name = ? AND record_id = ?", tableName, recordId).
        Count(&total)

    var logs []*OperationLog
    offset := (page - 1) * pageSize
    err := s.db.Table(s.config.TableName).
        Where("table_name = ? AND record_id = ?", tableName, recordId).
        Order("id desc").
        Offset(offset).Limit(pageSize).
        Find(&logs).Error

    return logs, total, err
}

// QueryByBusinessCode 按业务编码查询日志
func (s *LogService) QueryByBusinessCode(ctx context.Context, tableName, businessCode string, page, pageSize int) ([]*OperationLog, int64, error) {
    if s == nil {
        return nil, 0, nil
    }

    var total int64
    s.db.Table(s.config.TableName).
        Where("table_name = ? AND business_code = ?", tableName, businessCode).
        Count(&total)

    var logs []*OperationLog
    offset := (page - 1) * pageSize
    err := s.db.Table(s.config.TableName).
        Where("table_name = ? AND business_code = ?", tableName, businessCode).
        Order("id desc").
        Offset(offset).Limit(pageSize).
        Find(&logs).Error

    return logs, total, err
}

// RecordCustom 记录自定义日志
func (s *LogService) RecordCustom(ctx *gin.Context, logType, title string, extra map[string]any) error {
    if s == nil {
        return nil
    }

    traceId, _ := ctx.Get("traceId")
    userId, _ := ctx.Get("currUserId")
    userName, _ := ctx.Get("currUserName")

    log := &OperationLog{
        TraceId:      fmt.Sprintf("%v", traceId),
        LogType:      logType,
        LogTypeName:  title,
        OperatorId:   fmt.Sprintf("%v", userId),
        OperatorName: fmt.Sprintf("%v", userName),
        ClientIp:     ctx.ClientIP(),
        Extra:        extra,
        CreatedAt:    time.Now(),
    }

    return s.Record(log)
}

// RecordAction 记录前端操作日志（页面+按钮）
func (s *LogService) RecordAction(ctx *gin.Context, page, button string, extra map[string]any) error {
    if s == nil {
        return nil
    }

    traceId, _ := ctx.Get("traceId")
    userId, _ := ctx.Get("currUserId")
    userName, _ := ctx.Get("currUserName")

    log := &OperationLog{
        TraceId:      fmt.Sprintf("%v", traceId),
        LogType:      LogTypeACTION,
        LogTypeName:  "前端操作",
        Page:         page,
        Button:       button,
        OperatorId:   fmt.Sprintf("%v", userId),
        OperatorName: fmt.Sprintf("%v", userName),
        ClientIp:     ctx.ClientIP(),
        Extra:        extra,
        CreatedAt:    time.Now(),
    }

    return s.Record(log)
}
```

---

## 7. 与 BaseModel 集成

### 7.1 修改 base.go

在 `base.go` 中修改 `RecordLog` 方法：

```go
// 记录操作日志
func (b *BaseModel[T]) RecordLog(operatorType, operatorTypeName string, oldData, newData any) error {
    // 获取日志服务
    logService := GetService()
    if logService == nil {
        return nil // 日志服务未启用，直接返回
    }

    // 获取 traceId
    traceId, _ := b.Ctx.Get("traceId")

    // 获取业务编码（如果有）
    businessCode := ""
    // 可以通过反射获取实体的业务编码字段

    // 记录日志
    return logService.RecordData(
        b.Ctx.Request.Context(),
        b.TableName,
        b.Id,
        businessCode,
        operatorType,
        operatorTypeName,
        oldData,
        newData,
    )
}
```

### 7.2 嵌套日志（主从表关联）

当业务涉及主从表（如销售单+销售明细）时，使用 `RecordWithChildren` 方法一次记录完整变更：

```go
// 创建销售单（含明细）时记录嵌套日志
func CreateSalesOrder(ctx *gin.Context, req *CreateOrderRequest) error {
    logService := log.GetService()

    // 记录主表+明细变更日志
    logService.RecordWithChildren(ctx, &log.ParentLog{
        TableName:      "sales_order",
        RecordId:       order.Id,
        BusinessCode:   order.OrderId,
        OperatorType:   "create",
        OperatorTypeName: "创建订单",
        OldValue:       nil,
        NewValue:       order,
    }, []*log.ChildLog{
        {
            TableName:      "sales_order_detail",
            RecordId:       detail1.Id,
            BusinessCode:   detail1.DetailId,
            RelationType:   log.RelationTypeDetail,
            OldValue:       nil,
            NewValue:       detail1,
        },
        {
            TableName:      "sales_order_detail",
            RecordId:       detail2.Id,
            BusinessCode:   detail2.DetailId,
            RelationType:   log.RelationTypeDetail,
            OldValue:       nil,
            NewValue:       detail2,
        },
    })

    return nil
}
```

### 7.3 查询嵌套日志

查询时自动组装嵌套结构，前端可直接渲染：

```go
// 查询销售单的变更历史（含明细）
func GetOrderLogHistory(ctx *gin.Context) {
    logService := log.GetService()
    orderId := ctx.Param("id")

    // 查询并自动组装嵌套结构
    logs, err := logService.QueryNestedByRecord(ctx.Request.Context(), "sales_order", orderId)

    // 返回结果示例：
    // [
    //   {
    //     "id": 1,
    //     "tableName": "sales_order",
    //     "recordId": 1001,
    //     "businessCode": "SO202602270001",
    //     "logType": "DATA",
    //     "logTypeName": "创建订单",
    //     "oldValue": null,
    //     "newValue": {...},
    //     "changedFields": [...],
    //     "children": [
    //       {
    //         "id": 2,
    //         "parentLogId": 1,
    //         "tableName": "sales_order_detail",
    //         "recordId": 2001,
    //         "relationType": "detail",
    //         "oldValue": null,
    //         "newValue": {...},
    //         "changedFields": [...]
    //       },
    //       {
    //         "id": 3,
    //         "parentLogId": 1,
    //         "tableName": "sales_order_detail",
    //         "recordId": 2002,
    //         ...
    //       }
    //     ]
    //   }
    // ]

    ctx.JSON(200, logs)
}
```

### 7.4 字段中文名（新旧值对比展示）

日志的 `ChangedFields` 字段包含字段中文名，方便前端展示：

```go
// ChangedField 变更字段结构
type ChangedField struct {
    Field         string `json:"field"`         // 字段英文名
    FieldName     string `json:"fieldName"`     // 字段中文名（从 comment 获取）
    OldValue      any    `json:"oldValue"`      // 旧值
    NewValue      any    `json:"newValue"`      // 新值
    ChangeType    string `json:"changeType"`    // 变更类型：modified/added/removed
}

// 示例：业务模型定义
type SalesOrder struct {
    Id          uint64  `json:"id" comment:"主键ID"`
    OrderId     string  `json:"orderId" comment:"订单编号"`
    CustomerId  uint64  `json:"customerId" comment:"客户ID"`
    CustomerName string `json:"customerName" comment:"客户名称"`
    TotalAmount float64 `json:"totalAmount" comment:"订单金额"`
    Status      int     `json:"status" comment:"订单状态"`
    Remark      string  `json:"remark" comment:"备注"`
}

// 记录日志时，自动从 comment tag 提取中文名
// 输出的 changedFields：
// [
//   {"field": "customerName", "fieldName": "客户名称", "oldValue": "张三", "newValue": "李四", "changeType": "modified"},
//   {"field": "totalAmount", "fieldName": "订单金额", "oldValue": 1000, "newValue": 1500, "changeType": "modified"},
//   {"field": "status", "fieldName": "订单状态", "oldValue": 0, "newValue": 1, "changeType": "modified"}
// ]
```

### 7.5 业务代码中使用

```go
// 业务代码中记录自定义日志
func CreateOrder(ctx *gin.Context, req *CreateOrderRequest) error {
    // 获取日志服务
    logService := log.GetService()

    // 记录业务事件
    logService.RecordCustom(ctx, "BUSINESS", "创建订单", map[string]any{
        "orderId":     req.OrderId,
        "customer":    req.CustomerName,
        "amount":      req.Amount,
    })

    // ... 业务逻辑

    return nil
}
```

### 7.6 前端操作日志

前端可通过 API 记录用户在页面上的按钮点击操作：

```go
// 前端操作日志接口
func RecordActionLog(ctx *gin.Context, req *ActionLogRequest) error {
    logService := log.GetService()

    // 记录前端操作：页面 + 按钮
    return logService.RecordAction(ctx, req.Page, req.Button, map[string]any{
        "routeParams":  req.RouteParams,  // 路由参数
        "queryParams":  req.QueryParams,  // 查询参数
        "formData":     req.FormData,     // 表单数据
        "userAgent":    ctx.GetHeader("User-Agent"),
    })
}

// 请求结构
type ActionLogRequest struct {
    Page        string         `json:"page" binding:"required"`    // 页面路径，如 "/order/list"
    Button      string         `json:"button" binding:"required"`  // 按钮名称，如 "新增订单"
    RouteParams map[string]any `json:"routeParams"`                // 路由参数
    QueryParams map[string]any `json:"queryParams"`                // 查询参数
    FormData    map[string]any `json:"formData"`                   // 表单数据
}
```

**前端调用示例：**

```javascript
// 记录用户点击了"新增订单"按钮
axios.post('/api/log/action', {
    page: '/order/list',
    button: '新增订单',
    routeParams: { id: '123' },
    queryParams: { status: 'pending' }
})

// 记录用户点击了"导出Excel"按钮
axios.post('/api/log/action', {
    page: '/report/sales',
    button: '导出Excel',
    queryParams: { month: '2026-02' }
})

// 记录用户点击了"提交审批"按钮
axios.post('/api/log/action', {
    page: '/approval/form',
    button: '提交审批',
    formData: { approvalId: 'AP001', amount: 10000 }
})
```

**日志查询效果：**

| 时间 | 操作人 | 页面 | 按钮 | 参数 |
|------|--------|------|------|------|
| 2026-02-27 10:30:15 | 张三 | /order/list | 新增订单 | - |
| 2026-02-27 10:30:22 | 张三 | /order/create | 保存 | orderId: SO001 |
| 2026-02-27 10:35:00 | 李四 | /report/sales | 导出Excel | month: 2026-02 |
| 2026-02-27 11:00:00 | 王五 | /approval/form | 提交审批 | amount: 10000 |

**应用场景：**
- 用户行为分析
- 操作审计追踪
- 热门功能统计
- 异常操作告警

---

## 8. 实现补充

### 8.1 嵌套日志记录方法

在 `log.go` 中添加以下方法：

```go
// ParentLog 主日志
type ParentLog struct {
    TableName        string
    RecordId         uint64
    BusinessCode     string
    OperatorType     string
    OperatorTypeName string
    OldValue         any
    NewValue         any
}

// ChildLog 子日志
type ChildLog struct {
    TableName        string
    RecordId         uint64
    BusinessCode     string
    RelationType     string // main/detail/relation
    OldValue         any
    NewValue         any
}

// RecordWithChildren 记录主表+子表嵌套日志
func (s *LogService) RecordWithChildren(ctx context.Context, parent *ParentLog, children []*ChildLog) error {
    if s == nil || !s.config.DataLogEnabled {
        return nil
    }

    traceId, _ := ctx.Value("traceId").(string)
    userId, _ := ctx.Value("currUserId").(string)
    userName, _ := ctx.Value("currUserName").(string)

    // 开启事务，保证原子性
    return s.db.Transaction(func(tx *gorm.DB) error {
        // 1. 记录主日志
        parentLog := &OperationLog{
            TraceId:        traceId,
            LogType:        LogTypeDATA,
            LogTypeName:    parent.OperatorTypeName,
            ParentLogId:    0, // 主日志
            RelationType:   RelationTypeMain,
            TableName:      parent.TableName,
            RecordId:       parent.RecordId,
            BusinessCode:   parent.BusinessCode,
            OldValue:       parent.OldValue,
            NewValue:       parent.NewValue,
            ChangedFields:  s.computeChangedFieldsWithNames(parent.OldValue, parent.NewValue),
            OperatorId:     userId,
            OperatorName:   userName,
            CreatedAt:      time.Now(),
        }

        if err := tx.Table(s.config.TableName).Create(parentLog).Error; err != nil {
            return err
        }

        // 2. 记录子日志
        for _, child := range children {
            childLog := &OperationLog{
                TraceId:        traceId,
                LogType:        LogTypeDATA,
                LogTypeName:    parent.OperatorTypeName + "-明细",
                ParentLogId:    parentLog.Id, // 关联主日志
                RelationType:   child.RelationType,
                TableName:      child.TableName,
                RecordId:       child.RecordId,
                BusinessCode:   child.BusinessCode,
                OldValue:       child.OldValue,
                NewValue:       child.NewValue,
                ChangedFields:  s.computeChangedFieldsWithNames(child.OldValue, child.NewValue),
                OperatorId:     userId,
                OperatorName:   userName,
                CreatedAt:      time.Now(),
            }

            if err := tx.Table(s.config.TableName).Create(childLog).Error; err != nil {
                return err
            }
        }

        return nil
    })
}
```

### 8.2 嵌套日志查询方法

```go
// QueryNestedByRecord 查询嵌套日志（自动组装子日志）
func (s *LogService) QueryNestedByRecord(ctx context.Context, tableName string, recordId uint64) ([]*OperationLog, error) {
    if s == nil {
        return nil, nil
    }

    // 1. 查询主日志
    var mainLogs []*OperationLog
    err := s.db.Table(s.config.TableName).
        Where("table_name = ? AND record_id = ? AND parent_log_id = 0", tableName, recordId).
        Order("id desc").
        Find(&mainLogs).Error
    if err != nil {
        return nil, err
    }

    if len(mainLogs) == 0 {
        return mainLogs, nil
    }

    // 2. 收集主日志ID
    mainLogIds := make([]uint64, len(mainLogs))
    for i, log := range mainLogs {
        mainLogIds[i] = log.Id
    }

    // 3. 查询所有子日志
    var childLogs []*OperationLog
    err = s.db.Table(s.config.TableName).
        Where("parent_log_id IN ?", mainLogIds).
        Order("id asc").
        Find(&childLogs).Error
    if err != nil {
        return nil, err
    }

    // 4. 组装嵌套结构
    childrenMap := make(map[uint64][]*OperationLog)
    for _, child := range childLogs {
        childrenMap[child.ParentLogId] = append(childrenMap[child.ParentLogId], child)
    }

    for _, main := range mainLogs {
        main.Children = childrenMap[main.Id]
    }

    return mainLogs, nil
}
```

### 8.3 字段中文名提取

```go
// ChangedField 变更字段（含中文名）
type ChangedField struct {
    Field      string `json:"field"`      // 字段英文名
    FieldName  string `json:"fieldName"`  // 字段中文名
    OldValue   any    `json:"oldValue"`   // 旧值
    NewValue   any    `json:"newValue"`   // 新值
    ChangeType string `json:"changeType"` // 变更类型：modified/added/removed
}

// computeChangedFieldsWithNames 计算变更字段（含中文名）
func (s *LogService) computeChangedFieldsWithNames(oldValue, newValue any) []ChangedField {
    if newValue == nil {
        return nil
    }

    // 获取新值的字段信息（包含 comment）
    fieldNames := s.extractFieldNames(newValue)

    oldMap := s.toMap(oldValue)
    newMap := s.toMap(newValue)

    if newMap == nil {
        return nil
    }

    var changed []ChangedField
    for key, newVal := range newMap {
        oldVal, exists := oldMap[key]
        if !exists {
            changed = append(changed, ChangedField{
                Field:      key,
                FieldName:  fieldNames[key],
                OldValue:   nil,
                NewValue:   newVal,
                ChangeType: "added",
            })
            continue
        }

        if !reflect.DeepEqual(oldVal, newVal) {
            changed = append(changed, ChangedField{
                Field:      key,
                FieldName:  fieldNames[key],
                OldValue:   oldVal,
                NewValue:   newVal,
                ChangeType: "modified",
            })
        }
    }

    // 检查被删除的字段
    if oldMap != nil {
        for key, oldVal := range oldMap {
            if _, exists := newMap[key]; !exists {
                changed = append(changed, ChangedField{
                    Field:      key,
                    FieldName:  fieldNames[key],
                    OldValue:   oldVal,
                    NewValue:   nil,
                    ChangeType: "removed",
                })
            }
        }
    }

    return changed
}

// extractFieldNames 从结构体 tag 中提取字段名映射
func (s *LogService) extractFieldNames(v any) map[string]string {
    result := make(map[string]string)

    val := reflect.ValueOf(v)
    if val.Kind() == reflect.Ptr {
        val = val.Elem()
    }
    if val.Kind() != reflect.Struct {
        return result
    }

    typ := val.Type()
    for i := 0; i < typ.NumField(); i++ {
        field := typ.Field(i)

        // 获取 json tag
        jsonTag := field.Tag.Get("json")
        if jsonTag == "" || jsonTag == "-" {
            continue
        }
        // 处理 json:"name,omitempty" 的情况
        jsonName := strings.Split(jsonTag, ",")[0]

        // 获取 comment tag（中文名）
        commentTag := field.Tag.Get("comment")
        result[jsonName] = commentTag
    }

    return result
}
```

---

## 9. 状态机事件自动记录日志

### 9.1 自动记录机制

当使用 BaseModel 的 `EventExecution` 方法执行状态机事件时，**事件执行成功后会自动记录日志**：

```go
// base.go 中的 EventExecution 方法
func (b *BaseModel[T]) EventExecution(initStatus, event, eventZhName string, args ...any) error {
    // 1. 状态机校验
    // 2. 记录旧数据
    oldData := new(T)
    copier.Copy(oldData, entity)

    // 3. 执行状态流转
    err = b.StatesMachine.Event(ctx, event, args)

    // 4. 保存最新状态
    err = b.Tx().Save(entity).Error

    // 5. 自动记录状态变更日志（异步写入）
    b.RecordLog(event, eventZhName, oldData, entity)

    return nil
}
```

### 9.2 日志类型

状态变更日志的 `log_type` 为 `STATE`，包含完整的变更前后数据：

| 字段 | 值 |
|------|-----|
| log_type | STATE |
| log_type_name | 事件中文名（如"确认订单"、"发货"） |
| table_name | 业务表名 |
| record_id | 记录ID |
| old_value | 变更前完整数据 |
| new_value | 变更后完整数据 |
| changed_fields | 变更字段列表（含中文名） |

### 9.3 使用示例

```go
// 定义状态事件
var Events = []fsm.EventDesc{
    {Src: []string{"0"}, Name: "confirm", Dst: "1"}, // 制单 -> 已确认
    {Src: []string{"1"}, Name: "ship", Dst: "2"},    // 已确认 -> 已发货
    {Src: []string{"2"}, Name: "receive", Dst: "3"}, // 已发货 -> 已签收
}

// 初始化状态机
err := order.InitStateMachine(strconv.Itoa(order.Status), Events, order.EventCallBack)

// 执行事件（自动记录日志）
err := order.Transaction(func(tx *gorm.DB) error {
    return order.EventExecution(strconv.Itoa(order.Status), "confirm", "确认订单")
})

// 日志自动记录：
// - log_type: STATE
// - log_type_name: 确认订单
// - old_value: {status: 0, ...}
// - new_value: {status: 1, ...}
// - changed_fields: [{field: "status", fieldName: "状态", oldValue: 0, newValue: 1, changeType: "modified"}]
```

### 9.4 异步写入保证

状态变更日志与其他日志一样，通过异步队列写入数据库：

1. **事务内记录**：日志记录在事务成功后触发
2. **异步写入**：日志通过缓冲队列异步写入，不影响业务性能
3. **失败处理**：日志写入失败不影响业务事务（已提交）

```
业务请求
    │
    ▼
┌─────────────────┐
│ 事务开始        │
└─────────────────┘
    │
    ▼
┌─────────────────┐
│ 执行状态事件    │
└─────────────────┘
    │
    ▼
┌─────────────────┐
│ 保存状态变更    │
└─────────────────┘
    │
    ▼
┌─────────────────┐
│ 事务提交        │
└─────────────────┘
    │
    ▼
┌─────────────────┐
│ 记录日志到队列  │ ← 非阻塞，立即返回
└─────────────────┘
    │
    ▼ (异步)
┌─────────────────┐
│ 批量写入数据库  │
└─────────────────┘
```

### 9.5 与 BaseModel 集成说明

BaseModel 中已预埋 `RecordLog` 方法，状态机事件执行后自动调用：

```go
// base.go 中的 RecordLog 方法（由 log 包注入实现）
func (b *BaseModel[T]) RecordLog(operatorType, operatorTypeName string, oldData, newData any) error {
    logService := GetService()
    if logService == nil {
        return nil // 日志服务未启用，直接返回
    }

    return logService.RecordData(
        b.Ctx.Request.Context(),
        b.TableName,
        b.Id,
        "", // businessCode（可扩展）
        operatorType,
        operatorTypeName,
        oldData,
        newData,
    )
}
```

**触发场景：**

| 方法 | 日志类型 | 说明 |
|------|----------|------|
| `Create()` | DATA/create | 创建数据 |
| `Update()` | DATA/update | 更新数据 |
| `EventExecution()` | STATE/{事件名} | 状态流转 |

---

## 10. 使用示例

### 10.1 最简示例

```go
package main

import (
    "github.com/gin-gonic/gin"
    "github.com/jianyuezhexue/base/log"
    "gorm.io/driver/mysql"
    "gorm.io/gorm"
)

func main() {
    // 初始化数据库
    dsn := "root:root@tcp(localhost:3306)/admin?charset=utf8mb4&parseTime=True&loc=Local"
    db, _ := gorm.Open(mysql.Open(dsn), &gorm.Config{})

    // 创建 Gin 引擎
    r := gin.New()

    // 一行代码启用日志（使用同一个数据库）
    r.Use(log.Middleware(db))

    // 业务路由
    r.POST("/orders", CreateOrder)
    r.GET("/orders/:id", GetOrder)

    r.Run(":8080")
}
```

### 10.2 独立日志库示例

```go
package main

import (
    "github.com/gin-gonic/gin"
    "github.com/jianyuezhexue/base/log"
    "gorm.io/driver/mysql"
    "gorm.io/gorm"
)

func main() {
    // 业务数据库
    dsn := "root:root@tcp(localhost:3306)/admin?charset=utf8mb4&parseTime=True&loc=Local"
    db, _ := gorm.Open(mysql.Open(dsn), &gorm.Config{})

    // 日志数据库（独立的日志库）
    logDsn := "root:root@tcp(localhost:3306)/logs?charset=utf8mb4&parseTime=True&loc=Local"
    logDb, _ := gorm.Open(mysql.Open(logDsn), &gorm.Config{})

    r := gin.New()

    // 使用独立日志库，并配置敏感字段脱敏
    r.Use(log.Middleware(logDb,
        log.WithSensitiveFields([]log.SensitiveField{
            {Table: "users", Fields: []string{"password"}, MaskType: "hidden"},
            {Table: "users", Fields: []string{"phone"}, MaskType: "phone"},
        }),
        log.WithBufferSize(2000),
        log.WithBatchSize(200),
    ))

    r.Run(":8080")
}
```

### 10.3 不启用日志

```go
package main

import (
    "github.com/gin-gonic/gin"
    "github.com/jianyuezhexue/base/log"
    "gorm.io/gorm"
)

func main() {
    db := initDB()

    r := gin.New()

    // 传入 nil 则不启用日志功能
    r.Use(log.Middleware(nil))

    // 或者直接不使用该中间件
    // r.Use(gin.Recovery())

    r.Run(":8080")
}
```

---

## 11. 查询日志

### 11.1 按链路ID查询

```go
// 查询某次请求的完整日志链路
func GetTraceLogs(ctx *gin.Context) {
    logService := log.GetService()
    traceId := ctx.Query("traceId")

    logs, err := logService.QueryByTraceId(ctx.Request.Context(), traceId)
    if err != nil {
        // 处理错误
    }

    // 返回日志列表
    ctx.JSON(200, logs)
}
```

### 11.2 按业务记录查询

```go
// 查询某条订单的所有变更历史
func GetOrderLogs(ctx *gin.Context) {
    logService := log.GetService()
    orderId := ctx.Param("id")

    page, _ := strconv.Atoi(ctx.DefaultQuery("page", "1"))
    pageSize, _ := strconv.Atoi(ctx.DefaultQuery("pageSize", "20"))

    logs, total, err := logService.QueryByRecord(
        ctx.Request.Context(),
        "sales_order",
        uint64(orderId),
        page,
        pageSize,
    )

    ctx.JSON(200, gin.H{
        "list":  logs,
        "total": total,
    })
}
```

---

## 12. 独立日志服务

### 12.1 启动日志服务

```go
package log

import (
    "github.com/gin-gonic/gin"
    "gorm.io/gorm"
)

// 日志服务配置
type ServiceConfig struct {
    Port int    // 服务端口，默认 2600
    Mode string // gin 模式：debug/release
}

// StartLogService 启动独立的日志服务
// 提供给前端调用的 HTTP 接口
func StartLogService(logDb *gorm.DB, opts ...Option) *gin.Engine {
    // 创建日志服务
    service := New(logDb, opts...)

    // 如果 logDb 为 nil，返回空引擎
    if service == nil {
        return nil
    }

    // 创建 Gin 引擎
    gin.SetMode(gin.ReleaseMode)
    r := gin.New()
    r.Use(gin.Recovery())

    // 注册路由
    registerRoutes(r, service)

    return r
}

// Run 启动日志服务（阻塞运行）
func Run(logDb *gorm.DB, port int, opts ...Option) {
    if port == 0 {
        port = 2600
    }
    r := StartLogService(logDb, opts...)
    if r == nil {
        return
    }
    r.Run(fmt.Sprintf(":%d", port))
}
```

### 12.2 接口定义

```go
// registerRoutes 注册路由
func registerRoutes(r *gin.Engine, service *LogService) {
    api := r.Group("/api/log")
    {
        // 1. 记录前端操作日志
        api.POST("/action", handleRecordAction(service))

        // 2. 通过 traceId 查询请求链路
        api.GET("/trace/:traceId", handleQueryByTraceId(service))

        // 3. 查询记录变更列表（新旧值对比）
        api.GET("/changes", handleQueryChanges(service))

        // 4. 查询变更明细（含嵌套子记录）
        api.GET("/changes/:id", handleQueryChangeDetail(service))
    }
}
```

### 12.3 接口实现

#### 接口1：记录前端操作日志

```go
// handleRecordAction 记录前端操作日志
// POST /api/log/action
func handleRecordAction(service *LogService) gin.HandlerFunc {
    return func(ctx *gin.Context) {
        var req ActionLogRequest
        if err := ctx.ShouldBindJSON(&req); err != nil {
            ctx.JSON(400, gin.H{"error": err.Error()})
            return
        }

        err := service.RecordAction(ctx, req.Page, req.Button, map[string]any{
            "routeParams": req.RouteParams,
            "queryParams": req.QueryParams,
            "formData":    req.FormData,
        })

        if err != nil {
            ctx.JSON(500, gin.H{"error": err.Error()})
            return
        }

        ctx.JSON(200, gin.H{"success": true})
    }
}

// ActionLogRequest 前端操作日志请求
type ActionLogRequest struct {
    Page        string         `json:"page" binding:"required"`   // 页面路径
    Button      string         `json:"button" binding:"required"` // 按钮名称
    RouteParams map[string]any `json:"routeParams"`               // 路由参数
    QueryParams map[string]any `json:"queryParams"`               // 查询参数
    FormData    map[string]any `json:"formData"`                  // 表单数据
}
```

#### 接口2：通过 TraceId 查询请求链路

```go
// handleQueryByTraceId 通过 TraceId 查询请求链路
// GET /api/log/trace/:traceId
func handleQueryByTraceId(service *LogService) gin.HandlerFunc {
    return func(ctx *gin.Context) {
        traceId := ctx.Param("traceId")
        if traceId == "" {
            ctx.JSON(400, gin.H{"error": "traceId is required"})
            return
        }

        logs, err := service.QueryByTraceId(ctx.Request.Context(), traceId)
        if err != nil {
            ctx.JSON(500, gin.H{"error": err.Error()})
            return
        }

        // 按类型分组
        result := &TraceLogResponse{
            TraceId:    traceId,
            APILogs:    []*OperationLog{},
            DataLogs:   []*OperationLog{},
            StateLogs:  []*OperationLog{},
            ActionLogs: []*OperationLog{},
            CustomLogs: []*OperationLog{},
        }

        for _, log := range logs {
            switch log.LogType {
            case LogTypeAPI:
                result.APILogs = append(result.APILogs, log)
            case LogTypeDATA:
                result.DataLogs = append(result.DataLogs, log)
            case LogTypeSTATE:
                result.StateLogs = append(result.StateLogs, log)
            case LogTypeACTION:
                result.ActionLogs = append(result.ActionLogs, log)
            case LogTypeCUSTOM:
                result.CustomLogs = append(result.CustomLogs, log)
            }
        }

        // 统计信息
        result.Statistics = &TraceStatistics{
            TotalCount:     len(logs),
            APICount:       len(result.APILogs),
            DataCount:      len(result.DataLogs),
            StateCount:     len(result.StateLogs),
            ActionCount:    len(result.ActionLogs),
        }

        ctx.JSON(200, result)
    }
}

// TraceLogResponse 链路日志响应
type TraceLogResponse struct {
    TraceId     string            `json:"traceId"`
    APILogs     []*OperationLog   `json:"apiLogs"`     // API日志
    DataLogs    []*OperationLog   `json:"dataLogs"`    // 数据变更日志
    StateLogs   []*OperationLog   `json:"stateLogs"`   // 状态变更日志
    ActionLogs  []*OperationLog   `json:"actionLogs"`  // 前端操作日志
    CustomLogs  []*OperationLog   `json:"customLogs"`  // 自定义日志
    Statistics  *TraceStatistics  `json:"statistics"`  // 统计信息
}

// TraceStatistics 链路统计
type TraceStatistics struct {
    TotalCount  int `json:"totalCount"`  // 总数
    APICount    int `json:"apiCount"`    // API数
    DataCount   int `json:"dataCount"`   // 数据变更数
    StateCount  int `json:"stateCount"`  // 状态变更数
    ActionCount int `json:"actionCount"` // 前端操作数
}
```

#### 接口3：查询记录变更列表

```go
// handleQueryChanges 查询记录变更列表
// GET /api/log/changes?tableName=sales_order&recordId=1001
func handleQueryChanges(service *LogService) gin.HandlerFunc {
    return func(ctx *gin.Context) {
        tableName := ctx.Query("tableName")
        recordIdStr := ctx.Query("recordId")

        if tableName == "" || recordIdStr == "" {
            ctx.JSON(400, gin.H{"error": "tableName and recordId are required"})
            return
        }

        recordId, _ := strconv.ParseUint(recordIdStr, 10, 64)

        page, _ := strconv.Atoi(ctx.DefaultQuery("page", "1"))
        pageSize, _ := strconv.Atoi(ctx.DefaultQuery("pageSize", "20"))

        logs, total, err := service.QueryNestedByRecord(ctx.Request.Context(), tableName, recordId)
        if err != nil {
            ctx.JSON(500, gin.H{"error": err.Error()})
            return
        }

        ctx.JSON(200, gin.H{
            "list":     logs,
            "total":    total,
            "page":     page,
            "pageSize": pageSize,
        })
    }
}
```

#### 接口4：查询变更明细

```go
// handleQueryChangeDetail 查询变更明细
// GET /api/log/changes/:id
func handleQueryChangeDetail(service *LogService) gin.HandlerFunc {
    return func(ctx *gin.Context) {
        idStr := ctx.Param("id")
        if idStr == "" {
            ctx.JSON(400, gin.H{"error": "id is required"})
            return
        }

        id, _ := strconv.ParseUint(idStr, 10, 64)

        // 查询主日志
        log, err := service.QueryById(ctx.Request.Context(), id)
        if err != nil {
            ctx.JSON(500, gin.H{"error": err.Error()})
            return
        }

        if log == nil {
            ctx.JSON(404, gin.H{"error": "log not found"})
            return
        }

        // 如果是主日志，查询子日志
        if log.ParentLogId == 0 {
            children, _ := service.QueryChildren(ctx.Request.Context(), id)
            log.Children = children
        }

        ctx.JSON(200, log)
    }
}

// QueryById 根据ID查询单条日志
func (s *LogService) QueryById(ctx context.Context, id uint64) (*OperationLog, error) {
    if s == nil {
        return nil, nil
    }

    var log OperationLog
    err := s.db.Table(s.config.TableName).Where("id = ?", id).First(&log).Error
    if err != nil {
        return nil, err
    }
    return &log, nil
}

// QueryChildren 查询子日志
func (s *LogService) QueryChildren(ctx context.Context, parentLogId uint64) ([]*OperationLog, error) {
    if s == nil {
        return nil, nil
    }

    var logs []*OperationLog
    err := s.db.Table(s.config.TableName).
        Where("parent_log_id = ?", parentLogId).
        Order("id asc").
        Find(&logs).Error
    return logs, err
}
```

### 12.4 使用方式

#### 方式一：集成到主服务

```go
func main() {
    // 初始化数据库
    db := initDB()

    // 创建 Gin 引擎
    r := gin.New()

    // 注册日志中间件
    r.Use(log.Middleware(db))

    // 注册日志 API 接口（可选，与主服务共用端口）
    log.RegisterRoutes(r, log.GetService())

    // 业务路由
    setupRoutes(r, db)

    r.Run(":8080")
}
```

#### 方式二：独立服务

```go
func main() {
    // 初始化日志数据库
    logDb := initLogDB()

    // 启动独立日志服务（端口 2600）
    go log.Run(logDb, 2600)

    // 主业务服务
    r := gin.New()
    r.Use(log.Middleware(logDb))
    setupRoutes(r)
    r.Run(":8080")
}
```

#### 方式三：仅启动日志服务

```go
func main() {
    // 初始化日志数据库
    logDb := initLogDB()

    // 启动日志服务（阻塞运行）
    log.Run(logDb, 2600)
}
```

### 12.5 接口文档

| 接口 | 方法 | 路径 | 说明 |
|------|------|------|------|
| 记录前端操作 | POST | `/api/log/action` | 前端调用记录按钮点击 |
| 查询链路日志 | GET | `/api/log/trace/:traceId` | 查询某次请求的完整链路 |
| 查询变更列表 | GET | `/api/log/changes?tableName=xxx&recordId=xxx` | 查询记录的变更历史 |
| 查询变更明细 | GET | `/api/log/changes/:id` | 查询单条变更日志详情 |

---

## 13. 最佳实践

### 12.1 数据库分离

建议使用独立的日志数据库，避免影响业务库性能：

```go
// 业务库
db, _ := gorm.Open(mysql.Open("admin_dsn"))

// 日志库（可以是同一实例的不同数据库）
logDb, _ := gorm.Open(mysql.Open("logs_dsn"))
```

### 12.2 异步写入

生产环境建议开启异步写入（默认已开启）：

```go
r.Use(log.Middleware(logDb,
    log.WithAsyncWrite(true),
    log.WithBufferSize(2000),   // 根据并发量调整
    log.WithBatchSize(200),      // 批量写入数量
    log.WithFlushInterval(2),    // 刷新间隔（秒）
))
```

### 12.3 日志清理

系统默认保留15天日志，每天凌晨2点自动清理过期日志：

```go
// 默认15天（无需配置）
r.Use(log.Middleware(logDb))

// 自定义保留天数
r.Use(log.Middleware(logDb,
    log.WithRetainDays(30),  // 保留30天
))

// 永久保留（不清理）
r.Use(log.Middleware(logDb,
    log.WithRetainDays(0),   // 0表示永久保留
))
```

### 12.4 敏感字段配置

务必配置敏感字段脱敏：

```go
r.Use(log.Middleware(logDb,
    log.WithSensitiveFields([]log.SensitiveField{
        // 完全隐藏
        {Table: "users", Fields: []string{"password", "salt"}, MaskType: "hidden"},

        // 手机号脱敏
        {Table: "users", Fields: []string{"phone"}, MaskType: "phone"},

        // 身份证脱敏
        {Table: "customers", Fields: []string{"id_card"}, MaskType: "idcard"},

        // 部分隐藏
        {Table: "*", Fields: []string{"bank_card"}, MaskType: "partial"},
    }),
))
```

### 12.5 优雅关闭

应用关闭时，确保日志写入完成：

```go
func main() {
    // ... 初始化

    r.Run(":8080")

    // 应用关闭时
    logService := log.GetService()
    if logService != nil {
        logService.Stop()
    }
}
```

---

## 14. 总结

简化方案的核心优势：

| 项目 | 效果 |
|------|------|
| **使用复杂度** | 从 30+ 行代码降到 1 行 |
| **必须配置项** | 从 10+ 项降到 1 项（logDb） |
| **表创建** | 自动检测并创建 |
| **中间件数量** | 从 3 个降到 1 个 |
| **GORM 回调** | 自动注册 |
| **默认行为** | 开箱即用 |
| **高级配置** | Option 模式按需配置 |

业务开发只需关注：
1. 传入 `logDb`（nil 则不启用）
2. 可选：配置敏感字段脱敏
3. 可选：调整异步参数