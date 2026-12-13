package main

import (
	"context"
	"ledger/app"
	"ledger/internal/grpcserver"
	pb "ledger/ledger/v1"
	"log"
	"net"
	"os"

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
	server := grpc.NewServer()
	pb.RegisterLedgerServiceServer(server, &grpcserver.Server{Service: svc})
	log.Printf("Ledger gRPC listening on %s", listener.Addr())
	return server.Serve(listener)
}
