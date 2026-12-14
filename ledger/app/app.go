package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"ledger/internal/repository/pg"
	"ledger/internal/repository/rediscache"
	"ledger/service"
	"log"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
)

func New(ctx context.Context) (service.Service, func() error, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, nil, err
	}

	db, err := sql.Open("pgx", cfg.databaseURL)
	if err != nil {
		return nil, nil, fmt.Errorf("open PostgreSQL: %w", err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, nil, fmt.Errorf("PostgreSQL does not respond: %w", err)
	}

	redisClient := NewRedisClient(cfg.redisAddr, cfg.redisPassword, cfg.redisDB)
	if err := redisClient.Ping(ctx).Err(); err != nil {
		log.Printf("Redis unavailable, using PostgreSQL: %v", err)
	}

	budgetRepository := pg.NewBudgetRepository(db)
	expenseRepository := pg.NewExpenseRepository(db)
	reportCache := rediscache.NewReportCache(redisClient)

	log.Println("Successfully connected to PostgreSQL")

	svc := service.New(budgetRepository, expenseRepository, reportCache)
	closeFn := func() error {
		return errors.Join(redisClient.Close(), db.Close())
	}

	return svc, closeFn, nil
}

func NewRedisClient(addr, password string, db int) *redis.Client {
	const timeout = 100 * time.Millisecond
	return redis.NewClient(&redis.Options{
		Addr: addr, Password: password, DB: db, ContextTimeoutEnabled: true,
		DialTimeout: timeout, ReadTimeout: timeout, WriteTimeout: timeout, PoolTimeout: timeout,
		MaxRetries: -1, DialerRetries: 1,
	})
}
