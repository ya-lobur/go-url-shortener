package handler

import (
	"context"
	"net/http"
	"time"

	"go.uber.org/zap"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=ping.go -destination=ping_mock_test.go -package=handler_test

// DatabasePinger checks whether the database connection is usable.
type DatabasePinger interface {
	PingContext(context.Context) error
}

const pingTimeout = time.Second

func (h *Handler) ping(w http.ResponseWriter, r *http.Request) {
	if h.pinger == nil {
		w.WriteHeader(http.StatusOK)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), pingTimeout)
	defer cancel()
	if err := h.pinger.PingContext(ctx); err != nil {
		h.logger.Error("Failed to ping database", zap.Error(err))
		http.Error(w, "database is unavailable", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}
