package auth

import (
	"context"
	"errors"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalid      = errors.New("invalid username or password")
	ErrTaken        = errors.New("username already registered")
	ErrUnauthorized = errors.New("authentication required")
)

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{3,48}$`)

type Users struct {
	DB *pgxpool.Pool
}

func (u Users) Register(ctx context.Context, name, password string) error {
	if !usernamePattern.MatchString(name) || len(password) < 8 || len(password) > 72 {
		return ErrInvalid
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tag, err := u.DB.Exec(ctx, `
        INSERT INTO editors (username, password_hash) VALUES ($1, $2)
        ON CONFLICT (username) DO NOTHING`, name, string(hash))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrTaken
	}
	return nil
}

func (u Users) Check(ctx context.Context, name, password string) (string, error) {
	if !usernamePattern.MatchString(name) || len(password) < 8 || len(password) > 72 {
		return "", ErrUnauthorized
	}
	var id, hash string
	err := u.DB.QueryRow(ctx, "SELECT id::text, password_hash FROM editors WHERE username = $1", name).Scan(&id, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrUnauthorized
	}
	if err != nil {
		return "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return "", ErrUnauthorized
	}
	return id, nil
}
