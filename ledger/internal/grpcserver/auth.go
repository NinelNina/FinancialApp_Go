package grpcserver

import (
	"context"
	"ledger/domain"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func Authorize(key []byte) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		headers := metadata.ValueFromIncomingContext(ctx, "authorization")
		if len(headers) != 1 || !strings.HasPrefix(headers[0], "Bearer ") {
			return nil, status.Error(codes.Unauthenticated, "missing token")
		}
		claims := new(jwt.RegisteredClaims)
		_, err := jwt.ParseWithClaims(strings.TrimPrefix(headers[0], "Bearer "), claims, func(*jwt.Token) (any, error) { return key, nil },
			jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithIssuer("cashapp-auth"), jwt.WithAudience("cashapp"))
		if err != nil || claims.Subject == "" {
			return nil, status.Error(codes.Unauthenticated, "invalid or expired token")
		}
		return next(domain.WithUser(ctx, claims.Subject), req)
	}
}
