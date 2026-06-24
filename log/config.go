package log

import "gorm.io/gorm"

// Config 日志配置（扁平化，所有字段都有默认值）
type Config struct {
	// 基础配置
	LogDb     *gorm.DB // 日志数据库，nil 则不启用
	TableName string   // 日志表名，默认 "operation_logs"

	// 功能开关（默认全部开启）
	ApiLogEnabled  bool // API 日志开关
	DataLogEnabled bool // 数据变更日志开关
	SqlLogEnabled  bool // SQL 日志开关

	// 异步配置
	AsyncEnabled  bool // 异步写入开关
	BufferSize    int  // 缓冲区大小，默认 1000
	BatchSize     int  // 批量写入数量，默认 100
	FlushInterval int  // 刷新间隔（秒），默认 1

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
	RetainDays:      15, // 默认保留15天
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