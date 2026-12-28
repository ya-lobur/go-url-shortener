package handler_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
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
			stub := &serviceStub{id: "abc123", created: true}
			r := httptest.NewRequest(http.MethodPost, "/api/shorten", strings.NewReader(tt.body))
			r.Header.Set("Content-Type", tt.contentType)
			w := httptest.NewRecorder()
			handler.New(stub, nil, config.HandlerConfig{BaseURL: tt.baseURL}, zap.NewNop()).ServeHTTP(w, r)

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
			handler.New(stub, nil, config.HandlerConfig{}, zap.NewNop()).ServeHTTP(w, r)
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
			handler.New(stub, nil, config.HandlerConfig{}, zap.NewNop()).ServeHTTP(w, r)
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
	handler.New(stub, nil, config.HandlerConfig{}, zap.NewNop()).ServeHTTP(w, r)
	assertBadRequest(t, w)
	assert.Empty(t, stub.saved)
}

func TestHandler_RequestBodyLimit(t *testing.T) {
	const limit = 1 << 20
	const originalURL = "https://example.com/"
	const jsonBody = `{"url":"` + originalURL + `"}`
	const invalidJSONBody = `{"url":!`
	for _, route := range []struct {
		name, method, path, contentType, prefix, padding string
		atLimitStatus                                    int
	}{
		{"plain_text", http.MethodPost, "/", "text/plain", originalURL, "a", http.StatusCreated},
		{"json_with_trailing_whitespace", http.MethodPost, "/api/shorten", "application/json", jsonBody, " ", http.StatusCreated},
		{"malformed_json", http.MethodPost, "/api/shorten", "application/json", invalidJSONBody, " ", http.StatusBadRequest},
		{"redirect", http.MethodGet, "/abc123", "", "", "a", http.StatusTemporaryRedirect},
	} {
		for _, size := range []struct {
			name   string
			bytes  int
			status int
		}{
			{"at_limit", limit, route.atLimitStatus},
			{"over_limit", limit + 1, http.StatusRequestEntityTooLarge},
		} {
			body := []byte(route.prefix + strings.Repeat(route.padding, size.bytes-len(route.prefix)))
			for _, encoding := range []string{"identity", "gzip"} {
				t.Run(route.name+"/"+size.name+"/"+encoding, func(t *testing.T) {
					var reader io.Reader = bytes.NewReader(body)
					if encoding == "gzip" {
						reader = bytes.NewReader(gzipBody(t, body))
					} else {
						reader = io.NopCloser(reader) // Exercise requests with unknown Content-Length.
					}
					r := httptest.NewRequest(route.method, route.path, reader)
					r.Header.Set("Content-Type", route.contentType)
					if encoding == "gzip" {
						r.Header.Set("Content-Encoding", encoding)
					}
					w := httptest.NewRecorder()
					stub := &serviceStub{id: "abc123", created: true, original: originalURL, found: true}
					handler.New(stub, nil, config.HandlerConfig{}, zap.NewNop()).ServeHTTP(w, r)

					assert.Equal(t, size.status, w.Code)
					if size.status == http.StatusCreated {
						assert.Len(t, stub.saved, 1)
					} else {
						assert.Empty(t, stub.saved)
					}
					if size.status == http.StatusTemporaryRedirect {
						assert.Equal(t, originalURL, w.Header().Get("Location"))
						assert.Equal(t, []string{"abc123"}, stub.lookedUp)
					} else {
						assert.Empty(t, stub.lookedUp)
					}
				})
			}
		}
	}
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
			handler.New(stub, nil, config.HandlerConfig{}, zap.New(core)).ServeHTTP(w, r)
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
	handler.New(&serviceStub{id: "abc123", created: true}, nil, config.HandlerConfig{}, zap.New(core)).ServeHTTP(w, r)
	assert.Equal(t, []int{http.StatusCreated}, w.statuses)
	require.Equal(t, 1, logs.Len())
	assert.Equal(t, "response write failure", logs.All()[0].ContextMap()["error"])
}

func TestHandler_ShortenJSONRedirect(t *testing.T) {
	const original = "https://example.com/search?q=go&lang=en"
	body, err := json.Marshal(map[string]string{"url": original})
	require.NoError(t, err)
	compressed := gzipBody(t, body)

	for _, tt := range []struct {
		name            string
		contentEncoding string
		acceptEncoding  []string
		wantEncoding    string
	}{
		{name: "plain"},
		{name: "gzip_request", contentEncoding: "gzip"},
		{name: "gzip_response", acceptEncoding: []string{"gzip"}, wantEncoding: "gzip"},
		{name: "gzip_both_ways", contentEncoding: "GZip", acceptEncoding: []string{"br", "GZip;q=0.5"}, wantEncoding: "gzip"},
		{name: "wildcard", acceptEncoding: []string{"br, *;q=0.5"}, wantEncoding: "gzip"},
		{name: "gzip_disabled", acceptEncoding: []string{"*;q=1, gzip;q=0"}},
		{name: "different_encoding", acceptEncoding: []string{"x-gzip"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			core, logs := observer.New(zapcore.InfoLevel)
			log := zap.New(core)
			h := middleware.RequestLogger(log)(handler.New(service.New(repository.NewMemoryStorage()), nil, config.HandlerConfig{BaseURL: "https://short.example"}, log))
			requestBody := body
			if tt.contentEncoding != "" {
				requestBody = compressed
			}
			r := httptest.NewRequest(http.MethodPost, "/api/shorten", bytes.NewReader(requestBody))
			r.Header.Set("Content-Type", "application/json")
			if tt.contentEncoding != "" {
				r.Header.Set("Content-Encoding", tt.contentEncoding)
			}
			for _, line := range tt.acceptEncoding {
				r.Header.Add("Accept-Encoding", line)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			require.Equal(t, http.StatusCreated, w.Code)
			require.Equal(t, tt.wantEncoding, w.Header().Get("Content-Encoding"))
			assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
			assert.Contains(t, w.Header().Values("Vary"), "Accept-Encoding")
			wireSize := w.Body.Len()
			var reader io.Reader = w.Body
			if tt.wantEncoding == "gzip" {
				zr, err := gzip.NewReader(reader)
				require.NoError(t, err)
				defer zr.Close()
				reader = zr
			}
			responseBody, err := io.ReadAll(reader)
			require.NoError(t, err)
			var response struct {
				Result string `json:"result"`
			}
			require.NoError(t, json.Unmarshal(responseBody, &response))
			short, err := url.Parse(response.Result)
			require.NoError(t, err)
			assert.Equal(t, "short.example", short.Host)
			expected, err := json.Marshal(map[string]string{"result": response.Result})
			require.NoError(t, err)
			assert.Equal(t, expected, responseBody)

			redirect := httptest.NewRecorder()
			redirectRequest := httptest.NewRequest(http.MethodGet, short.Path, nil)
			redirectRequest.Header.Set("Accept-Encoding", "gzip")
			h.ServeHTTP(redirect, redirectRequest)
			assert.Equal(t, http.StatusTemporaryRedirect, redirect.Code)
			assert.Equal(t, original, redirect.Header().Get("Location"))
			assert.Empty(t, redirect.Header().Get("Content-Encoding"))
			assert.Empty(t, redirect.Body.String())
			require.Equal(t, 2, logs.Len())
			assert.EqualValues(t, http.StatusCreated, logs.All()[0].ContextMap()["status"])
			assert.EqualValues(t, wireSize, logs.All()[0].ContextMap()["size"])
		})
	}
}

func TestHandler_ShortenJSONInvalidContentEncoding(t *testing.T) {
	body := []byte(`{"url":"https://example.com"}`)
	corrupt := gzipBody(t, body)
	corrupt[len(corrupt)-8] ^= 1 // Invalidate the CRC32 in the gzip trailer.
	for _, tt := range []struct {
		name, encoding string
		body           []byte
		status         int
	}{
		{"invalid_gzip_header", "gzip", body, http.StatusBadRequest},
		{"invalid_gzip_checksum", "gzip", corrupt, http.StatusBadRequest},
		{"unsupported_encoding", "br", body, http.StatusUnsupportedMediaType},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stub := &serviceStub{id: "abc123"}
			r := httptest.NewRequest(http.MethodPost, "/api/shorten", bytes.NewReader(tt.body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Content-Encoding", tt.encoding)
			r.Header.Set("Accept-Encoding", "gzip")
			w := httptest.NewRecorder()
			handler.New(stub, nil, config.HandlerConfig{}, zap.NewNop()).ServeHTTP(w, r)

			assert.Equal(t, tt.status, w.Code)
			assert.Empty(t, w.Header().Get("Content-Encoding"))
			assert.Empty(t, stub.saved)
			if tt.status == http.StatusUnsupportedMediaType {
				assert.Equal(t, "gzip", w.Header().Get("Accept-Encoding"))
			}
		})
	}
}

func gzipBody(t *testing.T, body []byte) []byte {
	t.Helper()
	var compressed bytes.Buffer
	zw := gzip.NewWriter(&compressed)
	_, err := zw.Write(body)
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	return compressed.Bytes()
}

func TestHandler_ShortenJSONInvalidURL(t *testing.T) {
	h := handler.New(service.New(repository.NewMemoryStorage()), nil, config.HandlerConfig{}, zap.NewNop())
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
			handler.New(stub, nil, config.HandlerConfig{}, zap.NewNop()).ServeHTTP(w, httptest.NewRequest(method, "/api/shorten", nil))
			assertBadRequest(t, w)
			assert.Empty(t, stub.saved)
		})
	}
}

func TestHandler_ShortenDuplicates(t *testing.T) {
	file, err := repository.NewFileStorage(filepath.Join(t.TempDir(), "urls.json"))
	require.NoError(t, err)
	for _, backend := range []struct {
		name    string
		storage service.Storage
	}{
		{"memory", repository.NewMemoryStorage()},
		{"file", file},
	} {
		t.Run(backend.name, func(t *testing.T) {
			const baseURL = "https://short.example"
			const oldURL = "https://example.com/old"
			const jsonURL = "https://example.com/json"
			const newURL = "https://example.com/new"
			h := handler.New(service.New(backend.storage), nil, config.HandlerConfig{BaseURL: baseURL}, zap.NewNop())
			post := func(path, contentType, body string) *httptest.ResponseRecorder {
				r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
				r.Header.Set("Content-Type", contentType)
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				return w
			}

			created := post("/", "text/plain", oldURL)
			require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
			oldShortURL := created.Body.String()
			require.NotEmpty(t, oldShortURL)
			conflict := post("/api/shorten", "application/json", fmt.Sprintf(`{"url":%q}`, oldURL))
			require.Equal(t, http.StatusConflict, conflict.Code, conflict.Body.String())
			require.JSONEq(t, fmt.Sprintf(`{"result":%q}`, oldShortURL), conflict.Body.String())

			created = post("/api/shorten", "application/json", fmt.Sprintf(`{"url":%q}`, jsonURL))
			require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
			var result struct {
				ShortURL string `json:"result"`
			}
			require.NoError(t, json.Unmarshal(created.Body.Bytes(), &result))
			require.NotEmpty(t, result.ShortURL)
			conflict = post("/", "text/plain", jsonURL)
			require.Equal(t, http.StatusConflict, conflict.Code, conflict.Body.String())
			require.Equal(t, result.ShortURL, conflict.Body.String())

			batch := post("/api/shorten/batch", "application/json", fmt.Sprintf(`[
				{"correlation_id":"3","original_url":%q},
				{"correlation_id":"1","original_url":%q},
				{"correlation_id":"2","original_url":%q}
			]`, newURL, oldURL, newURL))
			require.Equal(t, http.StatusCreated, batch.Code, batch.Body.String())
			type batchItem struct {
				CorrelationID string `json:"correlation_id"`
				ShortURL      string `json:"short_url"`
			}
			var items []batchItem
			require.NoError(t, json.Unmarshal(batch.Body.Bytes(), &items))
			require.Len(t, items, 3)
			newShortURL := items[0].ShortURL
			require.NotEmpty(t, newShortURL)
			require.NotEqual(t, oldShortURL, newShortURL)
			require.Equal(t, []batchItem{{"3", newShortURL}, {"1", oldShortURL}, {"2", newShortURL}}, items)

			conflict = post("/", "text/plain", newURL)
			require.Equal(t, http.StatusConflict, conflict.Code, conflict.Body.String())
			require.Equal(t, newShortURL, conflict.Body.String())
		})
	}
}

func TestHandler_ShortenBatchRedirects(t *testing.T) {
	file, err := repository.NewFileStorage(filepath.Join(t.TempDir(), "urls.json"))
	require.NoError(t, err)
	for _, backend := range []struct {
		name    string
		storage service.Storage
	}{
		{"memory", repository.NewMemoryStorage()},
		{"file", file},
	} {
		t.Run(backend.name, func(t *testing.T) {
			const baseURL = "https://short.example"
			h := handler.New(service.New(backend.storage), nil, config.HandlerConfig{BaseURL: baseURL}, zap.NewNop())

			for i := range 8 {
				t.Run(fmt.Sprint(i), func(t *testing.T) {
					t.Parallel()
					firstURL := fmt.Sprintf("https://example.com/articles/%d", i)
					secondURL := fmt.Sprintf("https://example.com/courses/%d?topic=go&lesson=12", i)
					body := fmt.Appendf(nil, `[{"correlation_id":"link-2","original_url":%q},{"correlation_id":"link-1","original_url":%q}]`, firstURL, secondURL)
					useGzip := i%2 == 1
					if useGzip {
						body = gzipBody(t, body)
					}

					r := httptest.NewRequest(http.MethodPost, "/api/shorten/batch", bytes.NewReader(body))
					r.Header.Set("Content-Type", "application/json; charset=utf-8")
					if useGzip {
						r.Header.Set("Content-Encoding", "gzip")
						r.Header.Set("Accept-Encoding", "gzip")
					}
					w := httptest.NewRecorder()
					h.ServeHTTP(w, r)
					require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
					require.Equal(t, "application/json", w.Header().Get("Content-Type"))
					var reader io.Reader = w.Body
					if useGzip {
						require.Equal(t, "gzip", w.Header().Get("Content-Encoding"))
						zr, err := gzip.NewReader(reader)
						require.NoError(t, err)
						defer zr.Close()
						reader = zr
					}
					var response []struct {
						CorrelationID string `json:"correlation_id"`
						ShortURL      string `json:"short_url"`
					}
					require.NoError(t, json.NewDecoder(reader).Decode(&response))
					require.Len(t, response, 2)
					require.Equal(t, "link-2", response[0].CorrelationID)
					require.Equal(t, "link-1", response[1].CorrelationID)
					require.NotEqual(t, response[0].ShortURL, response[1].ShortURL)
					for i, originalURL := range []string{firstURL, secondURL} {
						path, ok := strings.CutPrefix(response[i].ShortURL, baseURL)
						require.True(t, ok)
						redirect := httptest.NewRecorder()
						h.ServeHTTP(redirect, httptest.NewRequest(http.MethodGet, path, nil))
						require.Equal(t, http.StatusTemporaryRedirect, redirect.Code)
						require.Equal(t, originalURL, redirect.Header().Get("Location"))
					}
				})
			}
		})
	}
}

func TestHandler_ShortenBatchInvalidRequest(t *testing.T) {
	h := handler.New(service.New(repository.NewMemoryStorage()), nil, config.HandlerConfig{}, zap.NewNop())
	for _, tt := range []struct{ name, body string }{
		{"empty_batch", `[]`},
		{"null_batch", `null`},
		{"null_item", `[null]`},
		{"missing_correlation_id", `[{"original_url":"https://example.com"}]`},
		{"non_string_correlation_id", `[{"correlation_id":1,"original_url":"https://example.com"}]`},
		{"invalid_url", `[{"correlation_id":"one","original_url":"https://example.com"},{"correlation_id":"two","original_url":"/relative"}]`},
		{"second_json_value", `[{"correlation_id":"one","original_url":"https://example.com"}] {}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/shorten/batch", strings.NewReader(tt.body))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			assertBadRequest(t, w)
		})
	}
}
