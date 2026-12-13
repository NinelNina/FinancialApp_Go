package api

import (
	"fmt"
	pb "gateway/ledger/v1"
	"net/http"
	"time"
)

func pingHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "pong")
}

func NewRouter(svc pb.LedgerServiceClient) http.Handler {
	return NewRouterWithTimeout(svc, DefaultTimeout)
}

func NewRouterWithTimeout(svc pb.LedgerServiceClient, timeout time.Duration) http.Handler {
	h := NewHandler(svc)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", pingHandler)
	mux.HandleFunc("POST /api/transactions", h.CreateTransaction)
	mux.HandleFunc("POST /api/transactions/bulk", h.ImportTransactions)
	mux.HandleFunc("GET /api/transactions", h.ListTransactions)
	mux.HandleFunc("POST /api/budgets", h.CreateBudget)
	mux.HandleFunc("GET /api/budgets", h.ListBudgets)
	mux.HandleFunc("GET /api/reports/summary", h.GetReportSummary)

	return Logging(Timeout(mux, timeout))
}
