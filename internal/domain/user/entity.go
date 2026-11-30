package user

import "golang.org/x/crypto/bcrypt"

// User 领域实体（不含密码哈希等内部细节以外的东西，保持纯）。
// 密码仅在仓储层内部使用，不向上暴露。
type User struct {
	ID         int64  `json:"id"`
	Username   string `json:"username"`
	Nickname   string `json:"nickname"`
	Enabled    bool   `json:"enabled"`
	LastLogin  string `json:"lastLogin"`
	CreateTime string `json:"createTime"`
}

// Credentials 仓储层返回的登录凭据（含哈希，仅供认证服务校验）。
type Credentials struct {
	User         *User
	PasswordHash string
}

// VerifyPassword 校验明文密码与 bcrypt 哈希是否匹配（领域内纯逻辑，供应用层复用）。
func VerifyPassword(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// Repository 用户仓储接口（application 层只依赖此接口）。
type Repository interface {
	// FindCredentialsByUsername 按登录名取用户与密码哈希；不存在返回 (nil, nil)。
	FindCredentialsByUsername(username string) (*Credentials, error)
	// TouchLastLogin 更新最后登录时间。
	TouchLastLogin(id int64, at string) error
	// Count 返回用户总数（用于首次启动自检/种子）。
	Count() (int64, error)
}
