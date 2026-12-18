package utils

import (
	"net/http"
	"sync"
	"sync/atomic"

	"golang.org/x/time/rate"
)

const (
	DefaultRate  = 1000
	DefaultBurst = 5000
)

type rateShard struct {
	mu      sync.Mutex
	limiter *rate.Limiter
}

func RateLimit(limit rate.Limit, burst int) func(http.Handler) http.Handler {
	if limit == rate.Inf {
		return func(next http.Handler) http.Handler { return next }
	}

	shards := make([]rateShard, min(32, max(1, burst)))
	for i := range shards {
		shardBurst := burst / len(shards)
		if i < burst%len(shards) {
			shardBurst++
		}
		shards[i].limiter = rate.NewLimiter(limit/rate.Limit(len(shards)), shardBurst)
	}
	var nextShard atomic.Uint64
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			shard := &shards[(nextShard.Add(1)-1)%uint64(len(shards))]
			shard.mu.Lock()
			allowed := shard.limiter.Allow()
			shard.mu.Unlock()
			if !allowed {
				w.Header().Set("Retry-After", "1")
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte("{\"error\":\"too many requests\"}\n"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
