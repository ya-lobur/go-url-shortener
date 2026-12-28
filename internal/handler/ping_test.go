package handler_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/ya-lobur/go-url-shortener/internal/config"
	"github.com/ya-lobur/go-url-shortener/internal/handler"
)

func TestPingChecksDatabaseOnEveryRequest(t *testing.T) {
	pinger := NewMockDatabasePinger(gomock.NewController(t))
	gomock.InOrder(
		pinger.EXPECT().PingContext(gomock.Any()).Return(nil),
		pinger.EXPECT().PingContext(gomock.Any()).Return(errors.New("connection lost")),
		pinger.EXPECT().PingContext(gomock.Any()).Return(nil),
	)

	core, logs := observer.New(zap.DebugLevel)
	router := handler.New(nil, pinger, config.HandlerConfig{}, zap.New(core))
	for _, status := range []int{http.StatusOK, http.StatusInternalServerError, http.StatusOK} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/ping", nil))
		require.Equal(t, status, recorder.Code)
		if status == http.StatusInternalServerError {
			require.Equal(t, "database is unavailable\n", recorder.Body.String())
		}
	}
	entries := logs.All()
	require.Len(t, entries, 1)
	require.Equal(t, zap.ErrorLevel, entries[0].Level)
	require.Equal(t, "Failed to ping database", entries[0].Message)
	require.Equal(t, "connection lost", entries[0].ContextMap()["error"])
}

func TestPingUsesRequestContext(t *testing.T) {
	pinger := NewMockDatabasePinger(gomock.NewController(t))
	pinger.EXPECT().PingContext(gomock.Any()).DoAndReturn(func(ctx context.Context) error {
		_, hasDeadline := ctx.Deadline()
		require.True(t, hasDeadline)
		require.ErrorIs(t, ctx.Err(), context.Canceled)
		return ctx.Err()
	})

	router := handler.New(nil, pinger, config.HandlerConfig{}, zap.NewNop())
	request := httptest.NewRequest(http.MethodGet, "/ping", nil)
	ctx, cancel := context.WithCancel(request.Context())
	cancel()
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request.WithContext(ctx))
	require.Equal(t, http.StatusInternalServerError, recorder.Code)
}

func TestPingWithoutDatabase(t *testing.T) {
	router := handler.New(nil, nil, config.HandlerConfig{}, zap.NewNop())
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/ping", nil))
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Empty(t, recorder.Body.String())
}
