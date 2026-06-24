package log

import (
	"time"
)

// OperationLog 操作日志模型
type OperationLog struct {
	Id           uint64          `gorm:"primarykey" json:"id"`
	TraceId      string          `gorm:"column:trace_id;type:varchar(64);not null;index:idx_trace_id" json:"traceId"`
	LogType      string          `gorm:"column:log_type;type:varchar(32);not null;index:idx_log_type" json:"logType"`
	LogTypeName  string          `gorm:"column:log_type_name;type:varchar(64)" json:"logTypeName"`

	// 关联关系（支持嵌套日志）
	ParentLogId  uint64          `gorm:"column:parent_log_id;index:idx_parent_log_id" json:"parentLogId"` // 父日志ID，0表示主日志
	RelationType string          `gorm:"column:relation_type;type:varchar(32)" json:"relationType"`        // 关联类型：main/detail/relation

	// 操作对象
	Table        string          `gorm:"column:table_name;type:varchar(128);index:idx_table_record" json:"tableName"`
	RecordId     uint64          `gorm:"column:record_id;index:idx_table_record" json:"recordId"`
	BusinessCode string          `gorm:"column:business_code;type:varchar(128);index:idx_business_code" json:"businessCode"`

	// 前端操作日志专用
	Page         string          `gorm:"column:page;type:varchar(256);index:idx_page_button" json:"page"`     // 页面路径/名称
	Button       string          `gorm:"column:button;type:varchar(128);index:idx_page_button" json:"button"` // 按钮名称

	// 变更数据
	OldValue      any `gorm:"column:old_value;type:json" json:"oldValue"`
	NewValue      any `gorm:"column:new_value;type:json" json:"newValue"`
	ChangedFields any `gorm:"column:changed_fields;type:json" json:"changedFields"`

	// API 日志专用
	Method       string `gorm:"column:method;type:varchar(16)" json:"method"`
	Path         string `gorm:"column:path;type:varchar(512)" json:"path"`
	StatusCode   int    `gorm:"column:status_code" json:"statusCode"`
	Duration     int64  `gorm:"column:duration" json:"duration"`
	RequestBody  any    `gorm:"column:request_body;type:json" json:"requestBody"`
	ResponseBody any    `gorm:"column:response_body;type:json" json:"responseBody"`
	ErrorMessage string `gorm:"column:error_message;type:text" json:"errorMessage"`

	// 操作信息
	OperatorId   string    `gorm:"column:operator_id;type:varchar(64);index:idx_operator_id" json:"operatorId"`
	OperatorName string    `gorm:"column:operator_name;type:varchar(128)" json:"operatorName"`
	ClientIp     string    `gorm:"column:client_ip;type:varchar(64)" json:"clientIp"`

	// 扩展
	Extra     any       `gorm:"column:extra;type:json" json:"extra"`
	CreatedAt time.Time `gorm:"column:created_at;index:idx_created_at" json:"createdAt"`

	// 查询时填充（非数据库字段）
	Children []*OperationLog `gorm:"-" json:"children,omitempty"` // 子日志列表
}

// TableName 表名
func (OperationLog) TableName() string {
	return "operation_logs"
}

// 日志类型常量
const (
	LogTypeAPI    = "API"    // 接口请求日志
	LogTypeDATA   = "DATA"   // 数据变更日志（Create/Update/Delete）
	LogTypeSQL    = "SQL"    // SQL执行日志
	LogTypeSTATE  = "STATE"  // 状态机事件日志
	LogTypeCUSTOM = "CUSTOM" // 自定义业务日志
	LogTypeACTION = "ACTION" // 前端操作日志（页面+按钮）
)

// 关联类型常量
const (
	RelationTypeMain     = "main"     // 主表日志
	RelationTypeDetail   = "detail"   // 明细表日志
	RelationTypeRelation = "relation" // 关联表日志
)

// ChangedField 变更字段（含中文名）
type ChangedField struct {
	Field      string `json:"field"`      // 字段英文名
	FieldName  string `json:"fieldName"`  // 字段中文名
	OldValue   any    `json:"oldValue"`   // 旧值
	NewValue   any    `json:"newValue"`   // 新值
	ChangeType string `json:"changeType"` // 变更类型：modified/added/removed
}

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
	TableName      string
	RecordId       uint64
	BusinessCode   string
	RelationType   string // main/detail/relation
	OldValue       any
	NewValue       any
}

// ActionLogRequest 前端操作日志请求
type ActionLogRequest struct {
	Page        string         `json:"page" binding:"required"`    // 页面路径
	Button      string         `json:"button" binding:"required"` // 按钮名称
	RouteParams map[string]any `json:"routeParams"`                // 路由参数
	QueryParams map[string]any `json:"queryParams"`                // 查询参数
	FormData    map[string]any `json:"formData"`                  // 表单数据
}

// TraceLogResponse 链路日志响应
type TraceLogResponse struct {
	TraceId    string           `json:"traceId"`
	APILogs    []*OperationLog  `json:"apiLogs"`    // API日志
	DataLogs   []*OperationLog  `json:"dataLogs"`   // 数据变更日志
	StateLogs  []*OperationLog  `json:"stateLogs"`  // 状态变更日志
	ActionLogs []*OperationLog  `json:"actionLogs"` // 前端操作日志
	CustomLogs []*OperationLog  `json:"customLogs"` // 自定义日志
	Statistics *TraceStatistics `json:"statistics"` // 统计信息
}

// TraceStatistics 链路统计
type TraceStatistics struct {
	TotalCount  int `json:"totalCount"`  // 总数
	APICount    int `json:"apiCount"`    // API数
	DataCount   int `json:"dataCount"`   // 数据变更数
	StateCount  int `json:"stateCount"`  // 状态变更数
	ActionCount int `json:"actionCount"` // 前端操作数
}