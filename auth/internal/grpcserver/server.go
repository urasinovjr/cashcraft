package grpcserver

import (
	authv1 "auth/auth/v1"
	"auth/internal/domain"
	"auth/internal/service"
	"context"
	"errors"
	"log"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	authv1.UnimplementedAuthServiceServer
	svc service.Service
}

func New(svc service.Service) *Server {
	return &Server{svc: svc}
}

func (s *Server) Register(ctx context.Context, req *authv1.RegisterRequest) (*authv1.AuthResponse, error) {
	err := domain.ValidateCredentials(req.GetEmail(), req.GetPassword())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	u, token, err := s.svc.Register(ctx, req.GetEmail(), req.GetPassword())
	if errors.Is(err, domain.ErrUserExists) {
		return nil, status.Error(codes.AlreadyExists, err.Error())
	}
	if err != nil {
		log.Println("ошибка при регистрации:", err)
		return nil, status.Error(codes.Internal, "внутренняя ошибка сервера")
	}

	return &authv1.AuthResponse{
		UserId: u.ID,
		Email:  u.Email,
		Token:  token,
	}, nil
}

func (s *Server) Login(ctx context.Context, req *authv1.LoginRequest) (*authv1.AuthResponse, error) {
	u, token, err := s.svc.Login(ctx, req.GetEmail(), req.GetPassword())
	if errors.Is(err, domain.ErrInvalidCredentials) {
		return nil, status.Error(codes.Unauthenticated, err.Error())
	}
	if err != nil {
		log.Println("ошибка при входе:", err)
		return nil, status.Error(codes.Internal, "внутренняя ошибка сервера")
	}

	return &authv1.AuthResponse{
		UserId: u.ID,
		Email:  u.Email,
		Token:  token,
	}, nil
}

func (s *Server) ValidateToken(ctx context.Context, req *authv1.ValidateTokenRequest) (*authv1.ValidateTokenResponse, error) {
	uid, email, err := s.svc.ValidateToken(req.GetToken())
	if err != nil {
		return &authv1.ValidateTokenResponse{Valid: false}, nil
	}
	return &authv1.ValidateTokenResponse{
		Valid:  true,
		UserId: uid,
		Email:  email,
	}, nil
}
