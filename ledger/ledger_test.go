package ledger

import (
	"context"
	"errors"
	"ledger/domain"
	"ledger/service"
	"testing"
	"time"
)

type testBudgetRepository struct {
	budgets map[string]domain.Budget
}

func newTestBudgetRepository() *testBudgetRepository {
	return &testBudgetRepository{budgets: make(map[string]domain.Budget)}
}

func (r *testBudgetRepository) Upsert(_ context.Context, budget domain.Budget) error {
	r.budgets[budget.Category] = budget
	return nil
}

func (r *testBudgetRepository) GetByCategory(_ context.Context, category string) (domain.Budget, error) {
	budget, ok := r.budgets[category]
	if !ok {
		return domain.Budget{}, domain.ErrNotFound
	}
	return budget, nil
}

func (r *testBudgetRepository) List(_ context.Context) ([]domain.Budget, error) {
	budgets := make([]domain.Budget, 0, len(r.budgets))
	for _, budget := range r.budgets {
		budgets = append(budgets, budget)
	}
	return budgets, nil
}

type testExpenseRepository struct {
	transactions []domain.Transaction
	nextID       int
}

func (r *testExpenseRepository) Add(_ context.Context, transaction domain.Transaction) (domain.Transaction, error) {
	r.nextID++
	transaction.ID = r.nextID
	r.transactions = append(r.transactions, transaction)
	return transaction, nil
}

func (r *testExpenseRepository) List(_ context.Context) ([]domain.Transaction, error) {
	result := make([]domain.Transaction, len(r.transactions))
	copy(result, r.transactions)
	return result, nil
}

func (r *testExpenseRepository) SumByCategory(_ context.Context, category string) (float64, error) {
	var sum float64
	for _, transaction := range r.transactions {
		if transaction.Category == category {
			sum += transaction.Amount
		}
	}
	return sum, nil
}

func (r *testExpenseRepository) CategoriesBetween(ctx context.Context, from, to string) ([]string, error) {
	seen := map[string]bool{}
	var categories []string
	for _, tx := range r.transactions {
		date := tx.Date.Format(time.DateOnly)
		if date >= from && date <= to && !seen[tx.Category] {
			seen[tx.Category] = true
			categories = append(categories, tx.Category)
		}
	}
	return categories, ctx.Err()
}

func (r *testExpenseRepository) SumByCategoryBetween(ctx context.Context, category, from, to string) (float64, error) {
	var sum float64
	for _, tx := range r.transactions {
		date := tx.Date.Format(time.DateOnly)
		if tx.Category == category && date >= from && date <= to {
			sum += tx.Amount
		}
	}
	return sum, ctx.Err()
}

func TestTransactionValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		tx      domain.Transaction
		wantErr bool
	}{
		{name: "valid", tx: domain.Transaction{Amount: 100, Category: "еда"}, wantErr: false},
		{name: "zero amount", tx: domain.Transaction{Amount: 0, Category: "еда"}, wantErr: true},
		{name: "negative amount", tx: domain.Transaction{Amount: -100, Category: "еда"}, wantErr: true},
		{name: "empty category", tx: domain.Transaction{Amount: 100, Category: ""}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.tx.Validate()
			if (err != nil) != tc.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestBudgetValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		budget  domain.Budget
		wantErr bool
	}{
		{name: "valid", budget: domain.Budget{Limit: 100, Category: "еда"}, wantErr: false},
		{name: "zero limit", budget: domain.Budget{Limit: 0, Category: "еда"}, wantErr: true},
		{name: "negative limit", budget: domain.Budget{Limit: -100, Category: "еда"}, wantErr: true},
		{name: "empty category", budget: domain.Budget{Limit: 100, Category: ""}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.budget.Validate()
			if (err != nil) != tc.wantErr {
				t.Errorf("Validate() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestBudgetLimit(t *testing.T) {
	svc := service.New(newTestBudgetRepository(), &testExpenseRepository{}, nil)
	ctx := context.Background()

	if err := svc.SetBudget(ctx, service.Budget{Category: "еда", Limit: 5000}); err != nil {
		t.Fatalf("SetBudget() error = %v", err)
	}

	if _, err := svc.AddTransaction(ctx, service.Transaction{
		Amount:      3000,
		Category:    "еда",
		Description: "транзакция",
		Date:        time.Now(),
	}); err != nil {
		t.Fatalf("first AddTransaction() error = %v", err)
	}

	_, err := svc.AddTransaction(ctx, service.Transaction{
		Amount:      2500,
		Category:    "еда",
		Description: "транзакция",
		Date:        time.Now(),
	})
	if !errors.Is(err, service.ErrBudgetExceeded) {
		t.Errorf("AddTransaction() error = %v, wantErr %v", err, service.ErrBudgetExceeded)
	}

	transactions, err := svc.ListTransactions(ctx)
	if err != nil {
		t.Fatalf("ListTransactions() error = %v", err)
	}
	if len(transactions) != 1 {
		t.Errorf("len(ListTransactions()) = %v, want %v", len(transactions), 1)
	}
}

type concurrentExpenses struct {
	*testExpenseRepository
	started chan string
	release chan struct{}
	stopped chan string
}

func (r *concurrentExpenses) SumByCategoryBetween(ctx context.Context, category, from, to string) (float64, error) {
	r.started <- category
	defer func() { r.stopped <- category }()
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-r.release:
		return r.testExpenseRepository.SumByCategoryBetween(ctx, category, from, to)
	}
}

type emptyCache struct{}

func (emptyCache) Revision(context.Context, string) (string, error) { return "0", nil }
func (emptyCache) Invalidate(context.Context, string) error         { return nil }

func (emptyCache) Get(context.Context, string) (domain.ReportSummary, bool, error) {
	return domain.ReportSummary{}, false, nil
}
func (emptyCache) Set(context.Context, string, domain.ReportSummary, time.Duration) error { return nil }

func TestConcurrentSummary(t *testing.T) {
	for _, mode := range []string{"success", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			date := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			repo := &concurrentExpenses{
				testExpenseRepository: &testExpenseRepository{transactions: []domain.Transaction{
					{Category: "food", Amount: 10, Date: date},
					{Category: "food", Amount: 15.5, Date: date.AddDate(0, 0, 30)},
					{Category: "bus", Amount: 7, Date: date},
					{Category: "bus", Amount: 90, Date: date.AddDate(0, 1, 0)},
				}},
				started: make(chan string, 2), release: make(chan struct{}), stopped: make(chan string, 2),
			}
			svc := service.New(newTestBudgetRepository(), repo, emptyCache{})
			done := make(chan error, 1)
			var report domain.ReportSummary
			go func() {
				var err error
				report, err = svc.GetReportSummary(ctx, "2026-01-01", "2026-01-31")
				done <- err
			}()
			for range 2 {
				select {
				case <-repo.started:
				case <-ctx.Done():
					t.Fatal("workers did not start concurrently")
				}
			}
			if mode == "cancel" {
				cancel()
			} else {
				close(repo.release)
			}
			select {
			case err := <-done:
				if len(repo.stopped) != 2 {
					t.Fatal("workers still running")
				}
				if mode == "cancel" {
					if !errors.Is(err, context.Canceled) {
						t.Fatalf("expected cancellation, got %v", err)
					}
				} else if err != nil || report.Total != 32.5 || report.ByCategory["food"] != 25.5 || report.ByCategory["bus"] != 7 {
					t.Fatalf("report=%+v err=%v", report, err)
				}
			case <-time.After(time.Second):
				t.Fatal("report did not finish")
			}
		})
	}
}
