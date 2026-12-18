package handler

import (
	"errors"
	"io"
	"mime"
	"net/http"

	"go.uber.org/zap"

	"github.com/ya-lobur/go-url-shortener/internal/service"
)

func (h *Handler) shortenPlainText(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "text/plain" {
		http.Error(w, "expected text/plain", http.StatusBadRequest)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "cannot read request body", http.StatusBadRequest)
		return
	}

	originalURL := string(body)
	id, err := h.service.Shorten(r.Context(), originalURL)
	if err != nil {
		if errors.Is(err, service.ErrInvalidURL) {
			http.Error(w, "invalid URL", http.StatusBadRequest)
		} else {
			h.logger.Info("Failed to shorten URL", zap.Error(err))
			http.Error(w, "cannot shorten URL", http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusCreated)
	if _, err := io.WriteString(w, h.baseURL+"/"+id); err != nil {
		h.logger.Info("Failed to write shortened URL", zap.Error(err))
	}
}
