package log

import (
	"context"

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
		Where("table = ? AND record_id = ?", tableName, recordId).
		Count(&total)

	var logs []*OperationLog
	offset := (page - 1) * pageSize
	err := s.db.Table(s.config.TableName).
		Where("table = ? AND record_id = ?", tableName, recordId).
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
		Where("table = ? AND business_code = ?", tableName, businessCode).
		Count(&total)

	var logs []*OperationLog
	offset := (page - 1) * pageSize
	err := s.db.Table(s.config.TableName).
		Where("table = ? AND business_code = ?", tableName, businessCode).
		Order("id desc").
		Offset(offset).Limit(pageSize).
		Find(&logs).Error

	return logs, total, err
}

// QueryNestedByRecord 查询嵌套日志（自动组装子日志）
func (s *LogService) QueryNestedByRecord(ctx context.Context, tableName string, recordId uint64) ([]*OperationLog, error) {
	if s == nil {
		return nil, nil
	}

	// 1. 查询主日志
	var mainLogs []*OperationLog
	err := s.db.Table(s.config.TableName).
		Where("table = ? AND record_id = ? AND parent_log_id = 0", tableName, recordId).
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

// QueryByPage 查询页面操作日志
func (s *LogService) QueryByPage(ctx context.Context, page string, page_2, pageSize int) ([]*OperationLog, int64, error) {
	if s == nil {
		return nil, 0, nil
	}

	var total int64
	s.db.Table(s.config.TableName).
		Where("page = ?", page).
		Count(&total)

	var logs []*OperationLog
	offset := (page_2 - 1) * pageSize
	err := s.db.Table(s.config.TableName).
		Where("page = ?", page).
		Order("id desc").
		Offset(offset).Limit(pageSize).
		Find(&logs).Error

	return logs, total, err
}

// DeleteOldLogs 删除过期日志（供外部调用）
func (s *LogService) DeleteOldLogs(ctx context.Context, retainDays int) (int64, error) {
	if s == nil {
		return 0, nil
	}

	if retainDays <= 0 {
		retainDays = s.config.RetainDays
	}
	if retainDays <= 0 {
		return 0, nil
	}

	// 计算过期时间点
	expireTime := s.db.NowFunc().AddDate(0, 0, -retainDays)

	// 删除过期日志
	result := s.db.Table(s.config.TableName).
		Where("created_at < ?", expireTime).
		Delete(nil)

	return result.RowsAffected, result.Error
}

// GetDB 获取数据库连接（供外部使用）
func (s *LogService) GetDB() *gorm.DB {
	if s == nil {
		return nil
	}
	return s.db
}

// GetTableName 获取表名
func (s *LogService) GetTableName() string {
	if s == nil {
		return ""
	}
	return s.config.TableName
}