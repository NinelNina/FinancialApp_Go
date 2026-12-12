package api

import (
	"context"
	"ledger/domain"
	"ledger/service"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type importBudgets struct{ domain.BudgetRepository }

func (importBudgets) GetByCategory(context.Context, string) (domain.Budget, error) {
	return domain.Budget{}, domain.ErrNotFound
}

type importExpenses struct{ domain.ExpenseRepository }

func (importExpenses) Add(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	if tx.Category == "slow" {
		<-ctx.Done()
		return domain.Transaction{}, ctx.Err()
	}
	return tx, nil
}

func TestImportAPI(t *testing.T) {
	svc := service.New(importBudgets{}, importExpenses{}, nil)
	const path = "/api/transactions/bulk"
	for _, tc := range []struct {
		query, body string
		status      int
		want        string
	}{
		{"?workers=2", `[{"amount":3,"category":"food","date":"2026-01-01"},{"date":"bad"},{"amount":0,"category":"food","date":"2026-01-01"}]`, 200, `{"accepted":1,"rejected":2,"errors":[{"index":1,"error":"date must be a valid date (YYYY-MM-DD)"},{"index":2,"error":"amount must be greater than zero"}]}`},
		{"", "[]", 200, `{"accepted":0,"rejected":0,"errors":[]}`},
		{"", "null", 400, "error"},
		{"", "{}", 400, "error"},
		{"", "[] []", 400, "error"},
		{"?workers=0", "[]", 400, "error"},
		{"?workers=33", "[]", 400, "error"},
		{"?workers=x", "[]", 400, "error"},
	} {
		rec := doRequest(t, svc, "POST", path+tc.query, tc.body)
		checkContentType(t, rec)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s %s: %d %s", tc.query, tc.body, rec.Code, rec.Body)
		}
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", path, strings.NewReader(`[{"amount":1,"category":"slow","date":"2026-01-01"}]`))
	NewRouterWithTimeout(svc, 10*time.Millisecond).ServeHTTP(rec, req)
	if rec.Code != 504 || !strings.Contains(rec.Body.String(), "request timed out or canceled") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
