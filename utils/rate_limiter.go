package utils

import (
	"net/http"

	"golang.org/x/time/rate"
)

const (
	DefaultRate  = 1000
	DefaultBurst = 5000
)

func RateLimit(limiter *rate.Limiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !limiter.Allow() {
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
