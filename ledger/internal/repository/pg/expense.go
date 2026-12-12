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
	err := r.db.QueryRowContext(ctx,
		"INSERT INTO expenses (amount, category, description, date) "+
			"VALUES ($1, $2, $3, $4) RETURNING id",
		transaction.Amount, transaction.Category, transaction.Description, transaction.Date).
		Scan(&transaction.ID)
	if err != nil {
		return domain.Transaction{}, fmt.Errorf("add transaction: %w", err)
	}
	return transaction, nil
}

func (r *ExpenseRepository) List(ctx context.Context) ([]domain.Transaction, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, amount, category, description, date FROM expenses ORDER BY date DESC, id DESC")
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

func (r *ExpenseRepository) SumByCategory(ctx context.Context, category string) (float64, error) {
	var sum float64
	err := r.db.QueryRowContext(ctx,
		"SELECT COALESCE(SUM(amount), 0) FROM expenses WHERE category = $1",
		category).Scan(&sum)
	if err != nil {
		return 0, fmt.Errorf("sum expenses by category: %w", err)
	}
	return sum, nil
}

func (r *ExpenseRepository) CategoriesBetween(ctx context.Context, from, to string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT DISTINCT category FROM expenses WHERE date BETWEEN $1 AND $2 ORDER BY category", from, to)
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
	err := r.db.QueryRowContext(ctx, "SELECT COALESCE(SUM(amount),0) FROM expenses WHERE category = $1 AND date BETWEEN $2 AND $3", category, from, to).Scan(&sum)
	if err != nil {
		return 0, fmt.Errorf("sum category expenses: %w", err)
	}
	return sum, nil
}
