package utils

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"highload-service/models"
)

type EventDelivery func(context.Context, models.UserEvent) error

type EventWorker struct {
	mu     sync.Mutex
	closed bool
	queue  chan models.UserEvent
	done   chan struct{}
	cancel context.CancelFunc
}

func NewEventWorker(capacity int, logger *slog.Logger, archive, notify EventDelivery) *EventWorker {
	ctx, cancel := context.WithCancel(context.Background())
	worker := &EventWorker{
		queue:  make(chan models.UserEvent, capacity),
		done:   make(chan struct{}),
		cancel: cancel,
	}
	go func() {
		defer close(worker.done)
		for event := range worker.queue {
			if ctx.Err() != nil {
				return
			}
			fields := []any{"action", event.Action, "user_id", event.UserID, "occurred_at", event.OccurredAt}
			logger.Info("user audit", fields...)
			deliverEvent(ctx, logger, "audit archive", archive, event)
			if notify == nil {
				logger.Info("user notification (local)", fields...)
				continue
			}
			deliverEvent(ctx, logger, "webhook notification", notify, event)
		}
	}()
	return worker
}

func (w *EventWorker) Publish(event models.UserEvent) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return false
	}
	select {
	case w.queue <- event:
		return true
	default:
		return false
	}
}

func (w *EventWorker) Close(ctx context.Context) error {
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		close(w.queue)
	}
	w.mu.Unlock()
	defer w.cancel()

	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func deliverEvent(parent context.Context, logger *slog.Logger, stage string, deliver EventDelivery, event models.UserEvent) {
	if deliver == nil {
		return
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	if err := deliver(ctx, event); err != nil {
		logger.Error("user event delivery failed", "stage", stage, "action", event.Action, "user_id", event.UserID, "error", err)
	}
}
