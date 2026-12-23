package auth

import (
	"crypto/rand"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestJWT(t *testing.T) {
	raw := rand.Text()
	hash, err := bcrypt.GenerateFromPassword([]byte(raw), bcrypt.MinCost)
	require.NoError(t, err)
	m, err := New("student", string(hash), rand.Text()+rand.Text(), time.Minute)
	require.NoError(t, err)
	_, err = m.Login(Credentials{"student", "wrong"})
	require.ErrorIs(t, err, ErrDenied)
	token, err := m.Login(Credentials{"student", raw})
	require.NoError(t, err)
	require.True(t, m.Valid("Bearer "+token.AccessToken))
	for _, h := range []string{"", "Bearer ", "Basic " + token.AccessToken, "Bearer " + token.AccessToken + "x"} {
		require.False(t, m.Valid(h))
	}
	claims := jwt.RegisteredClaims{Audience: jwt.ClaimStrings{audience}, Issuer: issuer, Subject: "student"}
	for _, exp := range []*jwt.NumericDate{nil, jwt.NewNumericDate(time.Now().Add(-time.Hour))} {
		claims.ExpiresAt = exp
		s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.key)
		require.NoError(t, err)
		require.False(t, m.Valid("Bearer "+s))
	}
	claims.ExpiresAt = jwt.NewNumericDate(time.Now().Add(time.Hour))
	wrong, err := jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString(m.key)
	require.NoError(t, err)
	require.False(t, m.Valid("Bearer "+wrong))
}

func TestRejectInvalidConfig(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte(rand.Text()), bcrypt.MinCost)
	require.NoError(t, err)
	_, err = New("user", "raw", rand.Text()+rand.Text(), time.Minute)
	require.Error(t, err)
	_, err = New("user", string(hash), "", time.Minute)
	require.Error(t, err)
	_, err = New("user", string(hash), rand.Text()+rand.Text(), time.Millisecond)
	require.Error(t, err)
}
