package main

import (
	"log/slog"
	"net/http"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/files"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/information"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/oauth"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/system"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/media"
	"github.com/go-chi/chi/v5"
)

// AppRouterDependencies 汇总生产服务与路由契约测试共用的装配依赖。
type AppRouterDependencies struct {
	Logger             *slog.Logger
	AllowedHosts       []string
	CORSAllowedOrigins []string
	TrustedProxyIPs    string
	Health             *httpapi.HealthHandler
	MediaRoot          string
	OAuth              *oauth.Handler
	System             *system.Handler
	Information        *information.Handler
	Files              *files.Handler
}

// AppRouter 同时暴露真实 chi 路由与注册元数据，避免维护第二套路由表。
type AppRouter struct {
	Handler http.Handler
	Router  *chi.Mux
	Routes  *httpapi.RouteRegistry
}

// NewAppRouter 统一装配生产路由和测试路由，所有业务路由都经 RouteRegistry 注册。
func NewAppRouter(deps AppRouterDependencies) *AppRouter {
	if deps.OAuth == nil || deps.System == nil || deps.Information == nil || deps.Files == nil {
		panic("NewAppRouter 需要完整模块处理器")
	}
	router := httpapi.NewRouter(httpapi.RouterDeps{
		Logger:             deps.Logger,
		AllowedHosts:       deps.AllowedHosts,
		CORSAllowedOrigins: deps.CORSAllowedOrigins,
		Health:             deps.Health,
	})
	routes := httpapi.NewRouteRegistry(router)
	deps.OAuth.RegisterRoutes(routes)
	deps.System.RegisterRoutes(routes)
	deps.Information.RegisterRoutes(routes)
	deps.Files.WithTrustedProxyIPs(deps.TrustedProxyIPs)
	deps.Files.RegisterRoutes(routes)
	router.Handle("/media/*", media.NewStaticHandler(deps.MediaRoot))
	return &AppRouter{Handler: router, Router: router, Routes: routes}
}
