package handler_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/ya-lobur/go-url-shortener/internal/config"
	"github.com/ya-lobur/go-url-shortener/internal/handler"
	"github.com/ya-lobur/go-url-shortener/internal/middleware"
	"github.com/ya-lobur/go-url-shortener/internal/repository"
	"github.com/ya-lobur/go-url-shortener/internal/service"
)

func TestHandler_ShortenJSON(t *testing.T) {
	for _, tt := range []struct {
		name, body, contentType, baseURL, wantURL string
	}{
		{"basic", `{"url":"https://example.com/search?q=go&lang=en"}`, "application/json", "http://localhost:8080", "http://localhost:8080/abc123"},
		{"charset", `{"url":"https://example.com/search?q=go&lang=en"}`, "application/json; charset=utf-8", "http://localhost:8080", "http://localhost:8080/abc123"},
		{"custom_base", `{"url":"https://example.com/search?q=go&lang=en"}`, "application/json", "https://short.example:8443/links///", "https://short.example:8443/links/abc123"},
		{"extra_fields_and_whitespace", " {\"url\":\"https://example.com/search?q=go&lang=en\",\"extra\":true} \n\t", "application/json", "http://localhost:8080", "http://localhost:8080/abc123"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stub := &serviceStub{id: "abc123"}
			r := httptest.NewRequest(http.MethodPost, "/api/shorten", strings.NewReader(tt.body))
			r.Header.Set("Content-Type", tt.contentType)
			w := httptest.NewRecorder()
			handler.New(stub, config.HandlerConfig{BaseURL: tt.baseURL}, zap.NewNop()).ServeHTTP(w, r)

			require.Equal(t, http.StatusCreated, w.Code)
			assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
			expected, err := json.Marshal(map[string]string{"result": tt.wantURL})
			require.NoError(t, err)
			assert.JSONEq(t, string(expected), w.Body.String())
			assert.Equal(t, []string{"https://example.com/search?q=go&lang=en"}, stub.saved)
		})
	}
}

func TestHandler_InvalidShortenJSON(t *testing.T) {
	for _, tt := range []struct{ name, body string }{
		{"empty", ""},
		{"malformed", `{"url":`},
		{"wrong_field_type", `{"url":42}`},
		{"missing_url", `{}`},
		{"empty_url", `{"url":""}`},
		{"null_url", `{"url":null}`},
		{"null", `null`},
		{"array", `[]`},
		{"second_document", `{"url":"https://example.com"} {}`},
		{"trailing_garbage", `{"url":"https://example.com"} garbage`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stub := &serviceStub{id: "abc123"}
			r := httptest.NewRequest(http.MethodPost, "/api/shorten", strings.NewReader(tt.body))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			handler.New(stub, config.HandlerConfig{}, zap.NewNop()).ServeHTTP(w, r)
			assertBadRequest(t, w)
			assert.Empty(t, stub.saved)
		})
	}
}

func TestHandler_ShortenJSONContentType(t *testing.T) {
	for _, contentType := range []string{"", "text/plain", "application/json; charset"} {
		t.Run(contentType, func(t *testing.T) {
			stub := &serviceStub{}
			r := httptest.NewRequest(http.MethodPost, "/api/shorten", strings.NewReader(`{"url":"https://example.com"}`))
			r.Header.Set("Content-Type", contentType)
			w := httptest.NewRecorder()
			handler.New(stub, config.HandlerConfig{}, zap.NewNop()).ServeHTTP(w, r)
			assertBadRequest(t, w)
			assert.Empty(t, stub.saved)
		})
	}
}

func TestHandler_ShortenJSONBodyReadError(t *testing.T) {
	stub := &serviceStub{}
	r := httptest.NewRequest(http.MethodPost, "/api/shorten", nil)
	r.Header.Set("Content-Type", "application/json")
	r.Body = failingBody{}
	w := httptest.NewRecorder()
	handler.New(stub, config.HandlerConfig{}, zap.NewNop()).ServeHTTP(w, r)
	assertBadRequest(t, w)
	assert.Empty(t, stub.saved)
}

func TestHandler_ShortenJSONServiceError(t *testing.T) {
	for _, tt := range []struct {
		name     string
		err      error
		status   int
		logCount int
	}{
		{"invalid_url", service.ErrInvalidURL, http.StatusBadRequest, 0},
		{"internal", errors.New("storage failure"), http.StatusInternalServerError, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			core, logs := observer.New(zapcore.InfoLevel)
			stub := &serviceStub{err: tt.err}
			r := httptest.NewRequest(http.MethodPost, "/api/shorten", strings.NewReader(`{"url":"invalid"}`))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			handler.New(stub, config.HandlerConfig{}, zap.New(core)).ServeHTTP(w, r)
			assert.Equal(t, tt.status, w.Code)
			assert.Equal(t, []string{"invalid"}, stub.saved)
			require.Equal(t, tt.logCount, logs.Len())
			if tt.logCount > 0 {
				assert.Equal(t, tt.err.Error(), logs.All()[0].ContextMap()["error"])
			}
		})
	}
}

type jsonFailingWriter struct {
	*httptest.ResponseRecorder
	statuses []int
}

func (w *jsonFailingWriter) WriteHeader(status int) {
	w.statuses = append(w.statuses, status)
	w.ResponseRecorder.WriteHeader(status)
}

func (w *jsonFailingWriter) Write([]byte) (int, error) {
	return 0, errors.New("response write failure")
}

func TestHandler_ShortenJSONWriteError(t *testing.T) {
	core, logs := observer.New(zapcore.InfoLevel)
	r := httptest.NewRequest(http.MethodPost, "/api/shorten", strings.NewReader(`{"url":"https://example.com"}`))
	r.Header.Set("Content-Type", "application/json")
	w := &jsonFailingWriter{ResponseRecorder: httptest.NewRecorder()}
	handler.New(&serviceStub{id: "abc123"}, config.HandlerConfig{}, zap.New(core)).ServeHTTP(w, r)
	assert.Equal(t, []int{http.StatusCreated}, w.statuses)
	require.Equal(t, 1, logs.Len())
	assert.Equal(t, "response write failure", logs.All()[0].ContextMap()["error"])
}

func TestHandler_ShortenJSONRedirect(t *testing.T) {
	core, logs := observer.New(zapcore.InfoLevel)
	log := zap.New(core)
	h := middleware.RequestLogger(log)(handler.New(service.New(repository.NewMemoryStorage()), config.HandlerConfig{BaseURL: "https://short.example"}, log))
	for _, original := range []string{"https://practicum.yandex.ru", "https://example.com/search?q=go&lang=en"} {
		body, err := json.Marshal(map[string]string{"url": original})
		require.NoError(t, err)
		r := httptest.NewRequest(http.MethodPost, "/api/shorten", strings.NewReader(string(body)))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		require.Equal(t, http.StatusCreated, w.Code)
		var response struct {
			Result string `json:"result"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
		short, err := url.Parse(response.Result)
		require.NoError(t, err)
		assert.Equal(t, "short.example", short.Host)
		redirect := httptest.NewRecorder()
		h.ServeHTTP(redirect, httptest.NewRequest(http.MethodGet, short.Path, nil))
		assert.Equal(t, http.StatusTemporaryRedirect, redirect.Code)
		assert.Equal(t, original, redirect.Header().Get("Location"))
	}
	require.Equal(t, 4, logs.Len())
	assert.EqualValues(t, http.StatusCreated, logs.All()[0].ContextMap()["status"])
}

func TestHandler_ShortenJSONInvalidURL(t *testing.T) {
	h := handler.New(service.New(repository.NewMemoryStorage()), config.HandlerConfig{}, zap.NewNop())
	r := httptest.NewRequest(http.MethodPost, "/api/shorten", strings.NewReader(`{"url":"invalid"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	assertBadRequest(t, w)
}

func TestHandler_ShortenJSONInvalidMethod(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			stub := &serviceStub{}
			w := httptest.NewRecorder()
			handler.New(stub, config.HandlerConfig{}, zap.NewNop()).ServeHTTP(w, httptest.NewRequest(method, "/api/shorten", nil))
			assertBadRequest(t, w)
			assert.Empty(t, stub.saved)
		})
	}
}
