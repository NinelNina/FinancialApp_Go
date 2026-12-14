//go:build integration

package ledger

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ledger/app"
	"ledger/domain"
	"ledger/internal/repository/pg"
	"ledger/internal/repository/rediscache"
	"ledger/service"

	tc "github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

func requireOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestRedisCache(t *testing.T) {
	ctx := domain.WithUser(t.Context(), "alice")
	container, err := tc.Run(ctx, "redis:7-alpine", tc.WithExposedPorts("6379/tcp"), tc.WithWaitStrategy(wait.ForLog("Ready to accept connections")))
	tc.CleanupContainer(t, container)
	requireOK(t, err)
	addr, err := container.Endpoint(ctx, "")
	requireOK(t, err)
	client := app.NewRedisClient(addr, "", 0)
	defer client.Close()
	cache := rediscache.NewReportCache(client)
	budgets := newTestBudgetRepository()
	repo := &testExpenseRepository{budgets: budgets}
	svc := service.New(budgets, repo, cache)
	const date = "2026-01-01"
	check := func(total, limit float64) {
		t.Helper()
		report, err := svc.GetReportSummary(ctx, date, date)
		requireOK(t, err)
		list, err := svc.ListBudgets(ctx)
		requireOK(t, err)
		if report.Total != total || len(list) != 1 || list[0].Limit != limit {
			t.Fatalf("report=%+v budgets=%v", report, list)
		}
	}
	requireOK(t, svc.SetBudget(ctx, domain.Budget{Category: "food", Limit: 100}))
	check(0, 100)
	keys := []string{"report:summary:alice:1:" + date + ":" + date, "budgets:alice:1"}
	for _, key := range keys {
		ttl, err := client.PTTL(ctx, key).Result()
		requireOK(t, err)
		if ttl <= 0 || ttl > 30*time.Second {
			t.Fatalf("%s TTL %v", key, ttl)
		}
	}
	budgets.budgets["food"] = domain.Budget{Category: "food", Limit: 120}
	tx := domain.Transaction{Category: "food", Amount: 10, Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	_, err = repo.Add(ctx, tx)
	requireOK(t, err)
	check(0, 100)
	for _, key := range keys {
		requireOK(t, client.PExpire(ctx, key, 50*time.Millisecond).Err())
	}
	time.Sleep(100 * time.Millisecond)
	check(10, 120)
	_, err = svc.AddTransaction(ctx, tx)
	requireOK(t, err)
	check(20, 120)
	requireOK(t, svc.SetBudget(ctx, domain.Budget{Category: "food", Limit: 150}))
	check(20, 150)
	requireOK(t, client.Do(ctx, "CLIENT", "PAUSE", 3000, "ALL").Err())
	start := time.Now()
	check(20, 150)
	if time.Since(start) > time.Second {
		t.Fatal("Redis pause delayed requests")
	}
	requireOK(t, container.Stop(ctx, nil))
	check(20, 150)
}

func TestParallelExpenses(t *testing.T) {
	ctx := t.Context()
	container, err := tc.Run(ctx, "postgres:16-alpine", tc.WithEnv(map[string]string{"POSTGRES_PASSWORD": "test"}), tc.WithExposedPorts("5432/tcp"), tc.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2)))
	tc.CleanupContainer(t, container)
	requireOK(t, err)
	addr, err := container.PortEndpoint(ctx, "5432/tcp", "")
	requireOK(t, err)
	dsn := "postgres://postgres:test@" + addr + "/postgres?sslmode=disable"
	db, err := sql.Open("pgx", dsn)
	requireOK(t, err)
	defer db.Close()
	files, err := filepath.Glob("migrations/*.sql")
	requireOK(t, err)
	for _, file := range files {
		data, err := os.ReadFile(file)
		requireOK(t, err)
		up, _, _ := strings.Cut(string(data), "-- +goose Down")
		_, err = db.ExecContext(ctx, up)
		requireOK(t, err)
	}
	var user string
	requireOK(t, db.QueryRowContext(ctx, "INSERT INTO users(email,password_hash) VALUES ('a@example.org','test') RETURNING id").Scan(&user))
	ctx = domain.WithUser(ctx, user)
	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("REDIS_ADDR", "127.0.0.1:1")
	a, closeA, err := app.New(ctx)
	requireOK(t, err)
	defer closeA()
	b := service.New(pg.NewBudgetRepository(db), pg.NewExpenseRepository(db), nil)
	requireOK(t, b.SetBudget(ctx, domain.Budget{Category: "food", Limit: 100}))
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, svc := range []service.Service{a, b} {
		go func() {
			<-start
			_, err := svc.AddTransaction(ctx, domain.Transaction{Category: "food", Amount: 60, Date: time.Now()})
			results <- err
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, domain.ErrBudgetExceeded) {
		t.Fatalf("results %v, %v", first, second)
	}
	rows, err := a.ListTransactions(ctx)
	requireOK(t, err)
	if len(rows) != 1 || rows[0].Amount != 60 {
		t.Fatal(rows)
	}
}
