package service

import (
	"context"
	"ledger/domain"
	"log"
	"math"
	"sync"
	"time"
)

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
	budgets  domain.BudgetRepository
	expenses domain.ExpenseRepository
	cache    domain.ReportCache
}

var _ Service = (*service)(nil)

func New(budgets domain.BudgetRepository, expenses domain.ExpenseRepository, cache domain.ReportCache) Service {
	return &service{budgets: budgets, expenses: expenses, cache: cache}
}

func (s *service) SetBudget(ctx context.Context, budget Budget) error {
	if err := budget.Validate(); err != nil {
		return err
	}
	if err := s.budgets.Upsert(ctx, budget); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

func (s *service) ListBudgets(ctx context.Context) ([]Budget, error) {
	return cached(ctx, s.cache, "budgets", "", s.budgets.List)
}

func (s *service) AddTransaction(ctx context.Context, transaction Transaction) (Transaction, error) {
	if err := transaction.Validate(); err != nil {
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
		if err := s.cache.Invalidate(context.WithoutCancel(ctx), domain.UserID(ctx)); err != nil {
			cacheMetrics.Add("invalidation_errors", 1)
			log.Printf("cache invalidation failed: %v", err)
		}
	}
}

func (s *service) ListTransactions(ctx context.Context) ([]Transaction, error) {
	return s.expenses.List(ctx)
}

func (s *service) GetReportSummary(ctx context.Context, from, to string) (ReportSummary, error) {
	return cached(ctx, s.cache, "report:summary", ":"+from+":"+to, func(ctx context.Context) (ReportSummary, error) {
		return s.calculateSummary(ctx, from, to)
	})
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
