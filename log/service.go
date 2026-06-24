package log

import (
	"fmt"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ServiceConfig 日志服务配置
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

// RegisterRoutes 注册路由（供外部集成到主服务）
func RegisterRoutes(r *gin.Engine, service *LogService) {
	registerRoutes(r, service)
}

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

		// 5. 按业务编码查询
		api.GET("/business", handleQueryByBusinessCode(service))

		// 6. 健康检查
		api.GET("/health", func(c *gin.Context) {
			c.JSON(200, gin.H{"status": "ok"})
		})
	}
}

// handleRecordAction 记录前端操作日志
// POST /api/log/action
func handleRecordAction(service *LogService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		var req ActionLogRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(400, gin.H{"error": err.Error()})
			return
		}

		// 从请求头获取用户信息
		userId := ctx.GetHeader("X-User-Id")
		userName := ctx.GetHeader("X-User-Name")
		if userId != "" {
			ctx.Set("currUserId", userId)
			ctx.Set("currUserName", userName)
		}

		// 获取或生成 traceId
		traceId := ctx.GetHeader("X-Trace-Id")
		if traceId == "" {
			traceId = GenerateTraceId()
		}
		ctx.Set("traceId", traceId)

		err := service.RecordAction(ctx, req.Page, req.Button, map[string]any{
			"routeParams": req.RouteParams,
			"queryParams": req.QueryParams,
			"formData":    req.FormData,
		})

		if err != nil {
			ctx.JSON(500, gin.H{"error": err.Error()})
			return
		}

		ctx.JSON(200, gin.H{
			"success": true,
			"traceId": traceId,
		})
	}
}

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
			TraceId:     traceId,
			APILogs:     []*OperationLog{},
			DataLogs:    []*OperationLog{},
			StateLogs:   []*OperationLog{},
			ActionLogs:  []*OperationLog{},
			CustomLogs:  []*OperationLog{},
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
			TotalCount:  len(logs),
			APICount:    len(result.APILogs),
			DataCount:   len(result.DataLogs),
			StateCount:  len(result.StateLogs),
			ActionCount: len(result.ActionLogs),
		}

		ctx.JSON(200, result)
	}
}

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

		logs, err := service.QueryNestedByRecord(ctx.Request.Context(), tableName, recordId)
		if err != nil {
			ctx.JSON(500, gin.H{"error": err.Error()})
			return
		}

		ctx.JSON(200, gin.H{
			"list":     logs,
			"total":    len(logs),
			"page":     page,
			"pageSize": pageSize,
		})
	}
}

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

// handleQueryByBusinessCode 按业务编码查询
// GET /api/log/business?tableName=sales_order&businessCode=SO001
func handleQueryByBusinessCode(service *LogService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		tableName := ctx.Query("tableName")
		businessCode := ctx.Query("businessCode")

		if tableName == "" || businessCode == "" {
			ctx.JSON(400, gin.H{"error": "tableName and businessCode are required"})
			return
		}

		page, _ := strconv.Atoi(ctx.DefaultQuery("page", "1"))
		pageSize, _ := strconv.Atoi(ctx.DefaultQuery("pageSize", "20"))

		logs, total, err := service.QueryByBusinessCode(ctx.Request.Context(), tableName, businessCode, page, pageSize)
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