package httpapi

import (
	"log/slog"
	"net/http"
	"runtime/debug"
)

func Recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if recovered := recover(); recovered != nil {
					if logger != nil {
						logger.Error("HTTP 处理发生 panic",
							"panic", recovered,
							"path", r.URL.Path,
							"stack", string(debug.Stack()),
						)
					}
					WriteError(w, http.StatusInternalServerError, 500, "服务器内部错误")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
