package main

import (
	pb "auth/auth/v1"
	"auth/internal/account"
	"auth/internal/grpcserver"
	"auth/internal/pg"
	"database/sql"
	"log"
	"net"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"google.golang.org/grpc"
)

func main() {
	key := []byte(os.Getenv("JWT_SECRET"))
	if len(key) < 32 {
		log.Fatal("JWT_SECRET requires at least 32 bytes")
	}
	ttl := time.Hour
	if raw := os.Getenv("JWT_TTL"); raw != "" {
		v, err := time.ParseDuration(raw)
		if err != nil || v < time.Second {
			log.Fatal("invalid JWT_TTL")
		}
		ttl = v
	}
	db, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(8)
	if err := db.Ping(); err != nil {
		log.Fatal(err)
	}
	listener, err := net.Listen("tcp", ":50052")
	if err != nil {
		log.Fatal(err)
	}
	server := grpc.NewServer(grpc.MaxRecvMsgSize(8192))
	pb.RegisterAuthServiceServer(server, &grpcserver.Server{Service: account.Service{Users: pg.Users{DB: db}, Key: key, TTL: ttl}})
	log.Print("Auth listening on :50052")
	if err := server.Serve(listener); err != nil {
		log.Fatal(err)
	}
}
