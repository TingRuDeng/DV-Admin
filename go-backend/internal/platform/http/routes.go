package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
)

// RouteMeta 记录单个业务路由的认证、权限与契约元数据。
type RouteMeta struct {
	Method       string
	Path         string
	AuthRequired bool
	Permission   string
	ContractKey  string
	OperationID  string
}

// RouteRegistry 是 chi 路由的极薄元数据包装层，仅记录元数据并调用 chi 原生注册方法。
type RouteRegistry struct {
	router chi.Router
	mu     sync.Mutex
	routes []RouteMeta
	seen   map[string]struct{}
}

func NewRouteRegistry(router chi.Router) *RouteRegistry {
	if router == nil {
		panic("RouteRegistry 需要非空 chi.Router")
	}
	return &RouteRegistry{
		router: router,
		seen:   make(map[string]struct{}),
	}
}

func (r *RouteRegistry) Get(
	path, operationID, contractKey string,
	authRequired bool,
	permission string,
	handler http.HandlerFunc,
	middlewares ...func(http.Handler) http.Handler,
) {
	r.Handle(http.MethodGet, path, operationID, contractKey, authRequired, permission, handler, middlewares...)
}

func (r *RouteRegistry) Post(
	path, operationID, contractKey string,
	authRequired bool,
	permission string,
	handler http.HandlerFunc,
	middlewares ...func(http.Handler) http.Handler,
) {
	r.Handle(http.MethodPost, path, operationID, contractKey, authRequired, permission, handler, middlewares...)
}

func (r *RouteRegistry) Put(
	path, operationID, contractKey string,
	authRequired bool,
	permission string,
	handler http.HandlerFunc,
	middlewares ...func(http.Handler) http.Handler,
) {
	r.Handle(http.MethodPut, path, operationID, contractKey, authRequired, permission, handler, middlewares...)
}

func (r *RouteRegistry) Patch(
	path, operationID, contractKey string,
	authRequired bool,
	permission string,
	handler http.HandlerFunc,
	middlewares ...func(http.Handler) http.Handler,
) {
	r.Handle(http.MethodPatch, path, operationID, contractKey, authRequired, permission, handler, middlewares...)
}

func (r *RouteRegistry) Delete(
	path, operationID, contractKey string,
	authRequired bool,
	permission string,
	handler http.HandlerFunc,
	middlewares ...func(http.Handler) http.Handler,
) {
	r.Handle(http.MethodDelete, path, operationID, contractKey, authRequired, permission, handler, middlewares...)
}

// Handle 校验元数据一致性并委托 chi 原生 Method 注册，重复路由直接终止启动。
func (r *RouteRegistry) Handle(
	method, path, operationID, contractKey string,
	authRequired bool,
	permission string,
	handler http.Handler,
	middlewares ...func(http.Handler) http.Handler,
) {
	method = strings.ToUpper(strings.TrimSpace(method))
	path = strings.TrimSpace(path)
	operationID = strings.TrimSpace(operationID)
	permission = strings.TrimSpace(permission)
	if handler == nil {
		panic(fmt.Sprintf("路由 %s %s 缺少处理函数", method, path))
	}
	if !strings.HasPrefix(path, "/api/v1/") {
		panic(fmt.Sprintf("业务路由路径必须以 /api/v1/ 开头: %s %s", method, path))
	}
	if operationID == "" {
		panic(fmt.Sprintf("路由 %s %s 缺少 operationID", method, path))
	}
	if permission != "" && !authRequired {
		panic(fmt.Sprintf("路由 %s %s 声明了权限码但未要求认证", method, path))
	}
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		panic(fmt.Sprintf("不支持的业务 HTTP 方法: %s %s", method, path))
	}
	key := method + " " + path
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.seen[key]; exists {
		panic(fmt.Sprintf("重复注册业务路由: %s", key))
	}
	chain := chi.Chain(middlewares...).Handler(handler)
	r.router.Method(method, path, chain)
	r.seen[key] = struct{}{}
	r.routes = append(r.routes, RouteMeta{
		Method:       method,
		Path:         path,
		AuthRequired: authRequired,
		Permission:   permission,
		ContractKey:  strings.TrimSpace(contractKey),
		OperationID:  operationID,
	})
}

// Routes 返回注册元数据快照，供契约测试与诊断读取。
func (r *RouteRegistry) Routes() []RouteMeta {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]RouteMeta, len(r.routes))
	copy(result, r.routes)
	return result
}
