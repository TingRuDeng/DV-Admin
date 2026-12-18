package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type RouterDeps struct {
	Logger             *slog.Logger
	AllowedHosts       []string
	CORSAllowedOrigins []string
	Health             *HealthHandler
}

func NewRouter(deps RouterDeps) *chi.Mux {
	router := chi.NewRouter()
	router.Use(Recoverer(deps.Logger))
	allowedHosts := deps.AllowedHosts
	if allowedHosts == nil {
		allowedHosts = []string{"localhost", "127.0.0.1"}
	}
	router.Use(AllowedHosts(allowedHosts))
	router.Use(CORS(deps.CORSAllowedOrigins))
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		WriteError(w, http.StatusNotFound, http.StatusNotFound, "资源不存在")
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		WriteError(w, http.StatusMethodNotAllowed, http.StatusMethodNotAllowed, "请求方法不允许")
	})
	if deps.Health != nil {
		router.Get("/health", deps.Health.Health)
		router.Get("/health/live", deps.Health.Live)
		router.Get("/health/ready", deps.Health.Ready)
	}
	router.Handle("/*", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		WriteError(w, http.StatusNotFound, http.StatusNotFound, "资源不存在")
	}))
	return router
}
