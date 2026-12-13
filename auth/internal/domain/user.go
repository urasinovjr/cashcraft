package domain

import (
	"context"
	"errors"
	"strings"
)

var (
	ErrUserExists         = errors.New("пользователь с таким email уже существует")
	ErrInvalidCredentials = errors.New("неверный email или пароль")
	ErrInvalidToken       = errors.New("недействительный токен")
)

type User struct {
	ID           int64
	Email        string
	PasswordHash string
}

func ValidateCredentials(email, password string) error {
	email = strings.TrimSpace(email)
	if email == "" || !strings.Contains(email, "@") {
		return errors.New("укажите корректный email")
	}
	if len(password) < 6 {
		return errors.New("пароль должен быть не короче 6 символов")
	}
	return nil
}

type UserRepository interface {
	Create(ctx context.Context, email, passwordHash string) (User, error)
	GetByEmail(ctx context.Context, email string) (User, bool, error)
}
