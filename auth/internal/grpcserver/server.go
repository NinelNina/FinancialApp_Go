package grpcserver

import (
	pb "auth/auth/v1"
	"auth/internal/account"
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	pb.UnimplementedAuthServiceServer
	Service account.Service
}

func (s *Server) Register(ctx context.Context, r *pb.Credentials) (*pb.Session, error) {
	return response(s.Service.Register(ctx, r.Email, r.Password))
}

func (s *Server) Login(ctx context.Context, r *pb.Credentials) (*pb.Session, error) {
	return response(s.Service.Login(ctx, r.Email, r.Password))
}

func response(session account.Session, err error) (*pb.Session, error) {
	switch {
	case err == nil:
		return &pb.Session{Token: session.Token, ExpiresAt: session.ExpiresAt}, nil
	case errors.Is(err, account.ErrInvalid):
		return nil, status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, account.ErrExists):
		return nil, status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, account.ErrLogin):
		return nil, status.Error(codes.Unauthenticated, err.Error())
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return nil, status.FromContextError(err).Err()
	default:
		return nil, status.Error(codes.Internal, "internal server error")
	}
}
