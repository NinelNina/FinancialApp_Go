package pg

import (
	"auth/internal/account"
	"context"
	"database/sql"
	"errors"
)

type Users struct{ DB *sql.DB }

func (u Users) Create(ctx context.Context, email, hash string) (string, error) {
	var id string
	err := u.DB.QueryRowContext(ctx, "INSERT INTO users(email,password_hash) VALUES ($1,$2) ON CONFLICT(email) DO NOTHING RETURNING id", email, hash).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", account.ErrExists
	}
	return id, err
}

func (u Users) Find(ctx context.Context, email string) (string, string, error) {
	var id, hash string
	err := u.DB.QueryRowContext(ctx, "SELECT id,password_hash FROM users WHERE email=$1", email).Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", account.ErrLogin
	}
	return id, hash, err
}
