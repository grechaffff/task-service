package service

import (
	"context"
	"strings"
	"time"

	"taskservice/internal/domain"

	"golang.org/x/crypto/bcrypt"
)

type userRepo interface {
	Create(ctx context.Context, u *domain.User) (int64, error)
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
	GetByID(ctx context.Context, id int64) (*domain.User, error)
}

// clock абстрагирует время для детерминированных тестов.
type clock func() time.Time

type AuthService struct {
	users userRepo
	tm    *TokenManager
	now   clock
}

func NewAuthService(users userRepo, tm *TokenManager) *AuthService {
	return &AuthService{users: users, tm: tm, now: time.Now}
}

// Register создаёт пользователя с захешированным паролем.
func (s *AuthService) Register(ctx context.Context, email, password, name string) (*domain.User, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" || !strings.Contains(email, "@") {
		return nil, domain.ErrInvalidInput
	}
	if len(password) < 6 {
		return nil, domain.ErrInvalidInput
	}
	if strings.TrimSpace(name) == "" {
		return nil, domain.ErrInvalidInput
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	u := &domain.User{Email: email, PasswordHash: string(hash), Name: name}
	id, err := s.users.Create(ctx, u)
	if err != nil {
		return nil, err
	}
	// Перечитываем, чтобы вернуть заполненный created_at из БД.
	created, err := s.users.GetByID(ctx, id)
	if err != nil {
		u.ID = id
		return u, nil
	}
	return created, nil
}

// Login проверяет пароль и возвращает JWT.
func (s *AuthService) Login(ctx context.Context, email, password string) (string, *domain.User, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	u, err := s.users.GetByEmail(ctx, email)
	if err != nil {
		if err == domain.ErrNotFound {
			return "", nil, domain.ErrUnauthorized
		}
		return "", nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return "", nil, domain.ErrUnauthorized
	}
	token, err := s.tm.Generate(u.ID, u.Email, s.now())
	if err != nil {
		return "", nil, err
	}
	return token, u, nil
}
