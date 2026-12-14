package service

import (
	"context"
	"expvar"
	"fmt"
	"log"
	"net/http"
	"time"

	"ledger/domain"
)

const cacheTTL = 30 * time.Second

var cacheMetrics = new(expvar.Map).Init()

func init() {
	for _, name := range []string{"hits", "misses", "read_errors", "write_errors", "invalidation_errors"} {
		cacheMetrics.Add(name, 0)
	}
}

func CacheMetrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintln(w, cacheMetrics.String())
}

func cached[T any](ctx context.Context, cache domain.ReportCache, kind, suffix string, load func(context.Context) (T, error)) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	var key string
	if cache != nil {
		user := domain.UserID(ctx)
		revision, err := cache.Revision(ctx, user)
		if err == nil {
			key = kind + ":" + user + ":" + revision + suffix
			var value T
			var found bool
			found, err = cache.Get(ctx, key, &value)
			if ctx.Err() != nil {
				return zero, ctx.Err()
			}
			if err == nil && found {
				cacheMetrics.Add("hits", 1)
				log.Printf("%s: cache hit", kind)
				return value, nil
			}
		}
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}
		if err != nil {
			key = ""
			cacheMetrics.Add("read_errors", 1)
			log.Printf("%s: cache read failed: %v", kind, err)
		} else {
			cacheMetrics.Add("misses", 1)
			log.Printf("%s: cache miss", kind)
		}
	}
	value, err := load(ctx)
	if err != nil {
		return zero, err
	}
	if ctx.Err() != nil {
		return zero, ctx.Err()
	}
	if key != "" {
		if err := cache.Set(ctx, key, value, cacheTTL); err != nil {
			cacheMetrics.Add("write_errors", 1)
			log.Printf("%s: cache write failed: %v", kind, err)
		}
	}
	if ctx.Err() != nil {
		return zero, ctx.Err()
	}
	return value, nil
}
