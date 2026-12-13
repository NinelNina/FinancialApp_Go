package domain

import (
	"math"
	"strings"
)

type Budget struct {
	Category string
	Limit    float64
}

func (b Budget) Validate() error {
	if b.Limit <= 0 {
		return ValidationError{Message: "limit must be greater than zero"}
	}
	if strings.TrimSpace(b.Category) == "" {
		return ValidationError{Message: "category cannot be empty"}
	}
	if math.IsNaN(b.Limit) || b.Limit >= 1e12 || math.Round(b.Limit*100)/100 != b.Limit {
		return ValidationError{Message: "expected a monetary value with at most two decimal places"}
	}
	return nil
}
