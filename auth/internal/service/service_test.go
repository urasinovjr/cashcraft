package service

import (
	"auth/internal/domain"
	"context"
	"errors"
	"testing"
	"time"
)

type memUserRepo struct {
	users map[string]domain.User
}

func newMemUserRepo() *memUserRepo {
	return &memUserRepo{users: map[string]domain.User{}}
}

func (r *memUserRepo) Create(ctx context.Context, email, passwordHash string) (domain.User, error) {
	if _, exists := r.users[email]; exists {
		return domain.User{}, domain.ErrUserExists
	}
	u := domain.User{
		ID:           int64(len(r.users) + 1),
		Email:        email,
		PasswordHash: passwordHash,
	}
	r.users[email] = u
	return u, nil
}

func (r *memUserRepo) GetByEmail(ctx context.Context, email string) (domain.User, bool, error) {
	u, ok := r.users[email]
	return u, ok, nil
}

func TestAuthFlow(t *testing.T) {
	ctx := context.Background()
	svc := New(newMemUserRepo(), "test-secret", time.Hour)

	u, token, err := svc.Register(ctx, "student@example.com", "password123")
	if err != nil {
		t.Fatalf("регистрация не удалась: %v", err)
	}
	if u.ID == 0 || token == "" {
		t.Fatalf("ожидали id и токен, получили id=%d token=%q", u.ID, token)
	}

	_, _, err = svc.Register(ctx, "student@example.com", "password123")
	if !errors.Is(err, domain.ErrUserExists) {
		t.Errorf("ожидали ErrUserExists при повторе, получили: %v", err)
	}

	u2, token2, err := svc.Login(ctx, "student@example.com", "password123")
	if err != nil || u2.ID != u.ID || token2 == "" {
		t.Fatalf("логин не удался: %v", err)
	}

	_, _, err = svc.Login(ctx, "student@example.com", "wrongpass")
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Errorf("ожидали ErrInvalidCredentials, получили: %v", err)
	}

	uid, email, err := svc.ValidateToken(token2)
	if err != nil || uid != u.ID || email != "student@example.com" {
		t.Errorf("валидация токена не прошла: uid=%d email=%q err=%v", uid, email, err)
	}

	_, _, err = svc.ValidateToken("broken.token.value")
	if !errors.Is(err, domain.ErrInvalidToken) {
		t.Errorf("ожидали ErrInvalidToken для битого токена, получили: %v", err)
	}
}
