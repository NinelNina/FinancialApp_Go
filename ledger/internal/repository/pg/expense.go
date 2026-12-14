package pg

import (
	"context"
	"database/sql"
	"fmt"
	"ledger/domain"
)

type ExpenseRepository struct {
	db *sql.DB
}

var _ domain.ExpenseRepository = (*ExpenseRepository)(nil)

func NewExpenseRepository(db *sql.DB) *ExpenseRepository {
	return &ExpenseRepository{db: db}
}

func (r *ExpenseRepository) Add(ctx context.Context, transaction domain.Transaction) (domain.Transaction, error) {
	tx, err := beginCategory(ctx, r.db, transaction.Category)
	if err != nil {
		return domain.Transaction{}, err
	}
	defer tx.Rollback()
	var exceeded bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (
 SELECT 1 FROM budgets WHERE user_id=$1 AND category=$2 AND limit_amount <
 $3::numeric + (SELECT COALESCE(SUM(amount),0) FROM expenses WHERE user_id=$1 AND category=$2)
 )`, domain.UserID(ctx), transaction.Category, transaction.Amount).Scan(&exceeded)
	if err != nil {
		return domain.Transaction{}, fmt.Errorf("check budget: %w", err)
	}
	if exceeded {
		return domain.Transaction{}, domain.ErrBudgetExceeded
	}
	err = tx.QueryRowContext(ctx,
		"INSERT INTO expenses (amount, category, description, date, user_id) "+
			"VALUES ($1, $2, $3, $4, $5) RETURNING id",
		transaction.Amount, transaction.Category, transaction.Description, transaction.Date, domain.UserID(ctx)).
		Scan(&transaction.ID)
	if err != nil {
		return domain.Transaction{}, fmt.Errorf("add transaction: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return domain.Transaction{}, err
	}
	return transaction, nil
}

func (r *ExpenseRepository) List(ctx context.Context) ([]domain.Transaction, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, amount, category, description, date FROM expenses WHERE user_id=$1 ORDER BY date DESC, id DESC", domain.UserID(ctx))
	if err != nil {
		return nil, fmt.Errorf("list transactions: %w", err)
	}
	defer rows.Close()

	transactions := make([]domain.Transaction, 0)
	for rows.Next() {
		var transaction domain.Transaction
		if err := rows.Scan(&transaction.ID, &transaction.Amount, &transaction.Category,
			&transaction.Description, &transaction.Date); err != nil {
			return nil, fmt.Errorf("scan transaction: %w", err)
		}
		transactions = append(transactions, transaction)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate transactions: %w", err)
	}
	return transactions, nil
}

func (r *ExpenseRepository) CategoriesBetween(ctx context.Context, from, to string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT DISTINCT category FROM expenses WHERE date BETWEEN $1 AND $2 AND user_id=$3 ORDER BY category", from, to, domain.UserID(ctx))
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer rows.Close()
	var categories []string
	for rows.Next() {
		var category string
		if err := rows.Scan(&category); err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}
		categories = append(categories, category)
	}
	return categories, rows.Err()
}

func (r *ExpenseRepository) SumByCategoryBetween(ctx context.Context, category, from, to string) (float64, error) {
	var sum float64
	err := r.db.QueryRowContext(ctx, "SELECT COALESCE(SUM(amount),0) FROM expenses WHERE category = $1 AND date BETWEEN $2 AND $3 AND user_id=$4", category, from, to, domain.UserID(ctx)).Scan(&sum)
	if err != nil {
		return 0, fmt.Errorf("sum category expenses: %w", err)
	}
	return sum, nil
}
