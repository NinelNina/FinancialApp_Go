package main

import (
	"context"
	auth "gateway/auth/v1"
	"gateway/internal/api"
	pb "gateway/ledger/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	key := []byte(os.Getenv("JWT_SECRET"))
	if len(key) < 32 {
		log.Fatal("JWT_SECRET requires at least 32 bytes")
	}
	authAddr := os.Getenv("AUTH_ADDR")
	if authAddr == "" {
		authAddr = "localhost:50052"
	}
	authConn, err := grpc.NewClient(authAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal(err)
	}
	defer authConn.Close()
	timeout := api.DefaultTimeout
	if raw := os.Getenv("REQUEST_TIMEOUT"); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil || parsed <= 0 {
			log.Fatal("REQUEST_TIMEOUT must be a positive duration, e.g. 2s")
		}
		timeout = parsed
	}
	addr := os.Getenv("LEDGER_ADDR")
	if addr == "" {
		addr = "localhost:50051"
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn.Connect()
	for state := conn.GetState(); state != connectivity.Ready; state = conn.GetState() {
		if !conn.WaitForStateChange(ctx, state) {
			log.Fatalf("Cannot connect to Ledger at %s: %v", addr, ctx.Err())
		}
	}
	cancel()
	log.Printf("Connected to Ledger at %s", addr)
	svc := pb.NewLedgerServiceClient(conn)
	log.Println("Gateway listening on :8080")
	if err := http.ListenAndServe(":8080", api.NewRouter(svc, auth.NewAuthServiceClient(authConn), key, timeout)); err != nil {
		log.Printf("Gateway stopped: %v", err)
	}
}
