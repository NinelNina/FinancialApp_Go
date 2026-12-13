package api

import (
	"encoding/json"
	pb "gateway/auth/v1"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc/metadata"
)

func sessionHandler(client pb.AuthServiceClient, register bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			writeError(w, 400, "invalid credentials format")
			return
		}
		req := &pb.Credentials{Email: body.Email, Password: body.Password}
		call, code := client.Login, http.StatusOK
		if register {
			call, code = client.Register, http.StatusCreated
		}
		session, err := call(r.Context(), req)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, code, map[string]any{"token": session.Token, "expires_at": session.ExpiresAt})
	}
}

func authorize(key []byte, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fields := strings.Fields(r.Header.Get("Authorization"))
		if len(key) < 32 || len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
			writeError(w, 401, "bearer token required")
			return
		}
		claims := new(jwt.RegisteredClaims)
		_, err := jwt.ParseWithClaims(fields[1], claims, func(*jwt.Token) (any, error) { return key, nil },
			jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithIssuer("cashapp-auth"), jwt.WithAudience("cashapp"))
		if err != nil || claims.Subject == "" {
			writeError(w, 401, "invalid or expired token")
			return
		}
		ctx := metadata.AppendToOutgoingContext(r.Context(), "authorization", "Bearer "+fields[1])
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
