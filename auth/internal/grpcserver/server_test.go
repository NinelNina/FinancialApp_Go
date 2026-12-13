package grpcserver

import (
	"auth/internal/account"
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestSessionResponse(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code codes.Code
	}{
		{nil, codes.OK}, {account.ErrExists, codes.AlreadyExists}, {account.ErrInvalid, codes.InvalidArgument},
		{account.ErrLogin, codes.Unauthenticated}, {context.Canceled, codes.Canceled},
		{context.DeadlineExceeded, codes.DeadlineExceeded}, {errors.New("private database error"), codes.Internal},
	} {
		t.Run(tc.code.String(), func(t *testing.T) {
			session, err := response(account.Session{Token: "test", ExpiresAt: 123}, tc.err)
			if status.Code(err) != tc.code {
				t.Fatal(err)
			}
			if err == nil && (session.GetToken() != "test" || session.GetExpiresAt() != 123) {
				t.Fatal(session)
			}
			if err != nil && session != nil {
				t.Fatal("session returned on failure")
			}
			if tc.code == codes.Internal && status.Convert(err).Message() != "internal server error" {
				t.Fatal(err)
			}
		})
	}
}
