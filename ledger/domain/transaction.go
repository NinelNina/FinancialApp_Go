package domain

import (
	"math"
	"strings"
)

import "time"

type Transaction struct {
	ID          int
	Amount      float64
	Category    string
	Description string
	Date        time.Time
}

func (tx Transaction) Validate() error {
	if tx.Amount <= 0 {
		return ValidationError{Message: "amount must be greater than zero"}
	}
	if strings.TrimSpace(tx.Category) == "" {
		return ValidationError{Message: "category cannot be empty"}
	}
	if math.IsNaN(tx.Amount) || tx.Amount >= 1e12 || math.Round(tx.Amount*100)/100 != tx.Amount {
		return ValidationError{Message: "expected a monetary value with at most two decimal places"}
	}
	return nil
}
