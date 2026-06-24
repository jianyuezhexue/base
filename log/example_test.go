package log_test

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jianyuezhexue/base/log"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// 示例1：最简使用
func ExampleSimple() {
	// 初始化数据库
	dsn := "root:root@tcp(localhost:3306)/logs?charset=utf8mb4&parseTime=True&loc=Local"
	logDb, _ := gorm.Open(mysql.Open(dsn), &gorm.Config{})

	// 创建 Gin 引擎
	r := gin.New()

	// 一行代码启用日志
	r.Use(log.Middleware(logDb))

	// 业务路由
	r.POST("/orders", func(ctx *gin.Context) {
		// 业务逻辑...
		ctx.JSON(200, gin.H{"message": "ok"})
	})

	r.Run(":8080")
}

// 示例2：带配置项使用
func ExampleWithConfig() {
	// 初始化数据库
	dsn := "root:root@tcp(localhost:3306)/logs?charset=utf8mb4&parseTime=True&loc=Local"
	logDb, _ := gorm.Open(mysql.Open(dsn), &gorm.Config{})

	r := gin.New()

	// 使用配置项
	r.Use(log.Middleware(logDb,
		log.WithApiLog(true),
		log.WithDataLog(true),
		log.WithAsyncWrite(true),
		log.WithBufferSize(2000),
		log.WithBatchSize(200),
		log.WithRetainDays(30),
		log.WithSensitiveFields([]log.SensitiveField{
			{Table: "users", Fields: []string{"password"}, MaskType: "hidden"},
			{Table: "users", Fields: []string{"phone"}, MaskType: "phone"},
		}),
	))

	r.Run(":8080")
}

// 示例3：记录前端操作日志
func ExampleRecordAction() {
	// 初始化日志服务
	logService := log.GetService()

	// 在业务代码中记录前端操作
	// 前端调用：POST /api/log/action
	// {
	//   "page": "/order/list",
	//   "button": "新增订单",
	//   "routeParams": {"id": "123"},
	//   "queryParams": {"status": "pending"}
	// }
	_ = logService // 使用示例
}

// 示例4：记录嵌套日志（主从表）
func ExampleNestedLog() {
	logService := log.GetService()
	_ = logService // 使用示例

	// 记录销售单 + 明细的嵌套日志
	// err := logService.RecordWithChildren(ctx.Request.Context(), &log.ParentLog{
	// 	TableName:        "sales_order",
	// 	RecordId:         order.Id,
	// 	BusinessCode:      order.OrderId,
	// 	OperatorType:      "create",
	// 	OperatorTypeName:  "创建订单",
	// 	OldValue:          nil,
	// 	NewValue:          order,
	// }, []*log.ChildLog{
	// 	{
	// 		TableName:      "sales_order_detail",
	// 		RecordId:       detail.Id,
	// 		RelationType:   log.RelationTypeDetail,
	// 		OldValue:       nil,
	// 		NewValue:       detail,
	// 	},
	// })
}

// 示例5：查询日志
func ExampleQueryLogs() {
	logService := log.GetService()
	_ = logService // 使用示例

	// // 按链路ID查询
	// logs, _ := logService.QueryByTraceId(ctx.Request.Context(), "20260228143052a3f8b2c1d")

	// // 按记录查询（含嵌套子日志）
	// logs, _ := logService.QueryNestedByRecord(ctx.Request.Context(), "sales_order", 1001)

	// // 按业务编码查询
	// logs, total, _ := logService.QueryByBusinessCode(ctx.Request.Context(), "sales_order", "SO001", 1, 20)
}

// 示例6：启动独立日志服务
func ExampleStartService() {
	// 初始化日志数据库
	dsn := "root:root@tcp(localhost:3306)/logs?charset=utf8mb4&parseTime=True&loc=Local"
	logDb, _ := gorm.Open(mysql.Open(dsn), &gorm.Config{})

	// 方式一：独立运行（端口 2600）
	go log.Run(logDb, 2600)

	// 方式二：获取引擎自行启动
	// engine := log.StartLogService(logDb)
	// engine.Run(":2600")
}

// 示例7：集成到主服务
func ExampleIntegrateToMainService() {
	// 初始化数据库
	dsn := "root:root@tcp(localhost:3306)/admin?charset=utf8mb4&parseTime=True&loc=Local"
	db, _ := gorm.Open(mysql.Open(dsn), &gorm.Config{})

	r := gin.New()

	// 注册日志中间件
	r.Use(log.Middleware(db))

	// 注册日志 API 接口（可选）
	log.RegisterRoutes(r, log.GetService())

	// 业务路由
	r.POST("/api/orders", func(ctx *gin.Context) {
		// 业务逻辑
		ctx.JSON(200, gin.H{"message": "ok"})
	})

	r.Run(":8080")
}

// 示例8：自定义日志
func ExampleCustomLog() {
	// 获取日志服务
	logService := log.GetService()

	// 记录自定义业务日志
	// logService.RecordCustom(ctx, "BUSINESS", "创建订单", map[string]any{
	// 	"orderId":    "SO001",
	// 	"customer":   "张三",
	// 	"amount":     10000,
	// 	"operatorId": "user001",
	// })

	_ = logService // 使用示例
}

// 示例9：日志清理
func ExampleCleanup() {
	logService := log.GetService()
	_ = logService

	// 手动清理 15 天前的日志
	// rowsAffected, err := logService.DeleteOldLogs(context.Background(), 15)

	// 系统自动清理：启动时会自动创建定时任务，每天凌晨2点清理过期日志
	// 默认保留 15 天，可通过 WithRetainDays(30) 配置
}

// 示例10：状态机事件日志
func ExampleStateMachineLog() {
	// 在 BaseModel 的 EventExecution 方法中，状态变更会自动记录日志
	// 无需手动调用

	// 手动记录状态变更日志
	logService := log.GetService()
	_ = logService

	// logService.RecordData(ctx.Request.Context(), "sales_order", order.Id, order.OrderId,
	// 	"STATE", "确认订单", oldOrder, newOrder)
}

// 示例11：关闭日志服务
func ExampleStop() {
	logService := log.GetService()

	// 应用关闭时，确保日志写入完成
	time.Sleep(100 * time.Millisecond) // 等待异步写入完成
	logService.Stop()
}