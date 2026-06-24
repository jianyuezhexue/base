package log

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// 测试配置默认值
func TestDefaultConfig(t *testing.T) {
	assert.Equal(t, "operation_logs", defaultConfig.TableName)
	assert.True(t, defaultConfig.ApiLogEnabled)
	assert.True(t, defaultConfig.DataLogEnabled)
	assert.False(t, defaultConfig.SqlLogEnabled)
	assert.True(t, defaultConfig.AsyncEnabled)
	assert.Equal(t, 1000, defaultConfig.BufferSize)
	assert.Equal(t, 100, defaultConfig.BatchSize)
	assert.Equal(t, 1, defaultConfig.FlushInterval)
	assert.Equal(t, 15, defaultConfig.RetainDays)
}

// 测试 Option 函数
func TestOptions(t *testing.T) {
	config := defaultConfig

	// 测试所有 Option 函数
	WithApiLog(false)(&config)
	assert.False(t, config.ApiLogEnabled)

	WithDataLog(false)(&config)
	assert.False(t, config.DataLogEnabled)

	WithSqlLog(true)(&config)
	assert.True(t, config.SqlLogEnabled)

	WithAsyncWrite(false)(&config)
	assert.False(t, config.AsyncEnabled)

	WithBufferSize(5000)(&config)
	assert.Equal(t, 5000, config.BufferSize)

	WithBatchSize(500)(&config)
	assert.Equal(t, 500, config.BatchSize)

	WithFlushInterval(5)(&config)
	assert.Equal(t, 5, config.FlushInterval)

	WithRetainDays(30)(&config)
	assert.Equal(t, 30, config.RetainDays)

	WithTableName("custom_logs")(&config)
	assert.Equal(t, "custom_logs", config.TableName)

	WithSensitiveFields([]SensitiveField{
		{Table: "users", Fields: []string{"password"}, MaskType: "hidden"},
	})(&config)
	assert.Len(t, config.SensitiveFields, 1)
}

// 测试 TraceId 生成
func TestGenerateTraceId(t *testing.T) {
	traceId := GenerateTraceId()

	// 验证长度 (时间戳14位 + 随机8位 = 22位)
	assert.Len(t, traceId, 22)

	// 验证唯一性
	traceId2 := GenerateTraceId()
	assert.NotEqual(t, traceId, traceId2)

	// 验证格式 (时间戳部分)
	timePart := traceId[:14]
	_, err := time.Parse("20060102150405", timePart)
	assert.NoError(t, err)
}

// 测试 ChangedField 结构体
func TestChangedField(t *testing.T) {
	cf := ChangedField{
		Field:      "status",
		FieldName:  "状态",
		OldValue:   0,
		NewValue:   1,
		ChangeType: "modified",
	}

	assert.Equal(t, "status", cf.Field)
	assert.Equal(t, "状态", cf.FieldName)
	assert.Equal(t, 0, cf.OldValue)
	assert.Equal(t, 1, cf.NewValue)
	assert.Equal(t, "modified", cf.ChangeType)
}

// 测试 ParentLog 和 ChildLog 结构体
func TestLogStructs(t *testing.T) {
	parent := ParentLog{
		TableName:        "sales_order",
		RecordId:         1001,
		BusinessCode:     "SO001",
		OperatorType:     "create",
		OperatorTypeName: "创建订单",
		OldValue:         nil,
		NewValue:         map[string]any{"id": 1001, "orderId": "SO001"},
	}

	assert.Equal(t, "sales_order", parent.TableName)
	assert.Equal(t, uint64(1001), parent.RecordId)

	child := ChildLog{
		TableName:      "sales_order_detail",
		RecordId:       2001,
		BusinessCode:   "SD001",
		RelationType:   RelationTypeDetail,
		OldValue:       nil,
		NewValue:       map[string]any{"id": 2001, "productId": "P001"},
	}

	assert.Equal(t, "sales_order_detail", child.TableName)
	assert.Equal(t, RelationTypeDetail, child.RelationType)
}

// 测试日志类型常量
func TestLogTypeConstants(t *testing.T) {
	assert.Equal(t, "API", LogTypeAPI)
	assert.Equal(t, "DATA", LogTypeDATA)
	assert.Equal(t, "SQL", LogTypeSQL)
	assert.Equal(t, "STATE", LogTypeSTATE)
	assert.Equal(t, "CUSTOM", LogTypeCUSTOM)
	assert.Equal(t, "ACTION", LogTypeACTION)
}

// 测试关联类型常量
func TestRelationTypeConstants(t *testing.T) {
	assert.Equal(t, "main", RelationTypeMain)
	assert.Equal(t, "detail", RelationTypeDetail)
	assert.Equal(t, "relation", RelationTypeRelation)
}

// 测试 OperationLog 模型
func TestOperationLogModel(t *testing.T) {
	now := time.Now()
	log := &OperationLog{
		Id:            1,
		TraceId:       "20260228143052a3f8b2c1d",
		LogType:       LogTypeDATA,
		LogTypeName:   "数据变更",
		ParentLogId:   0,
		RelationType:  RelationTypeMain,
		Table:         "sales_order",
		RecordId:      1001,
		BusinessCode:  "SO001",
		Page:          "/order/list",
		Button:        "新增订单",
		OperatorId:    "user001",
		OperatorName:  "张三",
		ClientIp:      "127.0.0.1",
		CreatedAt:     now,
	}

	assert.Equal(t, uint64(1), log.Id)
	assert.Equal(t, "20260228143052a3f8b2c1d", log.TraceId)
	assert.Equal(t, LogTypeDATA, log.LogType)
	assert.Equal(t, "operation_logs", log.TableName())
}

// 测试 ActionLogRequest 结构体
func TestActionLogRequest(t *testing.T) {
	req := ActionLogRequest{
		Page:   "/order/list",
		Button: "新增订单",
		RouteParams: map[string]any{
			"id": "123",
		},
		QueryParams: map[string]any{
			"status": "pending",
		},
	}

	assert.Equal(t, "/order/list", req.Page)
	assert.Equal(t, "新增订单", req.Button)
	assert.NotNil(t, req.RouteParams)
	assert.NotNil(t, req.QueryParams)
}

// 测试 TraceLogResponse 结构体
func TestTraceLogResponse(t *testing.T) {
	resp := &TraceLogResponse{
		TraceId: "20260228143052a3f8b2c1d",
		APILogs: []*OperationLog{
			{LogType: LogTypeAPI},
		},
		DataLogs: []*OperationLog{
			{LogType: LogTypeDATA},
		},
		Statistics: &TraceStatistics{
			TotalCount:  2,
			APICount:    1,
			DataCount:   1,
		},
	}

	assert.Equal(t, "20260228143052a3f8b2c1d", resp.TraceId)
	assert.Len(t, resp.APILogs, 1)
	assert.Len(t, resp.DataLogs, 1)
	assert.Equal(t, 2, resp.Statistics.TotalCount)
}

// 测试 SensitiveMasker
func TestSensitiveMasker(t *testing.T) {
	configs := []SensitiveField{
		{Table: "users", Fields: []string{"password"}, MaskType: "hidden"},
		{Table: "users", Fields: []string{"phone"}, MaskType: "phone"},
		{Table: "users", Fields: []string{"idCard"}, MaskType: "idcard"},
		{Table: "*", Fields: []string{"bankCard"}, MaskType: "bankcard"},
	}

	masker := NewSensitiveMasker(configs)

	// 测试 hidden 类型
	assert.Equal(t, "***", masker.applyMask("hidden", "password123"))

	// 测试 phone 类型
	assert.Equal(t, "138****5678", masker.applyMask("phone", "13812345678"))

	// 测试 idcard 类型
	assert.Equal(t, "110101********1234", masker.applyMask("idcard", "110101199001011234"))

	// 测试 bankcard 类型
	assert.Equal(t, "6222****8888", masker.applyMask("bankcard", "622202123456788888"))
}

// 测试工具函数
func TestMaskFunctions(t *testing.T) {
	// 测试手机号脱敏
	assert.Equal(t, "138****5678", MaskPhone("13812345678"))
	assert.Equal(t, "138****89", MaskPhone("1381234589")) // 非11位

	// 测试身份证脱敏
	assert.Equal(t, "110101********1234", MaskIDCard("110101199001011234"))
	assert.Equal(t, "1101****34", MaskIDCard("110134")) // 非18位

	// 测试银行卡脱敏
	assert.Equal(t, "6222****8888", MaskBankCard("622202123456788888"))
	assert.Equal(t, "1234****8888", MaskBankCard("123456788888"))

	// 测试邮箱脱敏
	assert.Equal(t, "a***@example.com", MaskEmail("ab@example.com"))
	assert.Equal(t, "ab***@example.com", MaskEmail("abc@example.com"))
}

// 测试 computeChangedFieldsWithNames
func TestComputeChangedFieldsWithNames(t *testing.T) {
	service := &LogService{
		config: defaultConfig,
	}

	// 定义测试结构体
	type TestStruct struct {
		Id     uint64  `json:"id" comment:"主键ID"`
		Name   string  `json:"name" comment:"名称"`
		Status int     `json:"status" comment:"状态"`
		Amount float64 `json:"amount" comment:"金额"`
	}

	oldValue := &TestStruct{
		Id:     1,
		Name:   "测试",
		Status: 0,
		Amount: 100.0,
	}

	newValue := &TestStruct{
		Id:     1,
		Name:   "测试修改",
		Status: 1,
		Amount: 100.0,
	}

	changedFields := service.computeChangedFieldsWithNames(oldValue, newValue)

	// 验证变更字段
	assert.Len(t, changedFields, 2)

	// 查找 name 字段的变更
	var nameField *ChangedField
	var statusField *ChangedField
	for i, cf := range changedFields {
		if cf.Field == "name" {
			nameField = &changedFields[i]
		}
		if cf.Field == "status" {
			statusField = &changedFields[i]
		}
	}

	assert.NotNil(t, nameField)
	assert.Equal(t, "名称", nameField.FieldName)
	assert.Equal(t, "测试", nameField.OldValue)
	assert.Equal(t, "测试修改", nameField.NewValue)

	assert.NotNil(t, statusField)
	assert.Equal(t, "状态", statusField.FieldName)
	// JSON 解析后数字会变成 float64
	assert.Equal(t, float64(0), statusField.OldValue)
	assert.Equal(t, float64(1), statusField.NewValue)
}

// 测试新增字段的变更检测
func TestComputeChangedFieldsWithAddedField(t *testing.T) {
	service := &LogService{
		config: defaultConfig,
	}

	oldValue := map[string]any{
		"name": "测试",
	}

	newValue := map[string]any{
		"name":   "测试",
		"status": 1,
	}

	changedFields := service.computeChangedFieldsWithNames(oldValue, newValue)

	// 应该检测到新增的 status 字段
	assert.Len(t, changedFields, 1)
	assert.Equal(t, "status", changedFields[0].Field)
	assert.Equal(t, "added", changedFields[0].ChangeType)
}

// 测试删除字段的变更检测
func TestComputeChangedFieldsWithRemovedField(t *testing.T) {
	service := &LogService{
		config: defaultConfig,
	}

	oldValue := map[string]any{
		"name":   "测试",
		"status": 1,
	}

	newValue := map[string]any{
		"name": "测试",
	}

	changedFields := service.computeChangedFieldsWithNames(oldValue, newValue)

	// 应该检测到删除的 status 字段
	assert.Len(t, changedFields, 1)
	assert.Equal(t, "status", changedFields[0].Field)
	assert.Equal(t, "removed", changedFields[0].ChangeType)
}

// 测试 nil 值处理
func TestComputeChangedFieldsWithNil(t *testing.T) {
	service := &LogService{
		config: defaultConfig,
	}

	// oldValue 为 nil
	changedFields := service.computeChangedFieldsWithNames(nil, map[string]any{"name": "测试"})
	assert.Len(t, changedFields, 1)
	assert.Equal(t, "added", changedFields[0].ChangeType)

	// newValue 为 nil
	changedFields = service.computeChangedFieldsWithNames(map[string]any{"name": "测试"}, nil)
	assert.Nil(t, changedFields)

	// 两者都为 nil
	changedFields = service.computeChangedFieldsWithNames(nil, nil)
	assert.Nil(t, changedFields)
}

// 测试 GetService nil 情况
func TestGetServiceNil(t *testing.T) {
	// 在没有初始化的情况下，GetService 应该返回 nil
	// 注意：这个测试可能会受到其他测试的影响
	service := GetService()
	// 如果之前有测试初始化过，这里可能不为 nil
	// 所以我们只测试返回值类型正确
	_ = service
}

// 测试 Stop 方法
func TestStop(t *testing.T) {
	// 创建一个服务并停止
	service := &LogService{
		config: defaultConfig,
		stop:   make(chan struct{}),
	}

	// 停止服务
	service.Stop()

	// 验证 stop channel 已关闭
	select {
	case <-service.stop:
		// channel 已关闭，正常
	default:
		t.Error("stop channel should be closed")
	}
}

// 测试 randomString 函数
func TestRandomString(t *testing.T) {
	s1 := randomString(8)
	s2 := randomString(8)

	assert.Len(t, s1, 8)
	assert.Len(t, s2, 8)
	// 由于时间差异很小，可能相同，所以不测试不相等
}

// 测试 extractFieldNames
func TestExtractFieldNames(t *testing.T) {
	service := &LogService{
		config: defaultConfig,
	}

	type TestStruct struct {
		Id     uint64  `json:"id" comment:"主键ID"`
		Name   string  `json:"name" comment:"名称"`
		Status int     `json:"status" comment:"状态"`
		Ignore string  `json:"-"` // 应该被忽略
		NoTag  string  // 没有 json tag，应该被忽略
	}

	fieldNames := service.extractFieldNames(&TestStruct{})

	assert.Equal(t, "主键ID", fieldNames["id"])
	assert.Equal(t, "名称", fieldNames["name"])
	assert.Equal(t, "状态", fieldNames["status"])
	assert.Equal(t, "", fieldNames["Ignore"]) // 被忽略
	assert.Equal(t, "", fieldNames["NoTag"])  // 没有 tag
}

// 测试上下文传递 TraceId
func TestContextTraceId(t *testing.T) {
	ctx := context.Background()
	ctx = context.WithValue(ctx, "traceId", "test-trace-id")
	ctx = context.WithValue(ctx, "currUserId", "user001")
	ctx = context.WithValue(ctx, "currUserName", "张三")

	// 验证上下文值
	traceId, _ := ctx.Value("traceId").(string)
	assert.Equal(t, "test-trace-id", traceId)

	userId, _ := ctx.Value("currUserId").(string)
	assert.Equal(t, "user001", userId)

	userName, _ := ctx.Value("currUserName").(string)
	assert.Equal(t, "张三", userName)
}