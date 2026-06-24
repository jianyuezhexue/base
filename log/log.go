package log

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// LogService 日志服务
type LogService struct {
	config   Config
	db       *gorm.DB
	buffer   chan *OperationLog
	stop     chan struct{}
	masker   *SensitiveMasker
	initOnce sync.Once
}

// 全局日志服务实例
var globalService *LogService
var globalMutex sync.RWMutex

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
	globalMutex.Lock()
	globalService = service
	globalMutex.Unlock()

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
	changedFields := s.computeChangedFieldsWithNames(oldValue, newValue)

	log := &OperationLog{
		TraceId:        traceId,
		LogType:        LogTypeDATA,
		LogTypeName:    operatorTypeName,
		Table:          tableName,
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
			Table:          parent.TableName,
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
				Table:          child.TableName,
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

	// 检查修改和新增的字段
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

// runCleanupScheduler 定时清理任务调度器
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

// Stop 停止服务
func (s *LogService) Stop() {
	if s != nil && s.stop != nil {
		close(s.stop)
	}
}

// GetService 获取全局服务实例
func GetService() *LogService {
	globalMutex.RLock()
	defer globalMutex.RUnlock()
	return globalService
}