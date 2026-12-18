package handler

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

func (h *Handler) redirectToOriginalURL(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	// chi routes by RawPath when present; otherwise the parameter is already decoded.
	if r.URL.RawPath != "" {
		decoded, err := url.PathUnescape(id)
		if err != nil {
			writeInvalidRoute(w, r)
			return
		}
		id = decoded
	}
	if strings.Contains(id, "/") {
		writeInvalidRoute(w, r)
		return
	}
	originalURL, ok, err := h.service.Resolve(r.Context(), id)
	if err != nil {
		h.logger.Info("Failed to resolve URL", zap.Error(err))
		http.Error(w, "cannot resolve URL", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(w, "unknown URL identifier", http.StatusBadRequest)
		return
	}

	w.Header().Set("Location", originalURL)
	w.WriteHeader(http.StatusTemporaryRedirect)
}
