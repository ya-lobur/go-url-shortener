package middleware

import (
	"compress/gzip"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"go.uber.org/zap"
)

// Gzip decodes gzip requests and negotiates gzip for JSON and HTML responses.
func Gzip(logger *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			encoding := strings.TrimSpace(strings.Join(r.Header.Values("Content-Encoding"), ","))
			switch {
			case strings.EqualFold(encoding, "gzip"):
				reader, err := gzip.NewReader(r.Body)
				if err != nil {
					http.Error(w, "invalid gzip request body", http.StatusBadRequest)
					return
				}
				defer reader.Close()

				r = r.Clone(r.Context())
				r.Body = reader
				r.ContentLength = -1
				r.Header.Del("Content-Encoding")
				r.Header.Del("Content-Length")
			case encoding != "":
				w.Header().Set("Accept-Encoding", "gzip")
				http.Error(w, "unsupported request content encoding", http.StatusUnsupportedMediaType)
				return
			}

			w.Header().Add("Vary", "Accept-Encoding")
			if r.Method == http.MethodHead || !acceptsGzip(r.Header.Values("Accept-Encoding")) {
				next.ServeHTTP(w, r)
				return
			}

			writer := &gzipResponseWriter{ResponseWriter: w}
			defer func() {
				if writer.compressor != nil {
					if err := writer.compressor.Close(); err != nil {
						logger.Error("Failed to finish gzip response", zap.Error(err))
					}
				}
			}()
			next.ServeHTTP(writer, r)
		})
	}
}

func acceptsGzip(values []string) bool {
	wildcardAllowed := false
	for _, value := range values {
		for _, item := range strings.Split(value, ",") {
			name, parameter, hasParameter := strings.Cut(item, ";")
			name = strings.TrimSpace(name)
			allowed := true
			if hasParameter {
				key, weight, ok := strings.Cut(parameter, "=")
				q, err := strconv.ParseFloat(strings.TrimSpace(weight), 64)
				allowed = ok && strings.EqualFold(strings.TrimSpace(key), "q") && err == nil && q > 0 && q <= 1
			}
			switch {
			case strings.EqualFold(name, "gzip"):
				return allowed
			case name == "*":
				wildcardAllowed = allowed

			}
		}

	}
	return wildcardAllowed
}

type gzipResponseWriter struct {
	http.ResponseWriter
	compressor  *gzip.Writer
	wroteHeader bool
}

func (w *gzipResponseWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	if status >= 100 && status < 200 && status != http.StatusSwitchingProtocols {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	w.wroteHeader = true

	header := w.Header()
	if canCompress(status, header) {
		header.Del("Content-Length")
		header.Set("Content-Encoding", "gzip")
		w.compressor = gzip.NewWriter(w.ResponseWriter)
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *gzipResponseWriter) Write(body []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.compressor != nil {
		return w.compressor.Write(body)
	}
	return w.ResponseWriter.Write(body)
}

func canCompress(status int, header http.Header) bool {
	switch status {
	case http.StatusSwitchingProtocols, http.StatusNoContent, http.StatusResetContent,
		http.StatusNotModified, http.StatusPartialContent:
		return false
	}
	if header.Get("Content-Encoding") != "" || header.Get("Content-Range") != "" {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(header.Get("Content-Type"))
	return err == nil && (mediaType == "application/json" || mediaType == "text/html")
}
