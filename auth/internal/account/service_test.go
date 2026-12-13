package account

import (
	"context"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type memoryUsers struct{ email, hash string }

func (u *memoryUsers) Create(_ context.Context, email, hash string) (string, error) {
	if email == u.email {
		return "", ErrExists
	}
	u.email, u.hash = email, hash
	return "user", nil
}
func (u *memoryUsers) Find(_ context.Context, email string) (string, string, error) {
	if email != u.email {
		return "", "", ErrLogin
	}
	return "user", u.hash, nil
}

func TestSession(t *testing.T) {
	ctx := context.Background()
	u := new(memoryUsers)
	svc := Service{Users: u, Key: make([]byte, 32), TTL: time.Hour}
	if _, err := svc.Register(ctx, "bad", "short"); err != ErrInvalid {
		t.Fatal(err)
	}
	if _, err := svc.Register(ctx, "Test@example.org", "test password"); err != nil {
		t.Fatal(err)
	}
	if u.hash == "test password" {
		t.Fatal("unhashed password")
	}
	if _, err := svc.Register(ctx, "test@example.org", "test password"); err != ErrExists {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, u.email, "wrong"); err != ErrLogin {
		t.Fatal(err)
	}
	session, err := svc.Login(ctx, u.email, "test password")
	if err != nil {
		t.Fatal(err)
	}
	claims := new(jwt.RegisteredClaims)
	_, err = jwt.ParseWithClaims(session.Token, claims, func(*jwt.Token) (any, error) { return svc.Key, nil }, jwt.WithExpirationRequired(), jwt.WithIssuer("cashapp-auth"), jwt.WithAudience("cashapp"))
	if err != nil || claims.Subject != "user" {
		t.Fatal(err)
	}
}
