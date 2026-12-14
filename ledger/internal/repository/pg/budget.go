package pg

import (
	"context"
	"database/sql"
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
	tx, err := beginCategory(ctx, r.db, budget.Category)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx,
		"INSERT INTO budgets (category, limit_amount, user_id) "+
			"VALUES ($1, $2, $3) "+
			"ON CONFLICT(user_id, category) DO UPDATE SET limit_amount = EXCLUDED.limit_amount",
		budget.Category, budget.Limit, domain.UserID(ctx))
	if err != nil {
		return fmt.Errorf("upsert budget: %w", err)
	}
	return tx.Commit()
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

func beginCategory(ctx context.Context, db *sql.DB, category string) (*sql.Tx, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext($1),hashtext($2))", domain.UserID(ctx), category)
	if err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("lock budget category: %w", err)
	}
	return tx, nil
}
