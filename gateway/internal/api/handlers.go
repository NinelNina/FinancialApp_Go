package api

import (
	"encoding/json"
	pb "gateway/ledger/v1"
	"google.golang.org/protobuf/types/known/emptypb"
	"log"
	"net/http"
	"time"
)

type Handler struct {
	svc pb.LedgerServiceClient
}

func NewHandler(svc pb.LedgerServiceClient) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) CreateTransaction(w http.ResponseWriter, r *http.Request) {
	var req CreateTransactionRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	tx := ToTransaction(req)
	created, err := h.svc.AddTransaction(r.Context(), &pb.CreateTransactionRequest{Transaction: tx})
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, FromTransaction(created))
}

func (h *Handler) ListTransactions(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListTransactions(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeServiceError(w, err)
		return
	}

	resp := make([]TransactionResponse, 0, len(list.Transactions))
	for _, tx := range list.Transactions {
		resp = append(resp, FromTransaction(tx))
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) CreateBudget(w http.ResponseWriter, r *http.Request) {
	var req CreateBudgetRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	budget, err := h.svc.SetBudget(r.Context(), &pb.CreateBudgetRequest{Budget: &pb.Budget{Category: req.Category, Limit: req.Limit}})
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, FromBudget(budget))
}

func (h *Handler) ListBudgets(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListBudgets(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeServiceError(w, err)
		return
	}

	resp := make([]BudgetResponse, 0, len(list.Budgets))
	for _, budget := range list.Budgets {
		resp = append(resp, FromBudget(budget))
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) GetReportSummary(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")

	start, err := time.Parse(time.DateOnly, from)
	if err != nil || start.Year() == 0 {
		writeError(w, http.StatusBadRequest, "from must be a valid date (YYYY-MM-DD)")
		return
	}
	end, err := time.Parse(time.DateOnly, to)
	if err != nil || end.Year() == 0 {
		writeError(w, http.StatusBadRequest, "to must be a valid date (YYYY-MM-DD)")
		return
	}
	if end.Before(start) {
		writeError(w, http.StatusBadRequest, "to must be on or after from")
		return
	}

	summary, err := h.svc.GetReportSummary(r.Context(), &pb.ReportSummaryRequest{From: from, To: to})
	if err != nil {
		writeServiceError(w, err)
		return
	}

	if summary.Totals == nil {
		summary.Totals = map[string]float64{}
	}
	if summary.BudgetPercent == nil {
		summary.BudgetPercent = map[string]float64{}
	}
	writeJSON(w, http.StatusOK, ReportSummaryResponse{BudgetPercent: summary.BudgetPercent, From: from, To: to, Total: summary.Total, ByCategory: summary.Totals})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Println("encode error:", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
