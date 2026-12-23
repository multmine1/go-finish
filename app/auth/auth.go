package auth

import (
	"errors"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

const issuer = "orders-api"
const audience = "orders-clients"

type Manager struct {
	login     string
	hash, key []byte
	ttl       time.Duration
}

type Credentials struct {
	Login    string `json:"login" example:"student" validate:"required"`
	Password string `json:"password" validate:"required"`
}

type Token struct {
	AccessToken string `json:"access_token"`
	Type        string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
}

var ErrDenied = errors.New("invalid credentials")

func New(login, hash, secret string, ttl time.Duration) (*Manager, error) {
	if _, err := bcrypt.Cost([]byte(hash)); err != nil {
		return nil, errors.New("invalid AUTH_PASSWORD_HASH")
	}
	if login == "" || len(secret) < 32 || ttl < time.Second {
		return nil, errors.New("check AUTH_LOGIN, JWT_SECRET (32+ bytes) and JWT_TTL")
	}
	return &Manager{login, []byte(hash), []byte(secret), ttl}, nil
}

func (m *Manager) Login(in Credentials) (Token, error) {
	if len(in.Password) > 72 || bcrypt.CompareHashAndPassword(m.hash, []byte(in.Password)) != nil || in.Login != m.login {
		return Token{}, ErrDenied
	}
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Issuer:    issuer,
		Subject:   m.login,
		Audience:  jwt.ClaimStrings{audience},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(m.ttl)),
	}
	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.key)
	if err != nil {
		return Token{}, err
	}
	return Token{raw, "Bearer", int64(m.ttl / time.Second)}, nil
}

func (m *Manager) Valid(header string) bool {
	fields := strings.Fields(header)
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return false
	}
	claims := &jwt.RegisteredClaims{}
	token, err := jwt.ParseWithClaims(fields[1], claims, func(*jwt.Token) (any, error) { return m.key, nil },
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer(issuer),
		jwt.WithAudience(audience),
		jwt.WithSubject(m.login),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
	)
	return err == nil && token.Valid
}
