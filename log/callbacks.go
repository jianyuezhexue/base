package log

import (
	"context"
	"fmt"
	"reflect"

	"gorm.io/gorm"
)

// changeData 数据变更存储（用于 Before/After 回调之间传递数据）
type changeData struct {
	TableName string
	RecordId  uint64
	RecordIds []uint64
	OldValue  any
	OldValues any
}

// ctxKey 上下文 key 类型
type ctxKey string

const changeDataKey ctxKey = "changeData"

// RegisterGormCallbacks 注册 GORM 回调
// 在业务 db 上注册回调，自动记录数据变更日志
func RegisterGormCallbacks(db *gorm.DB) {
	callback := db.Callback()

	// Create 回调 - 创建后记录
	callback.Create().After("gorm:create").Register("log:after_create", afterCreateCallback)

	// Update 回调 - 更新前查询旧数据，更新后记录
	callback.Update().Before("gorm:update").Register("log:before_update", beforeUpdateCallback)
	callback.Update().After("gorm:update").Register("log:after_update", afterUpdateCallback)

	// Delete 回调 - 删除前查询旧数据，删除后记录
	callback.Delete().Before("gorm:delete").Register("log:before_delete", beforeDeleteCallback)
	callback.Delete().After("gorm:delete").Register("log:after_delete", afterDeleteCallback)
}

// UnregisterGormCallbacks 注销 GORM 回调
func UnregisterGormCallbacks(db *gorm.DB) {
	callback := db.Callback()

	callback.Create().Remove("log:after_create")
	callback.Update().Remove("log:before_update")
	callback.Update().Remove("log:after_update")
	callback.Delete().Remove("log:before_delete")
	callback.Delete().Remove("log:after_delete")
}

// ==================== Create 回调 ====================

// afterCreateCallback Create 后回调
func afterCreateCallback(db *gorm.DB) {
	if db.Statement.Context == nil {
		return
	}

	logSvc := getLogServiceFromDB(db)
	if logSvc == nil {
		return
	}

	// 跳过日志表本身的操作
	tableName := db.Statement.Table
	if tableName == "operation_logs" {
		return
	}

	// 获取创建的数据
	recordId := getRecordIdFromModel(db.Statement.Model)
	if recordId == 0 {
		// 尝试从 Statement.ReflectValue 获取
		recordId = getRecordIdFromReflectValue(db.Statement.ReflectValue)
	}

	// 获取新数据
	newData := getModelData(db)

	// 记录日志
	logSvc.RecordData(db.Statement.Context, tableName, recordId, "",
		"create", "新增", nil, newData)
}

// ==================== Update 回调 ====================

// beforeUpdateCallback Update 前回调 - 查询旧数据
func beforeUpdateCallback(db *gorm.DB) {
	if db.Statement.Context == nil {
		return
	}

	logSvc := getLogServiceFromDB(db)
	if logSvc == nil {
		return
	}

	// 跳过日志表
	tableName := db.Statement.Table
	if tableName == "operation_logs" {
		return
	}

	// 从 WHERE 条件获取记录ID
	recordId := getRecordIdFromClauses(db)
	if recordId == 0 {
		return
	}

	// 查询旧数据
	oldData, err := queryOldData(db, tableName, recordId)
	if err != nil {
		return
	}

	// 保存到 context
	changeData := &changeData{
		TableName: tableName,
		RecordId:  recordId,
		OldValue:  oldData,
	}
	db.Statement.Context = context.WithValue(db.Statement.Context, changeDataKey, changeData)
}

// afterUpdateCallback Update 后回调 - 记录日志
func afterUpdateCallback(db *gorm.DB) {
	if db.Statement.Context == nil {
		return
	}

	logSvc := getLogServiceFromDB(db)
	if logSvc == nil {
		return
	}

	// 获取保存的旧数据
	changeData, ok := db.Statement.Context.Value(changeDataKey).(*changeData)
	if !ok || changeData == nil {
		return
	}

	// 查询新数据
	newData, err := queryOldData(db, changeData.TableName, changeData.RecordId)
	if err != nil {
		return
	}

	// 记录日志
	logSvc.RecordData(db.Statement.Context, changeData.TableName, changeData.RecordId, "",
		"update", "更新", changeData.OldValue, newData)
}

// ==================== Delete 回调 ====================

// beforeDeleteCallback Delete 前回调 - 查询旧数据
func beforeDeleteCallback(db *gorm.DB) {
	if db.Statement.Context == nil {
		return
	}

	logSvc := getLogServiceFromDB(db)
	if logSvc == nil {
		return
	}

	// 跳过日志表
	tableName := db.Statement.Table
	if tableName == "operation_logs" {
		return
	}

	// 从 WHERE 条件获取记录ID列表
	recordIds := getRecordIdsFromClauses(db)
	if len(recordIds) == 0 {
		return
	}

	// 查询将要删除的数据
	oldDataList, err := queryOldDataList(db, tableName, recordIds)
	if err != nil {
		return
	}

	// 保存到 context
	changeData := &changeData{
		TableName: tableName,
		RecordIds: recordIds,
		OldValues: oldDataList,
	}
	db.Statement.Context = context.WithValue(db.Statement.Context, changeDataKey, changeData)
}

// afterDeleteCallback Delete 后回调 - 记录日志
func afterDeleteCallback(db *gorm.DB) {
	if db.Statement.Context == nil {
		return
	}

	logSvc := getLogServiceFromDB(db)
	if logSvc == nil {
		return
	}

	// 获取保存的旧数据
	changeData, ok := db.Statement.Context.Value(changeDataKey).(*changeData)
	if !ok || changeData == nil {
		return
	}

	// 记录删除日志
	logSvc.RecordData(db.Statement.Context, changeData.TableName, 0, "",
		"delete", "删除", changeData.OldValues, nil)
}

// ==================== 辅助函数 ====================

// getLogServiceFromDB 从 GORM context 获取日志服务
func getLogServiceFromDB(db *gorm.DB) *LogService {
	if db.Statement.Context == nil {
		return nil
	}
	logSvc, _ := db.Statement.Context.Value("logService").(*LogService)
	return logSvc
}

// getRecordIdFromModel 从模型获取记录ID
func getRecordIdFromModel(model any) uint64 {
	if model == nil {
		return 0
	}

	// 使用反射获取 ID 字段
	val := reflect.ValueOf(model)
	if val.Kind() == reflect.Ptr {
		val = val.Elem()
	}

	idField := val.FieldByName("Id")
	if !idField.IsValid() {
		idField = val.FieldByName("ID")
	}
	if !idField.IsValid() {
		return 0
	}

	return uint64(idField.Uint())
}

// getRecordIdFromReflectValue 从 ReflectValue 获取记录ID
func getRecordIdFromReflectValue(val reflect.Value) uint64 {
	if val.Kind() == reflect.Ptr {
		val = val.Elem()
	}

	idField := val.FieldByName("Id")
	if !idField.IsValid() {
		idField = val.FieldByName("ID")
	}
	if !idField.IsValid() {
		return 0
	}

	return uint64(idField.Uint())
}

// getRecordIdFromClauses 从 WHERE 条件获取记录ID
func getRecordIdFromClauses(db *gorm.DB) uint64 {
	// 简化实现：从 Statement.Dest 获取 ID
	// 实际项目中可能需要解析 WHERE 条件
	if db.Statement.Dest != nil {
		return getRecordIdFromModel(db.Statement.Dest)
	}

	// 尝试从 ReflectValue 获取
	if db.Statement.ReflectValue.IsValid() {
		return getRecordIdFromReflectValue(db.Statement.ReflectValue)
	}

	return 0
}

// getRecordIdsFromClauses 从 WHERE 条件获取记录ID列表
func getRecordIdsFromClauses(db *gorm.DB) []uint64 {
	// 简化实现，返回空
	// 实际需要解析 WHERE id IN (?) 形式的条件
	return nil
}

// queryOldData 查询旧数据
func queryOldData(db *gorm.DB, tableName string, recordId uint64) (any, error) {
	if recordId == 0 {
		return nil, fmt.Errorf("recordId is 0")
	}

	// 创建新会话查询，避免影响当前操作
	newDB := db.Session(&gorm.Session{NewDB: true, Initialized: true})

	// 使用 map 存储结果
	var result map[string]any
	err := newDB.Table(tableName).Where("id = ?", recordId).First(&result).Error
	if err != nil {
		return nil, err
	}

	return result, nil
}

// queryOldDataList 查询多条旧数据
func queryOldDataList(db *gorm.DB, tableName string, recordIds []uint64) (any, error) {
	if len(recordIds) == 0 {
		return nil, fmt.Errorf("recordIds is empty")
	}

	newDB := db.Session(&gorm.Session{NewDB: true, Initialized: true})

	var result []map[string]any
	err := newDB.Table(tableName).Where("id IN ?", recordIds).Find(&result).Error
	if err != nil {
		return nil, err
	}

	return result, nil
}

// getModelData 获取模型数据
func getModelData(db *gorm.DB) any {
	if db.Statement.Model != nil {
		return db.Statement.Model
	}
	if db.Statement.Dest != nil {
		return db.Statement.Dest
	}
	return nil
}