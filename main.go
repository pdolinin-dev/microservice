package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gorilla/mux"
	"golang.org/x/time/rate"

	"highload-service/handlers"
	"highload-service/metrics"
	"highload-service/models"
	"highload-service/services"
	"highload-service/utils"
)

func newRouter(limiter *rate.Limiter, telemetry *metrics.Metrics, publish func(models.UserEvent)) *mux.Router {
	router := mux.NewRouter()
	router.Use(telemetry.Middleware)
	router.NotFoundHandler = telemetry.Middleware(http.NotFoundHandler())
	router.MethodNotAllowedHandler = telemetry.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}))
	router.Handle("/metrics", telemetry.Handler()).Methods(http.MethodGet)
	router.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}).Methods(http.MethodGet, http.MethodHead)

	api := router.PathPrefix(handlers.APIPrefix).Subrouter()
	api.Use(utils.RateLimit(limiter))
	handlers.NewUserHandler(services.NewUserService(), publish).RegisterRoutes(api)
	return router
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("service stopped with an error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	rps, err := positiveEnv("RATE_LIMIT_RPS", utils.DefaultRate)
	if err != nil {
		return err
	}
	burst, err := positiveEnv("RATE_LIMIT_BURST", utils.DefaultBurst)
	if err != nil {
		return err
	}
	archive, notify, err := eventDeliveries()
	if err != nil {
		return err
	}

	telemetry := metrics.New()
	worker := utils.NewEventWorker(1024, logger, archive, notify)
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := worker.Close(ctx); err != nil {
			logger.Error("user event queue did not drain before shutdown", "error", err)
		}
	}()
	publish := func(event models.UserEvent) {
		if !worker.Publish(event) {
			telemetry.RecordDroppedEvent()
		}
	}

	server := &http.Server{
		Addr:              ":8080",
		Handler:           newRouter(rate.NewLimiter(rate.Limit(rps), burst), telemetry, publish),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serveErr := make(chan error, 1)
	go func() {
		logger.Info("HTTP server starting", "address", server.Addr, "rate_limit_rps", rps, "rate_limit_burst", burst)
		serveErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		stop()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func eventDeliveries() (archive, notify utils.EventDelivery, err error) {
	if endpoint := os.Getenv("MINIO_ENDPOINT"); endpoint != "" {
		bucket := os.Getenv("MINIO_BUCKET")
		if bucket == "" {
			bucket = "user-audit"
		}
		secure := true
		if value := os.Getenv("MINIO_SECURE"); value != "" {
			secure, err = strconv.ParseBool(value)
			if err != nil {
				return nil, nil, fmt.Errorf("MINIO_SECURE must be a boolean")
			}
		}
		store, err := services.NewAuditArchive(endpoint, os.Getenv("MINIO_ACCESS_KEY"), os.Getenv("MINIO_SECRET_KEY"), bucket, secure)
		if err != nil {
			return nil, nil, err
		}
		archive = store.Store
	}
	if endpoint := os.Getenv("NOTIFICATION_WEBHOOK_URL"); endpoint != "" {
		webhook, err := services.NewWebhookNotifier(endpoint)
		if err != nil {
			return nil, nil, err
		}
		notify = webhook.Send
	}
	return archive, notify, nil
}

func positiveEnv(name string, fallback int) (int, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	number, err := strconv.Atoi(value)
	if err != nil || number <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return number, nil
}
