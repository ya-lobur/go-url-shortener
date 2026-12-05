package handler

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/ya-lobur/go-url-shortener/internal/middleware"
	"go.uber.org/zap"

	"github.com/ya-lobur/go-url-shortener/internal/config"
)

// Service provides URL shortening and resolution for the HTTP handlers.
type Service interface {
	Shorten(string) (string, error)
	Resolve(string) (string, bool)
}

type Handler struct {
	service Service
	baseURL string
	logger  *zap.Logger
}

func New(service Service, cfg config.HandlerConfig, logger *zap.Logger) http.Handler {
	h := &Handler{service: service, baseURL: strings.TrimRight(cfg.BaseURL, "/"), logger: logger}
	router := chi.NewRouter()
	router.Use(middleware.Gzip(logger))
	router.Post("/", h.shortenPlainText)
	router.Post("/api/shorten", h.shortenJSON)
	router.Get("/{id}", h.redirectToOriginalURL)
	router.NotFound(writeInvalidRoute)
	router.MethodNotAllowed(writeInvalidRoute)
	return router
}

func writeInvalidRoute(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "invalid method or path", http.StatusBadRequest)
}
