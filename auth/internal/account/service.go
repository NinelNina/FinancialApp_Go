package account

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalid = errors.New("use a valid email and a password of 8 to 72 bytes")
	ErrExists  = errors.New("email already registered")
	ErrLogin   = errors.New("invalid email or password")
)

type Users interface {
	Create(context.Context, string, string) (string, error)
	Find(context.Context, string) (string, string, error)
}

type Service struct {
	Users Users
	Key   []byte
	TTL   time.Duration
}

type Session struct {
	Token     string
	ExpiresAt int64
}

func (s Service) Register(ctx context.Context, email, password string) (Session, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 || len(password) < 8 || len(password) > 72 || strings.TrimSpace(password) == "" {
		return Session{}, ErrInvalid
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return Session{}, err
	}
	id, err := s.Users.Create(ctx, email, string(hash))
	if err != nil {
		return Session{}, err
	}
	return s.issue(id)
}

func (s Service) Login(ctx context.Context, email, password string) (Session, error) {
	id, hash, err := s.Users.Find(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		return Session{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return Session{}, ErrLogin
	}
	return s.issue(id)
}

func (s Service) issue(id string) (Session, error) {
	now := time.Now()
	exp := now.Add(s.TTL)
	claims := jwt.RegisteredClaims{Subject: id, Issuer: "cashapp-auth", Audience: jwt.ClaimStrings{"cashapp"}, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(exp)}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.Key)
	return Session{Token: token, ExpiresAt: exp.Unix()}, err
}
