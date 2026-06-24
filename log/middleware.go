package log

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Middleware 一行代码启用日志中间件
// logDb: 日志数据库连接，nil 则不启用日志功能
// opts: 可选配置项
//
// 使用方式：
//
//	r.Use(log.Middleware(logDb))
//
// 会自动：
//  1. 创建日志服务
//  2. 注入 TraceId 到 Context
//  3. 将日志服务注入到 Context
//  4. 如果传入 db 参数，自动注册 GORM 回调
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
				} else {
					reqBody = string(bodyBytes)
				}
			}
		}

		// 5. 包装响应写入器
		writer := &responseWriter{
			ResponseWriter: ctx.Writer,
			body:           &bytes.Buffer{},
		}
		ctx.Writer = writer

		// 6. 将日志信息注入到 Request Context（供 GORM 回调使用）
		userId, _ := ctx.Get("currUserId")
		userName, _ := ctx.Get("currUserName")
		dbCtx := context.WithValue(ctx.Request.Context(), "logService", service)
		dbCtx = context.WithValue(dbCtx, "traceId", traceId)
		dbCtx = context.WithValue(dbCtx, "currUserId", userId)
		dbCtx = context.WithValue(dbCtx, "currUserName", userName)
		ctx.Request = ctx.Request.WithContext(dbCtx)

		// 7. 执行请求
		ctx.Next()

		// 8. 记录 API 日志
		if service.config.ApiLogEnabled {
			duration := time.Since(startTime)

			var respBody any
			if len(writer.body.Bytes()) > 0 {
				var m map[string]any
				if err := json.Unmarshal(writer.body.Bytes(), &m); err == nil {
					respBody = m
				} else {
					respBody = writer.body.String()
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

// MiddlewareWithDB 一行代码启用日志中间件，同时注册 GORM 回调
// logDb: 日志数据库连接，nil 则不启用日志功能
// bizDb: 业务数据库连接，用于注册 GORM 回调
// opts: 可选配置项
//
// 使用方式：
//
//	r.Use(log.MiddlewareWithDB(logDb, bizDb))
//
// 会自动：
//  1. 创建日志服务
//  2. 注入 TraceId 到 Context
//  3. 将日志服务注入到 Context
//  4. 注册 GORM 回调（自动记录 Create/Update/Delete 操作）
func MiddlewareWithDB(logDb *gorm.DB, bizDb *gorm.DB, opts ...Option) gin.HandlerFunc {
	// 注册 GORM 回调
	if bizDb != nil && logDb != nil {
		RegisterGormCallbacks(bizDb)
	}

	// 返回普通中间件
	return Middleware(logDb, opts...)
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