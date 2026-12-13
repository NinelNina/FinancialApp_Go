package api

import (
	"context"
	"encoding/json"
	pb "gateway/ledger/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"net/http"
	"net/http/httptest"

	"strings"
	"testing"
	"time"
)

type fakeService struct {
	pb.LedgerServiceClient
	budgets      []*pb.Budget
	transactions []*pb.Transaction
}

func newFakeService() *fakeService { return &fakeService{} }
func (s *fakeService) SetBudget(_ context.Context, r *pb.CreateBudgetRequest, _ ...grpc.CallOption) (*pb.Budget, error) {
	if r.Budget.Limit <= 0 {
		return nil, status.Error(codes.InvalidArgument, "invalid limit")
	}
	s.budgets = append(s.budgets, r.Budget)
	return r.Budget, nil
}
func (s *fakeService) ListBudgets(context.Context, *emptypb.Empty, ...grpc.CallOption) (*pb.ListBudgetsResponse, error) {
	return &pb.ListBudgetsResponse{Budgets: s.budgets}, nil
}
func (s *fakeService) AddTransaction(_ context.Context, r *pb.CreateTransactionRequest, _ ...grpc.CallOption) (*pb.Transaction, error) {
	if len(s.transactions) > 0 {
		return nil, status.Error(codes.FailedPrecondition, "budget exceeded")
	}
	s.transactions = append(s.transactions, r.Transaction)
	return r.Transaction, nil
}
func (s *fakeService) ListTransactions(context.Context, *emptypb.Empty, ...grpc.CallOption) (*pb.ListTransactionsResponse, error) {
	return &pb.ListTransactionsResponse{Transactions: s.transactions}, nil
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

func doRequest(t *testing.T, svc pb.LedgerServiceClient, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	application(svc).ServeHTTP(rec, req)
	return rec
}

func checkContentType(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %s; want application/json; charset=utf-8", rec.Header().Get("Content-Type"))
	}
}

var _ pb.LedgerServiceClient = (*fakeService)(nil)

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

func (s *waitingService) GetReportSummary(ctx context.Context, _ *pb.ReportSummaryRequest, _ ...grpc.CallOption) (*pb.ReportSummaryResponse, error) {
	defer close(s.stopped)
	<-ctx.Done()
	return nil, status.FromContextError(ctx.Err()).Err()
}

func TestSummaryTimeout(t *testing.T) {
	svc := &waitingService{newFakeService(), make(chan struct{})}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/reports/summary?from=2026-01-01&to=2026-01-01", nil)
	Timeout(application(svc), 10*time.Millisecond).ServeHTTP(rec, req)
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

func TestGRPCStatusMapping(t *testing.T) {
	for code, want := range map[codes.Code]int{
		codes.InvalidArgument: 400, codes.FailedPrecondition: 409, codes.Aborted: 409,
		codes.Canceled: 504, codes.DeadlineExceeded: 504, codes.Internal: 500, codes.Unavailable: 500,
	} {
		rec := httptest.NewRecorder()
		writeServiceError(rec, status.Error(code, "detail"))
		checkContentType(t, rec)
		if rec.Code != want || (want == 500 && strings.Contains(rec.Body.String(), "detail")) {
			t.Errorf("%s: %d %s", code, rec.Code, rec.Body)
		}
	}
}
