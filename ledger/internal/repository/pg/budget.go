package pg

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"ledger/domain"
)

type BudgetRepository struct {
	db *sql.DB
}

var _ domain.BudgetRepository = (*BudgetRepository)(nil)

func NewBudgetRepository(db *sql.DB) *BudgetRepository {
	return &BudgetRepository{db: db}
}

func (r *BudgetRepository) Upsert(ctx context.Context, budget domain.Budget) error {
	_, err := r.db.ExecContext(ctx,
		"INSERT INTO budgets (category, limit_amount, user_id) "+
			"VALUES ($1, $2, $3) "+
			"ON CONFLICT(user_id, category) DO UPDATE SET limit_amount = EXCLUDED.limit_amount",
		budget.Category, budget.Limit, domain.UserID(ctx))
	if err != nil {
		return fmt.Errorf("upsert budget: %w", err)
	}
	return nil
}

func (r *BudgetRepository) GetByCategory(ctx context.Context, category string) (domain.Budget, error) {
	var budget domain.Budget
	err := r.db.QueryRowContext(ctx,
		"SELECT category, limit_amount FROM budgets WHERE category = $1 AND user_id=$2",
		category, domain.UserID(ctx)).Scan(&budget.Category, &budget.Limit)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Budget{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Budget{}, fmt.Errorf("get budget by category: %w", err)
	}
	return budget, nil
}

func (r *BudgetRepository) List(ctx context.Context) ([]domain.Budget, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT category, limit_amount FROM budgets WHERE user_id=$1 ORDER BY category", domain.UserID(ctx))
	if err != nil {
		return nil, fmt.Errorf("list budgets: %w", err)
	}
	defer rows.Close()

	budgets := make([]domain.Budget, 0)
	for rows.Next() {
		var budget domain.Budget
		if err := rows.Scan(&budget.Category, &budget.Limit); err != nil {
			return nil, fmt.Errorf("scan budget: %w", err)
		}
		budgets = append(budgets, budget)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate budgets: %w", err)
	}
	return budgets, nil
}
