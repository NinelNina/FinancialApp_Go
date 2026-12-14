package ledger

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http/httptest"
	"testing"
	"time"

	"ledger/app"
	"ledger/domain"
	"ledger/internal/repository/rediscache"
	"ledger/service"
)

type faultCache struct{ hit bool }

func (*faultCache) Revision(context.Context, string) (string, error) { return "1", nil }
func (*faultCache) Invalidate(context.Context, string) error         { return errors.New("incr failed") }
func (c *faultCache) Get(_ context.Context, _ string, dst any) (bool, error) {
	switch v := dst.(type) {
	case *[]domain.Budget:
		if c.hit {
			*v = []domain.Budget{{Category: "food", Limit: 50}}
		}
		return c.hit, nil
	default:
		return false, errors.New("get failed")
	}
}
func (*faultCache) Set(context.Context, string, any, time.Duration) error {
	return errors.New("set failed")
}

func TestCacheMetrics(t *testing.T) {
	snapshot := func() map[string]int {
		w := httptest.NewRecorder()
		service.CacheMetrics(w, httptest.NewRequest("GET", "/metrics", nil))
		var values map[string]int
		if err := json.Unmarshal(w.Body.Bytes(), &values); err != nil {
			t.Fatal(err)
		}
		return values
	}
	before := snapshot()
	ctx := t.Context()
	cache := &faultCache{}
	svc := service.New(newTestBudgetRepository(), &testExpenseRepository{}, cache)
	if err := svc.SetBudget(ctx, domain.Budget{Category: "food", Limit: 50}); err != nil {
		t.Fatal(err)
	}
	for _, hit := range []bool{false, true} {
		cache.hit = hit
		list, err := svc.ListBudgets(ctx)
		if err != nil || len(list) != 1 || list[0].Limit != 50 {
			t.Fatal(list, err)
		}
	}
	report, err := svc.GetReportSummary(ctx, "2026-01-01", "2026-01-02")
	if _, ok := report.BudgetPercent["food"]; err != nil || !ok {
		t.Fatal(report, err)
	}
	after := snapshot()
	for _, key := range []string{"hits", "misses", "read_errors", "write_errors", "invalidation_errors"} {
		if after[key]-before[key] != 1 {
			t.Errorf("%s: before %v after %v", key, before, after)
		}
	}
}

func TestSilentRedis(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client := app.NewRedisClient(listener.Addr().String(), "", 0)
	defer client.Close()
	repo := &testExpenseRepository{transactions: []domain.Transaction{{Amount: 25, Category: "food", Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}}}
	svc := service.New(newTestBudgetRepository(), repo, rediscache.NewReportCache(client))
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	start := time.Now()
	report, err := svc.GetReportSummary(ctx, "2026-01-01", "2026-01-02")
	if err != nil || report.Total != 25 || time.Since(start) > time.Second {
		t.Fatal(report, err, time.Since(start))
	}
	cancel()
	if _, err := svc.ListBudgets(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
