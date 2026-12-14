package ledger

import (
	"context"
	"errors"
	"ledger/domain"
	"ledger/service"
	"testing"
	"time"
)

func TestImportBudget(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	b := newTestBudgetRepository()
	repo := &testExpenseRepository{budgets: b}
	svc := service.New(b, repo, nil)
	if err := svc.SetBudget(ctx, domain.Budget{Category: "food", Limit: 50}); err != nil {
		t.Fatal(err)
	}
	items := make([]service.ImportItem, 200)
	for i := range items {
		items[i].Transaction = domain.Transaction{Category: "food", Amount: 1}
	}
	items[0].Transaction.Amount = 0
	summary, err := svc.ImportTransactions(ctx, items, 16)
	if err != nil || summary.Accepted != 50 || summary.Rejected != 150 || len(summary.Errors) != 150 || len(repo.transactions) != 50 {
		t.Fatalf("%+v %v", summary, err)
	}
	if summary.Errors[0].Index != 0 || summary.Errors[0].Error != "amount must be greater than zero" {
		t.Fatal(summary.Errors[0])
	}
	for i, e := range summary.Errors[1:] {
		if e.Index <= summary.Errors[i].Index || e.Error != "budget exceeded" {
			t.Fatal(e)
		}
	}
}

type blockingExpenses struct {
	*testExpenseRepository
	started chan struct{}
}

func (r *blockingExpenses) Add(ctx context.Context, tx domain.Transaction) (domain.Transaction, error) {
	if tx.Amount == 1 {
		return r.testExpenseRepository.Add(ctx, tx)
	}
	close(r.started)
	<-ctx.Done()
	return domain.Transaction{}, ctx.Err()
}

func TestImportCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	repo := &blockingExpenses{&testExpenseRepository{}, make(chan struct{})}
	svc := service.New(newTestBudgetRepository(), repo, nil)
	items := []service.ImportItem{
		{Transaction: domain.Transaction{Amount: 1, Category: "food"}},
		{Transaction: domain.Transaction{Amount: 2, Category: "food"}},
		{Transaction: domain.Transaction{Amount: 3, Category: "food"}},
	}
	done := make(chan error, 1)
	var summary service.ImportSummary
	go func() {
		var err error
		summary, err = svc.ImportTransactions(ctx, items, 1)
		done <- err
	}()
	select {
	case <-repo.started:
		cancel()
	case <-time.After(time.Second):
		t.Fatal("worker did not start")
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || summary.Accepted != 1 || summary.Rejected != 0 || len(repo.transactions) != 1 {
			t.Fatalf("%+v %v", summary, err)
		}
	case <-time.After(time.Second):
		t.Fatal("import did not stop")
	}
}
