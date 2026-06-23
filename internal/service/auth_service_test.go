package service

import (
	"context"
	"testing"
	"time"

	"taskservice/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newAuthService() (*AuthService, *mockUserRepo) {
	users := newMockUserRepo()
	tm := NewTokenManager("test-secret", time.Hour)
	return NewAuthService(users, tm), users
}

func TestRegister_Success(t *testing.T) {
	svc, _ := newAuthService()
	u, err := svc.Register(context.Background(), "Alice@Example.com", "secret123", "Alice")
	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", u.Email) // нормализация в lowercase
	assert.NotEmpty(t, u.PasswordHash)
	assert.NotEqual(t, "secret123", u.PasswordHash) // хеш, не plaintext
}

func TestRegister_Validation(t *testing.T) {
	svc, _ := newAuthService()
	cases := []struct{ email, pass, name string }{
		{"", "secret123", "A"},
		{"no-at-sign", "secret123", "A"},
		{"a@b.com", "short", "A"},
		{"a@b.com", "secret123", ""},
	}
	for _, c := range cases {
		_, err := svc.Register(context.Background(), c.email, c.pass, c.name)
		assert.ErrorIs(t, err, domain.ErrInvalidInput)
	}
}

func TestRegister_Duplicate(t *testing.T) {
	svc, _ := newAuthService()
	_, err := svc.Register(context.Background(), "a@b.com", "secret123", "A")
	require.NoError(t, err)
	_, err = svc.Register(context.Background(), "a@b.com", "secret123", "A")
	assert.ErrorIs(t, err, domain.ErrAlreadyExists)
}

func TestLogin_Success(t *testing.T) {
	svc, _ := newAuthService()
	_, err := svc.Register(context.Background(), "a@b.com", "secret123", "A")
	require.NoError(t, err)

	token, user, err := svc.Login(context.Background(), "a@b.com", "secret123")
	require.NoError(t, err)
	assert.NotEmpty(t, token)
	assert.Equal(t, "a@b.com", user.Email)

	// токен валиден и содержит uid
	claims, err := svc.tm.Parse(token)
	require.NoError(t, err)
	assert.Equal(t, user.ID, claims.UserID)
}

func TestLogin_WrongPassword(t *testing.T) {
	svc, _ := newAuthService()
	_, err := svc.Register(context.Background(), "a@b.com", "secret123", "A")
	require.NoError(t, err)

	_, _, err = svc.Login(context.Background(), "a@b.com", "wrongpass")
	assert.ErrorIs(t, err, domain.ErrUnauthorized)
}

func TestLogin_NoUser(t *testing.T) {
	svc, _ := newAuthService()
	_, _, err := svc.Login(context.Background(), "ghost@b.com", "secret123")
	assert.ErrorIs(t, err, domain.ErrUnauthorized)
}

func TestToken_Expired(t *testing.T) {
	tm := NewTokenManager("s", time.Hour)
	past := time.Now().Add(-2 * time.Hour)
	token, err := tm.Generate(1, "a@b.com", past)
	require.NoError(t, err)
	_, err = tm.Parse(token)
	assert.Error(t, err) // истёкший токен отклоняется
}
