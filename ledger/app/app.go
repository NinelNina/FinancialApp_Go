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

	redisClient := redis.NewClient(&redis.Options{
		ContextTimeoutEnabled: true,
		Addr:                  cfg.redisAddr,
		Password:              cfg.redisPassword,
		DB:                    cfg.redisDB,
	})
	if err := redisClient.Ping(ctx).Err(); err != nil {
		_ = redisClient.Close()
		_ = db.Close()
		return nil, nil, fmt.Errorf("Redis does not respond: %w", err)
	}

	budgetRepository := pg.NewBudgetRepository(db)
	expenseRepository := pg.NewExpenseRepository(db)
	reportCache := rediscache.NewReportCache(redisClient)

	log.Println("Successfully connected to PostgreSQL")
	log.Println("Successfully connected to Redis")

	svc := service.New(budgetRepository, expenseRepository, reportCache)
	closeFn := func() error {
		return errors.Join(redisClient.Close(), db.Close())
	}

	return svc, closeFn, nil
}
