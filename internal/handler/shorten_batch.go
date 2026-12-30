package handler

import (
	"net/http"

	"github.com/ya-lobur/go-url-shortener/internal/middleware"
)

type shortenBatchRequestItem struct {
	CorrelationID string `json:"correlation_id"`
	OriginalURL   string `json:"original_url"`
}

type shortenBatchResponseItem struct {
	CorrelationID string `json:"correlation_id"`
	ShortURL      string `json:"short_url"`
}

func (h *Handler) shortenBatch(w http.ResponseWriter, r *http.Request) {
	var request []shortenBatchRequestItem
	if !readJSONRequest(w, r, &request) {
		return
	}
	if len(request) == 0 {
		http.Error(w, "URL batch must not be empty", http.StatusBadRequest)
		return
	}

	originalURLs := make([]string, len(request))
	for i, item := range request {
		if item.CorrelationID == "" {
			http.Error(w, "correlation_id is required", http.StatusBadRequest)
			return
		}
		originalURLs[i] = item.OriginalURL
	}

	ids, err := h.service.ShortenBatch(r.Context(), middleware.SessionFromContext(r.Context()).UserID, originalURLs)
	if err != nil {
		h.writeShortenError(w, err)
		return
	}

	response := make([]shortenBatchResponseItem, len(request))
	for i, item := range request {
		response[i] = shortenBatchResponseItem{
			CorrelationID: item.CorrelationID,
			ShortURL:      h.baseURL + "/" + ids[i],
		}
	}
	h.writeJSONResponse(w, http.StatusCreated, response)
}
