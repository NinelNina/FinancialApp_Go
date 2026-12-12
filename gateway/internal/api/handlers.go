package api

import (
	"encoding/json"
	"errors"
	"ledger/service"
	"log"
	"net/http"
	"time"
)

type Handler struct {
	svc service.Service
}

func NewHandler(svc service.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) CreateTransaction(w http.ResponseWriter, r *http.Request) {
	var req CreateTransactionRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	tx, err := ToTransaction(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	created, err := h.svc.AddTransaction(r.Context(), tx)
	if err != nil {
		var validationErr service.ValidationError
		if errors.As(err, &validationErr) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if errors.Is(err, service.ErrBudgetExceeded) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, FromTransaction(created))
}

func (h *Handler) ListTransactions(w http.ResponseWriter, r *http.Request) {
	txs, err := h.svc.ListTransactions(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}

	resp := make([]TransactionResponse, 0, len(txs))
	for _, tx := range txs {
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

	budget := ToBudget(req)
	if err := h.svc.SetBudget(r.Context(), budget); err != nil {
		if _, ok := errors.AsType[service.ValidationError](err); ok {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, FromBudget(budget))
}

func (h *Handler) ListBudgets(w http.ResponseWriter, r *http.Request) {
	budgets, err := h.svc.ListBudgets(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}

	resp := make([]BudgetResponse, 0, len(budgets))
	for _, budget := range budgets {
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

	summary, err := h.svc.GetReportSummary(r.Context(), from, to)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, FromReportSummary(summary))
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
