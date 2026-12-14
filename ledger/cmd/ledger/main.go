package main

import (
	"context"
	"errors"
	"ledger/app"
	"ledger/internal/grpcserver"
	pb "ledger/ledger/v1"
	"ledger/service"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/joho/godotenv"
	"google.golang.org/grpc"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	_ = godotenv.Load()
	port := os.Getenv("LEDGER_PORT")
	if port == "" {
		port = "50051"
	}
	svc, closeFn, err := app.New(context.Background())
	if err != nil {
		return err
	}
	defer closeFn()
	listener, err := net.Listen("tcp", "0.0.0.0:"+port)
	if err != nil {
		return err
	}
	key := []byte(os.Getenv("JWT_SECRET"))
	if len(key) < 32 {
		return errors.New("JWT_SECRET requires at least 32 bytes")
	}
	addr := os.Getenv("LEDGER_METRICS_ADDR")
	if addr == "" {
		addr = ":9090"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /metrics", service.CacheMetrics)
	metrics := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 3 * time.Second}
	defer metrics.Close()
	go func() {
		if err := metrics.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			log.Printf("metrics: %v", err)
		}
	}()
	server := grpc.NewServer(grpc.UnaryInterceptor(grpcserver.Authorize(key)))
	pb.RegisterLedgerServiceServer(server, &grpcserver.Server{Service: svc})
	log.Printf("Ledger gRPC listening on %s", listener.Addr())
	return server.Serve(listener)
}
