package api

import (
	pb "gateway/ledger/v1"
)

type CreateTransactionRequest struct {
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

type TransactionResponse struct {
	ID          int     `json:"id"`
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

type CreateBudgetRequest struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

type BudgetResponse struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

type ReportSummaryResponse struct {
	From          string             `json:"from"`
	To            string             `json:"to"`
	Total         float64            `json:"total"`
	BudgetPercent map[string]float64 `json:"budget_percent"`
	ByCategory    map[string]float64 `json:"by_category"`
}

func ToTransaction(t CreateTransactionRequest) *pb.Transaction {
	return &pb.Transaction{Amount: t.Amount, Category: t.Category, Description: t.Description, Date: t.Date}
}
func FromTransaction(t *pb.Transaction) TransactionResponse {
	return TransactionResponse{ID: int(t.Id), Amount: t.Amount, Category: t.Category, Description: t.Description, Date: t.Date}
}
func FromBudget(b *pb.Budget) BudgetResponse {
	return BudgetResponse{Category: b.Category, Limit: b.Limit}
}

type ImportError struct {
	Index int32  `json:"index"`
	Error string `json:"error"`
}
type ImportResponse struct {
	Accepted int64         `json:"accepted"`
	Rejected int64         `json:"rejected"`
	Errors   []ImportError `json:"errors"`
}
