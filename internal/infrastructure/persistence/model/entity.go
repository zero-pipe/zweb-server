package model

// User 用户（对应表 zws_user）。时间字段按契约存 VARCHAR(50)。
type User struct {
	ID         int64  `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Username   string `gorm:"column:username;size:64;uniqueIndex:uk_user_username" json:"username"`
	Password   string `gorm:"column:password;size:100" json:"-"`
	Nickname   string `gorm:"column:nickname;size:64" json:"nickname"`
	Enabled    bool   `gorm:"column:enabled" json:"enabled"`
	LastLogin  string `gorm:"column:last_login;size:50" json:"lastLogin"`
	CreateTime string `gorm:"column:create_time;size:50" json:"createTime"`
	UpdateTime string `gorm:"column:update_time;size:50" json:"updateTime"`
}

func (User) TableName() string { return "zws_user" }
