package handler

import (
	"net/http"

	"github.com/ya-lobur/go-url-shortener/internal/middleware"
	"go.uber.org/zap"
)

type userURLResponse struct {
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

func (h *Handler) listUserURLs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	session := middleware.SessionFromContext(r.Context())
	if session.ReplacedCookie || session.UserID == "" {
		http.Error(w, "invalid user session", http.StatusUnauthorized)
		return
	}

	mappings, err := h.service.ListUserURLs(r.Context(), session.UserID)
	if err != nil {
		h.logger.Info("Failed to list user URLs", zap.Error(err))
		http.Error(w, "cannot list user URLs", http.StatusInternalServerError)
		return
	}
	if len(mappings) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	response := make([]userURLResponse, len(mappings))
	for i, mapping := range mappings {
		response[i] = userURLResponse{
			ShortURL:    h.baseURL + "/" + mapping.ID,
			OriginalURL: mapping.OriginalURL,
		}
	}
	h.writeJSONResponse(w, http.StatusOK, response)
}
