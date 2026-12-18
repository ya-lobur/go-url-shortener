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

	router := handler.New(nil, pinger, config.HandlerConfig{}, zap.NewNop())
	for _, status := range []int{http.StatusOK, http.StatusInternalServerError, http.StatusOK} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/ping", nil))
		require.Equal(t, status, recorder.Code)
	}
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
	require.Equal(t, http.StatusInternalServerError, recorder.Code)
}
