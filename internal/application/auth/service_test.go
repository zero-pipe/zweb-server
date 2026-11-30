package auth

import (
	"context"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"zweb-server/internal/domain/user"
	"zweb-server/internal/infrastructure/token"
)

type fakeRepo struct {
	cred     *user.Credentials
	touched  bool
}

func (f *fakeRepo) FindCredentialsByUsername(username string) (*user.Credentials, error) {
	if f.cred != nil && f.cred.User.Username == username {
		return f.cred, nil
	}
	return nil, nil
}
func (f *fakeRepo) TouchLastLogin(id int64, at string) error { f.touched = true; return nil }
func (f *fakeRepo) Count() (int64, error)                     { return 1, nil }

func newSvc(t *testing.T, pw string, enabled bool) (*Service, *fakeRepo) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	repo := &fakeRepo{cred: &user.Credentials{
		User:         &user.User{ID: 1, Username: "admin", Enabled: enabled},
		PasswordHash: string(hash),
	}}
	issuer := token.NewIssuer("test-secret")
	return NewService(repo, issuer, time.Hour), repo
}

func TestLoginSuccess(t *testing.T) {
	svc, repo := newSvc(t, "admin", true)
	res, err := svc.Login(context.Background(), "admin", "admin")
	if err != nil {
		t.Fatalf("期望登录成功，得到错误: %v", err)
	}
	if res.Token == "" {
		t.Fatal("token 不应为空")
	}
	if res.User.Username != "admin" {
		t.Fatalf("用户名不符: %s", res.User.Username)
	}
	if !repo.touched {
		t.Fatal("应回写最后登录时间")
	}
}

func TestLoginWrongPassword(t *testing.T) {
	svc, _ := newSvc(t, "admin", true)
	if _, err := svc.Login(context.Background(), "admin", "wrong"); err != ErrInvalidCredentials {
		t.Fatalf("期望 ErrInvalidCredentials，得到: %v", err)
	}
}

func TestLoginUnknownUser(t *testing.T) {
	svc, _ := newSvc(t, "admin", true)
	if _, err := svc.Login(context.Background(), "nobody", "admin"); err != ErrInvalidCredentials {
		t.Fatalf("期望 ErrInvalidCredentials，得到: %v", err)
	}
}

func TestLoginDisabled(t *testing.T) {
	svc, _ := newSvc(t, "admin", false)
	if _, err := svc.Login(context.Background(), "admin", "admin"); err != ErrUserDisabled {
		t.Fatalf("期望 ErrUserDisabled，得到: %v", err)
	}
}
