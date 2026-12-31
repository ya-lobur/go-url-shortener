package handler

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"go.uber.org/zap"

	"github.com/ya-lobur/go-url-shortener/internal/middleware"
	"github.com/ya-lobur/go-url-shortener/internal/service"
)

type shortenJSONRequest struct {
	URL string `json:"url"`
}

type shortenJSONResponse struct {
	Result string `json:"result"`
}

func (h *Handler) shortenJSON(w http.ResponseWriter, r *http.Request) {
	var request shortenJSONRequest
	if !readJSONRequest(w, r, &request) {
		return
	}

	if request.URL == "" {
		http.Error(w, "url is required", http.StatusBadRequest)
		return
	}

	id, created, err := h.service.Shorten(r.Context(), middleware.SessionFromContext(r.Context()).UserID, request.URL)
	if err != nil {
		h.writeShortenError(w, err)
		return
	}
	status := http.StatusCreated
	if !created {
		status = http.StatusConflict
	}
	h.writeJSONResponse(w, status, shortenJSONResponse{Result: h.baseURL + "/" + id})
}

func readJSONRequest(w http.ResponseWriter, r *http.Request, dst any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		http.Error(w, "expected application/json", http.StatusBadRequest)
		return false
	}

	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(dst); err != nil {
		http.Error(w, "invalid request JSON", http.StatusBadRequest)
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		http.Error(w, "expected one JSON value", http.StatusBadRequest)
		return false
	}
	return true
}

func (h *Handler) writeShortenError(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrInvalidURL) {
		http.Error(w, "invalid URL", http.StatusBadRequest)
		return
	}
	h.logger.Info("Failed to shorten URL", zap.Error(err))
	http.Error(w, "cannot shorten URL", http.StatusInternalServerError)
}

func (h *Handler) writeJSONResponse(w http.ResponseWriter, status int, response any) {
	body, err := json.Marshal(response)
	if err != nil {
		h.logger.Info("Failed to encode JSON response", zap.Error(err))
		http.Error(w, "cannot encode response", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		h.logger.Info("Failed to write JSON response", zap.Error(err))
	}
}
