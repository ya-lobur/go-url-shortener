package handler

import (
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/ya-lobur/go-url-shortener/internal/service"
	"go.uber.org/zap"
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

	id, err := h.service.Shorten(r.Context(), string(body))
	status := http.StatusCreated
	if errors.Is(err, service.ErrURLAlreadyExists) {
		status = http.StatusConflict
	} else if err != nil {
		h.writeShortenError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(status)
	if _, err := io.WriteString(w, h.baseURL+"/"+id); err != nil {
		h.logger.Info("Failed to write shortened URL", zap.Error(err))
	}
}
