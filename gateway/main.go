package main

import (
	"context"
	"gateway/internal/api"
	"ledger/app"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	timeout := api.DefaultTimeout
	if raw := os.Getenv("REQUEST_TIMEOUT"); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil || parsed <= 0 {
			log.Fatal("REQUEST_TIMEOUT must be a positive duration, e.g. 2s")
		}
		timeout = parsed
	}
	svc, closeFn, err := app.New(context.Background())
	if err != nil {
		log.Fatalf("Failed to initialize Ledger: %v", err)
	}
	defer func() {
		if err := closeFn(); err != nil {
			log.Printf("Failed to close Ledger resources: %v", err)
		}
	}()

	log.Println("Gateway listening on :8080")
	if err := http.ListenAndServe(":8080", api.NewRouterWithTimeout(svc, timeout)); err != nil {
		log.Printf("Gateway stopped: %v", err)
	}
}
