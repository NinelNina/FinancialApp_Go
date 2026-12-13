package api

import (
	"fmt"
	auth "gateway/auth/v1"
	pb "gateway/ledger/v1"
	"net/http"
	"time"
)

func pingHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "pong")
}

func NewRouter(svc pb.LedgerServiceClient, accounts auth.AuthServiceClient, key []byte, timeout time.Duration) http.Handler {
	public := http.NewServeMux()
	public.HandleFunc("GET /ping", pingHandler)
	public.HandleFunc("POST /auth/register", sessionHandler(accounts, true))
	public.HandleFunc("POST /auth/login", sessionHandler(accounts, false))
	public.Handle("/api/", authorize(key, application(svc)))
	return Logging(Timeout(http.MaxBytesHandler(public, 2<<20), timeout))
}

func application(svc pb.LedgerServiceClient) http.Handler {
	h := NewHandler(svc)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/transactions/export.csv", h.ExportCSV)
	mux.HandleFunc("POST /api/transactions/import.csv", h.ImportCSV)
	mux.HandleFunc("POST /api/transactions", h.CreateTransaction)
	mux.HandleFunc("POST /api/transactions/bulk", h.ImportTransactions)
	mux.HandleFunc("GET /api/transactions", h.ListTransactions)
	mux.HandleFunc("POST /api/budgets", h.CreateBudget)
	mux.HandleFunc("GET /api/budgets", h.ListBudgets)
	mux.HandleFunc("GET /api/reports/summary", h.GetReportSummary)

	return mux
}
