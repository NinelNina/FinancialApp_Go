package service

import (
	"context"
	"errors"
	"sort"
	"sync"
	"sync/atomic"
)

const DefaultWorkers = 4
const MaxWorkers = 32

type ImportItem struct {
	Transaction Transaction
	ParseError  error
}

type ImportError struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

type ImportSummary struct {
	Accepted int64         `json:"accepted"`
	Rejected int64         `json:"rejected"`
	Errors   []ImportError `json:"errors"`
}

type importResult struct {
	index int
	err   error
}

func collectResults(results <-chan importResult) ImportSummary {
	summary := ImportSummary{Errors: []ImportError{}}
	for result := range results {
		if result.err == nil {
			atomic.AddInt64(&summary.Accepted, 1)
			continue
		}
		atomic.AddInt64(&summary.Rejected, 1)
		message := "failed to save transaction"
		var validation ValidationError
		if errors.As(result.err, &validation) || errors.Is(result.err, ErrBudgetExceeded) {
			message = result.err.Error()
		}
		summary.Errors = append(summary.Errors, ImportError{Index: result.index, Error: message})
	}
	sort.Slice(summary.Errors, func(i, j int) bool { return summary.Errors[i].Index < summary.Errors[j].Index })
	return summary
}

func (s *service) ImportTransactions(ctx context.Context, items []ImportItem, workers int) (ImportSummary, error) {
	if workers < 1 || workers > MaxWorkers {
		return ImportSummary{}, ValidationError{Message: "invalid worker count"}
	}
	jobs := make(chan int)
	results := make(chan importResult)
	collected := make(chan ImportSummary)
	go func() { collected <- collectResults(results) }()

	var pool sync.WaitGroup
	for range min(workers, len(items)) {
		pool.Go(func() {
			for {
				select {
				case <-ctx.Done():
					return
				case i, ok := <-jobs:
					if !ok || ctx.Err() != nil {
						return
					}
					item := items[i]
					err := item.ParseError
					if err == nil {
						_, err = s.AddTransaction(ctx, item.Transaction)
					}
					if err != nil && ctx.Err() != nil {
						return
					}
					results <- importResult{index: i, err: err}
				}
			}
		})
	}
send:
	for i := range items {
		select {
		case <-ctx.Done():
			break send
		case jobs <- i:
		}
	}
	close(jobs)
	pool.Wait()
	close(results)
	summary := <-collected
	return summary, ctx.Err()
}
