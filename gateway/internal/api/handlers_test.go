package api

import (
	"context"
	"encoding/json"
	"ledger/service"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"
)

type fakeService struct {
	budgets      map[string]service.Budget
	transactions []service.Transaction
	nextID       int
}

func newFakeService() *fakeService {
	return &fakeService{budgets: make(map[string]service.Budget)}
}

func (*fakeService) ImportTransactions(context.Context, []service.ImportItem, int) (service.ImportSummary, error) {
	panic("unexpected bulk import in fakeService")
}

func (s *fakeService) SetBudget(_ context.Context, budget service.Budget) error {
	if err := budget.Validate(); err != nil {
		return err
	}
	s.budgets[budget.Category] = budget
	return nil
}

func (s *fakeService) ListBudgets(_ context.Context) ([]service.Budget, error) {
	budgets := make([]service.Budget, 0, len(s.budgets))
	for _, budget := range s.budgets {
		budgets = append(budgets, budget)
	}
	sort.Slice(budgets, func(i, j int) bool { return budgets[i].Category < budgets[j].Category })
	return budgets, nil
}

func (s *fakeService) AddTransaction(_ context.Context, transaction service.Transaction) (service.Transaction, error) {
	if err := transaction.Validate(); err != nil {
		return service.Transaction{}, err
	}
	if budget, ok := s.budgets[transaction.Category]; ok {
		var spent float64
		for _, existing := range s.transactions {
			if existing.Category == transaction.Category {
				spent += existing.Amount
			}
		}
		if spent+transaction.Amount > budget.Limit {
			return service.Transaction{}, service.ErrBudgetExceeded
		}
	}

	s.nextID++
	transaction.ID = s.nextID
	s.transactions = append(s.transactions, transaction)
	return transaction, nil
}

func (s *fakeService) ListTransactions(_ context.Context) ([]service.Transaction, error) {
	result := make([]service.Transaction, len(s.transactions))
	copy(result, s.transactions)
	return result, nil
}

func (s *fakeService) GetReportSummary(_ context.Context, from, to string) (service.ReportSummary, error) {
	fromDate, err := time.Parse("2006-01-02", from)
	if err != nil {
		return service.ReportSummary{}, err
	}
	toDate, err := time.Parse("2006-01-02", to)
	if err != nil {
		return service.ReportSummary{}, err
	}

	summary := service.ReportSummary{
		From:       from,
		To:         to,
		ByCategory: make(map[string]float64),
	}
	for _, transaction := range s.transactions {
		if transaction.Date.Before(fromDate) || transaction.Date.After(toDate) {
			continue
		}
		summary.ByCategory[transaction.Category] += transaction.Amount
		summary.Total += transaction.Amount
	}
	return summary, nil
}

func TestBudgetsAPI(t *testing.T) {
	svc := newFakeService()

	t.Run("create", func(t *testing.T) {
		rec := doRequest(t, svc, http.MethodPost, "/api/budgets", `{"category":"еда","limit":5000}`)

		if rec.Code != http.StatusCreated {
			t.Fatalf("POST /api/budgets error = %v", rec.Code)
		}

		checkContentType(t, rec)

		var response BudgetResponse
		err := json.NewDecoder(rec.Body).Decode(&response)
		if err != nil {
			t.Fatalf("Decode error = %v", err)
		}

		if response.Category != "еда" {
			t.Errorf("category = %s; want еда", response.Category)
		}
		if response.Limit != 5000 {
			t.Errorf("limit = %v; want %v", response.Limit, 5000)
		}
	})

	t.Run("list", func(t *testing.T) {
		rec := doRequest(t, svc, http.MethodGet, "/api/budgets", "")

		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/budgets error = %v", rec.Code)
		}

		checkContentType(t, rec)

		var response []BudgetResponse
		if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
			t.Fatalf("Decode error = %v", err)
		}

		isFood := false
		for _, budget := range response {
			if budget.Category == "еда" {
				isFood = true
			}
		}
		if !isFood {
			t.Errorf("category does not match")
		}
	})

	t.Run("bad_json", func(t *testing.T) {
		rec := doRequest(t, svc, http.MethodPost, "/api/budgets", `{oops`)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %v, want %v", rec.Code, http.StatusBadRequest)
		}

		checkContentType(t, rec)

		var response map[string]string
		if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
			t.Fatalf("decode error: %v", err)
		}
		if response["error"] == "" {
			t.Errorf("want non-empty \"error\" field, got %v", response)
		}
	})

	t.Run("invalid_limit", func(t *testing.T) {
		rec := doRequest(t, svc, http.MethodPost, "/api/budgets", `{"category":"еда","limit":0}`)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST /api/budgets error = %v", rec.Code)
		}

		checkContentType(t, rec)

		var response map[string]string
		if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
			t.Fatalf("decode error: %v", err)
		}
		if response["error"] == "" {
			t.Errorf("want non-empty \"error\" field, got %v", response)
		}
	})
}

func TestTransactionsAPI(t *testing.T) {
	svc := newFakeService()

	rec := doRequest(t, svc, http.MethodPost, "/api/budgets", `{"category":"еда","limit":5000}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/budgets error = %v", rec.Code)
	}

	t.Run("ok", func(t *testing.T) {
		rec := doRequest(t, svc, http.MethodPost, "/api/transactions", `{"amount":3000,"category":"еда","date":"2026-10-29"}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("POST /api/transactions error = %v", rec.Code)
		}

		checkContentType(t, rec)

		var response TransactionResponse
		if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
			t.Fatalf("decode error: %v", err)
		}

		if response.Amount != 3000 {
			t.Errorf("amount = %v; want %v", response.Amount, 3000)
		}
		if response.Category != "еда" {
			t.Errorf("category = %v; want %v", response.Category, "еда")
		}
		if response.Date != "2026-10-29" {
			t.Errorf("date = %v; want %v", response.Date, "2026-10-29")
		}
	})

	t.Run("list", func(t *testing.T) {
		rec := doRequest(t, svc, http.MethodGet, "/api/transactions", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/transactions error = %v", rec.Code)
		}

		checkContentType(t, rec)

		var response []TransactionResponse
		if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
			t.Fatalf("decode error: %v", err)
		}

		if len(response) != 1 {
			t.Fatalf("len(response) = %v; want %v", len(response), 1)
		}
		if response[0].Amount != 3000 {
			t.Errorf("amount = %v; want %v", response[0].Amount, 3000)
		}
		if response[0].Category != "еда" {
			t.Errorf("category = %v; want %v", response[0].Category, "еда")
		}
		if response[0].Date != "2026-10-29" {
			t.Errorf("date = %v; want %v", response[0].Date, "2026-10-29")
		}
	})

	t.Run("exceeded", func(t *testing.T) {
		rec := doRequest(t, svc, http.MethodPost, "/api/transactions", `{"amount":2500,"category":"еда","date":"2026-10-29"}`)
		if rec.Code != http.StatusConflict {
			t.Fatalf("POST /api/transactions error = %v", rec.Code)
		}

		checkContentType(t, rec)

		var response map[string]string
		if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
			t.Fatalf("decode error: %v", err)
		}
		if response["error"] != "budget exceeded" {
			t.Errorf("want \"budget exceeded\" field, got %v", response)
		}
	})

	t.Run("bad_json", func(t *testing.T) {
		rec := doRequest(t, svc, http.MethodPost, "/api/transactions", `{oops`)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %v, want %v", rec.Code, http.StatusBadRequest)
		}

		checkContentType(t, rec)

		var response map[string]string
		if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
			t.Fatalf("decode error: %v", err)
		}
		if response["error"] == "" {
			t.Errorf("want non-empty \"error\" field, got %v", response)
		}
	})
}

func doRequest(t *testing.T, svc service.Service, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	NewRouter(svc).ServeHTTP(rec, req)
	return rec
}

func checkContentType(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %s; want application/json; charset=utf-8", rec.Header().Get("Content-Type"))
	}
}

var _ service.Service = (*fakeService)(nil)

func TestSummaryDates(t *testing.T) {
	for _, query := range []string{"", "from=2026-01-01", "from=2026-02-30&to=2026-03-01", "from=2026-02-01&to=2026-01-31"} {
		rec := doRequest(t, newFakeService(), http.MethodGet, "/api/reports/summary?"+query, "")
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), "error") {
			t.Errorf("%s: %d %s", query, rec.Code, rec.Body)
		}
	}
}

type waitingService struct {
	*fakeService
	stopped chan struct{}
}

func (s *waitingService) GetReportSummary(ctx context.Context, from, to string) (service.ReportSummary, error) {
	defer close(s.stopped)
	<-ctx.Done()
	return service.ReportSummary{}, ctx.Err()
}

func TestSummaryTimeout(t *testing.T) {
	svc := &waitingService{newFakeService(), make(chan struct{})}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/reports/summary?from=2026-01-01&to=2026-01-01", nil)
	NewRouterWithTimeout(svc, 10*time.Millisecond).ServeHTTP(rec, req)
	checkContentType(t, rec)
	if rec.Code != 504 || strings.TrimSpace(rec.Body.String()) != `{"error":"request timed out or canceled"}` {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	select {
	case <-svc.stopped:
	case <-time.After(time.Second):
		t.Fatal("service did not stop")
	}
}
