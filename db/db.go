package db

import (
	"database/sql"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// InitDbWithDialector 使用调用方传入的 dialector 初始化数据库连接,支持 MySQL/PostgreSQL/SQLite 等。
func InitDbWithDialector(dialector gorm.Dialector, opts ...gorm.Option) *gorm.DB {
	db, err := gorm.Open(dialector, opts...)
	if err != nil {
		panic(err)
	}
	return db
}

// InitDb 默认 MySQL 连接(保留原有行为),内部转调 InitDbWithDialector。
func InitDb() *gorm.DB {
	dataSourceName := "root:root@tcp(localhost:3306)/admin?charset=utf8mb4&parseTime=True&loc=Local&timeout=1000ms"
	sqlDB, err := sql.Open("mysql", dataSourceName)
	if err != nil {
		panic("数据库连接失败:" + err.Error())
	}
	sqlDB.SetMaxIdleConns(100)
	sqlDB.SetMaxOpenConns(100)
	sqlDB.SetConnMaxLifetime(time.Second * 28800) // SHOW VARIABLES LIKE '%timeout%';

	// 生成gorm连接
	return InitDbWithDialector(
		mysql.New(mysql.Config{Conn: sqlDB}),
		&gorm.Config{NamingStrategy: schema.NamingStrategy{SingularTable: true}},
	)
}
