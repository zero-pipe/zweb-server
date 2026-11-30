package persistence

import (
	"fmt"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"zweb-server/internal/config"
)

// Open 打开数据库连接。表结构由 sql/init_zws_mysql.sql 管理（SSOT），
// 业务代码不做 CREATE/ALTER TABLE，故此处不 AutoMigrate。
func Open(cfg config.MySQLConfig) (*gorm.DB, error) {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=%s&parseTime=True&loc=Local",
		cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.Database, cfg.Charset)
	return gorm.Open(mysql.Open(dsn), &gorm.Config{})
}
