package persistence

import (
	"errors"

	"gorm.io/gorm"

	domainuser "zweb-server/internal/domain/user"
	"zweb-server/internal/infrastructure/persistence/model"
)

// UserRepository zws_user 的 GORM 实现。
type UserRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) *UserRepository { return &UserRepository{db: db} }

func (r *UserRepository) FindCredentialsByUsername(username string) (*domainuser.Credentials, error) {
	var m model.User
	err := r.db.Where("username = ?", username).First(&m).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &domainuser.Credentials{
		User: &domainuser.User{
			ID:         m.ID,
			Username:   m.Username,
			Nickname:   m.Nickname,
			Enabled:    m.Enabled,
			LastLogin:  m.LastLogin,
			CreateTime: m.CreateTime,
		},
		PasswordHash: m.Password,
	}, nil
}

func (r *UserRepository) TouchLastLogin(id int64, at string) error {
	return r.db.Model(&model.User{}).Where("id = ?", id).Update("last_login", at).Error
}

func (r *UserRepository) Count() (int64, error) {
	var n int64
	err := r.db.Model(&model.User{}).Count(&n).Error
	return n, err
}
