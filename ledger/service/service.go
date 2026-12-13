package service

import (
	"context"
	"errors"
	"fmt"
	"hash/maphash"
	"ledger/domain"
	"log"
	"math"
	"sync"
	"time"
)

const reportCacheTTL = 30 * time.Second

type (
	Budget          = domain.Budget
	Transaction     = domain.Transaction
	ReportSummary   = domain.ReportSummary
	ValidationError = domain.ValidationError
)

var ErrBudgetExceeded = domain.ErrBudgetExceeded

type Service interface {
	ImportTransactions(ctx context.Context, items []ImportItem, workers int) (ImportSummary, error)
	SetBudget(ctx context.Context, budget Budget) error
	ListBudgets(ctx context.Context) ([]Budget, error)
	AddTransaction(ctx context.Context, transaction Transaction) (Transaction, error)
	ListTransactions(ctx context.Context) ([]Transaction, error)
	GetReportSummary(ctx context.Context, from, to string) (ReportSummary, error)
}

type service struct {
	seed          maphash.Seed
	categoryLocks [256]chan struct{}
	budgets       domain.BudgetRepository
	expenses      domain.ExpenseRepository
	cache         domain.ReportCache
}

var _ Service = (*service)(nil)

func New(budgets domain.BudgetRepository, expenses domain.ExpenseRepository, cache domain.ReportCache) Service {
	s := &service{
		seed:     maphash.MakeSeed(),
		budgets:  budgets,
		expenses: expenses,
		cache:    cache,
	}
	for i := range s.categoryLocks {
		s.categoryLocks[i] = make(chan struct{}, 1)
	}
	return s
}

func (s *service) lockCategory(ctx context.Context, category string) (func(), error) {
	lock := s.categoryLocks[maphash.String(s.seed, domain.UserID(ctx)+":"+category)%uint64(len(s.categoryLocks))]
	select {
	case lock <- struct{}{}:
		return func() { <-lock }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *service) SetBudget(ctx context.Context, budget Budget) error {
	if err := budget.Validate(); err != nil {
		return err
	}
	unlock, err := s.lockCategory(ctx, budget.Category)
	if err != nil {
		return err
	}
	defer unlock()
	if err := s.budgets.Upsert(ctx, budget); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

func (s *service) ListBudgets(ctx context.Context) ([]Budget, error) {
	return s.budgets.List(ctx)
}

func (s *service) AddTransaction(ctx context.Context, transaction Transaction) (Transaction, error) {
	if err := transaction.Validate(); err != nil {
		return Transaction{}, err
	}

	unlock, err := s.lockCategory(ctx, transaction.Category)
	if err != nil {
		return Transaction{}, err
	}
	defer unlock()
	budget, err := s.budgets.GetByCategory(ctx, transaction.Category)
	switch {
	case err == nil:
		spent, err := s.expenses.SumByCategory(ctx, transaction.Category)
		if err != nil {
			return Transaction{}, err
		}
		if math.Round(spent*100)+math.Round(transaction.Amount*100) > math.Round(budget.Limit*100) {
			return Transaction{}, domain.ErrBudgetExceeded
		}
	case errors.Is(err, domain.ErrNotFound):
	default:
		return Transaction{}, err
	}

	created, err := s.expenses.Add(ctx, transaction)
	if err == nil {
		s.invalidate(ctx)
	}
	return created, err
}

func (s *service) invalidate(ctx context.Context) {
	if s.cache != nil {
		if err := s.cache.Invalidate(ctx, domain.UserID(ctx)); err != nil {
			log.Print("report: invalidation failed")
		}
	}
}

func (s *service) ListTransactions(ctx context.Context) ([]Transaction, error) {
	return s.expenses.List(ctx)
}

func (s *service) GetReportSummary(ctx context.Context, from, to string) (ReportSummary, error) {
	if err := ctx.Err(); err != nil {
		return ReportSummary{}, err
	}
	user := domain.UserID(ctx)
	revision, err := s.cache.Revision(ctx, user)
	if err != nil {
		return ReportSummary{}, err
	}
	key := fmt.Sprintf("report:summary:%s:%s:%s:%s", user, revision, from, to)

	cached, found, err := s.cache.Get(ctx, key)
	if err != nil {
		return ReportSummary{}, err
	}
	if ctx.Err() != nil {
		return ReportSummary{}, ctx.Err()
	}
	if found {
		log.Print("report: cache hit")
		return cached, nil
	}

	log.Print("report: cache miss")
	summary, err := s.calculateSummary(ctx, from, to)
	if err != nil {
		return ReportSummary{}, err
	}

	_ = s.cache.Set(ctx, key, summary, reportCacheTTL)
	if err := ctx.Err(); err != nil {
		return ReportSummary{}, err
	}
	return summary, nil
}

func (s *service) calculateSummary(ctx context.Context, from, to string) (ReportSummary, error) {
	work, cancel := context.WithCancelCause(ctx)
	var heartbeat sync.WaitGroup
	heartbeat.Go(func() {
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-work.Done():
				return
			case <-ticker.C:
				log.Print("report: calculating")
			}
		}
	})
	defer func() {
		cancel(nil)
		heartbeat.Wait()
		if ctx.Err() != nil {
			log.Printf("report: canceled via ctx.Done (%v), workers finished, heartbeat stopped", ctx.Err())
		} else {
			log.Print("report: workers finished, heartbeat stopped")
		}
	}()

	categories, err := s.expenses.CategoriesBetween(work, from, to)
	if err != nil {
		return ReportSummary{}, err
	}
	sums := make([]float64, len(categories))
	var workers sync.WaitGroup
	for i, category := range categories {
		if work.Err() != nil {
			break
		}
		workers.Go(func() {
			if work.Err() != nil {
				return
			}
			sum, err := s.expenses.SumByCategoryBetween(work, category, from, to)
			if err != nil {
				cancel(err)
				return
			}
			sums[i] = sum
		})
	}
	workers.Wait()
	if err := context.Cause(work); err != nil {
		return ReportSummary{}, err
	}
	summary := ReportSummary{From: from, To: to, ByCategory: make(map[string]float64, len(categories))}
	for i, category := range categories {
		if err := ctx.Err(); err != nil {
			return ReportSummary{}, err
		}
		summary.ByCategory[category] = sums[i]
		summary.Total += sums[i]
	}
	summary.Total = math.Round(summary.Total*100) / 100
	budgets, err := s.budgets.List(ctx)
	if err != nil {
		return ReportSummary{}, err
	}
	summary.BudgetPercent = make(map[string]float64, len(budgets))
	for _, budget := range budgets {
		summary.BudgetPercent[budget.Category] = math.Round(summary.ByCategory[budget.Category]*10000/budget.Limit) / 100
	}
	return summary, nil
}
