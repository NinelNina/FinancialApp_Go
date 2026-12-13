package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestJWT(t *testing.T) {
	key := make([]byte, 32)
	sign := func(ttl time.Duration, secret []byte) string {
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{Issuer: "cashapp-auth", Subject: "user", Audience: jwt.ClaimStrings{"cashapp"}, ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl))}).SignedString(secret)
		if err != nil {
			t.Fatal(err)
		}
		return "Bearer " + token
	}
	router := NewRouter(newFakeService(), nil, key, time.Second)
	for _, tc := range []struct {
		header string
		want   int
	}{
		{"", 401}, {"Bearer invalid", 401}, {sign(-time.Hour, key), 401}, {sign(time.Hour, []byte("wrong")), 401}, {sign(time.Hour, key), 200},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/budgets", nil)
		req.Header.Set("Authorization", tc.header)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%d instead of %d", rec.Code, tc.want)
		}
	}
}
