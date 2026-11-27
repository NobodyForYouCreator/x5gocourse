package handler

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

func requestLoggingMiddleware(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// capture status code and duration, generate request_id,
			// and write method, path, status, duration and request_id to slog.
			start := time.Now()
			writer := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			path := r.URL.Path
			next.ServeHTTP(writer, r)

			status := writer.Status()
			if status == 0 {
				status = http.StatusOK
			}

			logger.Info("HTTP request",
				slog.String("method", r.Method),
				slog.String("path", path),
				slog.Int("status", status),
				slog.Duration("duration", time.Since(start)),
				slog.String("request_id", middleware.GetReqID(r.Context())),
			)
		})
	}
}

func recoveryMiddleware(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			//recover from panic, log the incident and return a safe JSON 500 response.
			defer func() {
				if value := recover(); value != nil {
					logger.Error("HTTP panic",
						slog.Any("panic", value),
						slog.String("request_id", middleware.GetReqID(r.Context())),
					)

					if writer, ok := w.(middleware.WrapResponseWriter); ok && writer.Status() != 0 {
						return
					}

					writeError(w, http.StatusInternalServerError, "internal server error", "INTERNAL_ERROR")
				}
			}()

			next.ServeHTTP(w, r)
		})
	}
}
