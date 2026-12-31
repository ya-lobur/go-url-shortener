package handler

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/ya-lobur/go-url-shortener/internal/middleware"
	"github.com/ya-lobur/go-url-shortener/internal/model"
	"go.uber.org/zap"

	"github.com/ya-lobur/go-url-shortener/internal/config"
)

const maxRequestBodyBytes = 1 << 20 // 1 MiB after request decompression.

// Service provides URL shortening and resolution for the HTTP handlers.
type Service interface {
	Shorten(ctx context.Context, userID, originalURL string) (id string, created bool, err error)
	ShortenBatch(ctx context.Context, userID string, originalURLs []string) ([]string, error)
	Resolve(ctx context.Context, id string) (string, bool, error)
	ListUserURLs(ctx context.Context, userID string) ([]model.URLMapping, error)
}

type Handler struct {
	service Service
	pinger  DatabasePinger
	baseURL string
	logger  *zap.Logger
}

func New(service Service, pinger DatabasePinger, cfg config.HandlerConfig, logger *zap.Logger) http.Handler {
	h := &Handler{service: service, pinger: pinger, baseURL: strings.TrimRight(cfg.BaseURL, "/"), logger: logger}
	router := chi.NewRouter()
	router.Use(middleware.Authenticate(cfg.AuthSecret))
	router.Use(middleware.Gzip(logger))
	router.Use(middleware.LimitRequestBody(maxRequestBodyBytes))
	router.Post("/", h.shortenPlainText)
	router.Post("/api/shorten", h.shortenJSON)
	router.Post("/api/shorten/batch", h.shortenBatch)
	router.Get("/api/user/urls", h.listUserURLs)
	router.Get("/ping", h.ping)
	router.Get("/{id}", h.redirectToOriginalURL)
	router.NotFound(writeInvalidRoute)
	router.MethodNotAllowed(writeInvalidRoute)
	return router
}

func writeInvalidRoute(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "invalid method or path", http.StatusBadRequest)
}
