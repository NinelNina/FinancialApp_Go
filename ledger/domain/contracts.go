package domain

import (
	"context"
	"time"
)

type ReportSummary struct {
	From          string             `json:"from"`
	To            string             `json:"to"`
	Total         float64            `json:"total"`
	BudgetPercent map[string]float64 `json:"budget_percent"`
	ByCategory    map[string]float64 `json:"by_category"`
}

type BudgetRepository interface {
	Upsert(ctx context.Context, budget Budget) error
	GetByCategory(ctx context.Context, category string) (Budget, error)
	List(ctx context.Context) ([]Budget, error)
}

type ExpenseRepository interface {
	Add(ctx context.Context, transaction Transaction) (Transaction, error)
	List(ctx context.Context) ([]Transaction, error)
	SumByCategory(ctx context.Context, category string) (float64, error)
	CategoriesBetween(ctx context.Context, from, to string) ([]string, error)
	SumByCategoryBetween(ctx context.Context, category, from, to string) (float64, error)
}

type ReportCache interface {
	Revision(ctx context.Context, user string) (string, error)
	Invalidate(ctx context.Context, user string) error
	Get(ctx context.Context, key string) (ReportSummary, bool, error)
	Set(ctx context.Context, key string, summary ReportSummary, ttl time.Duration) error
}
