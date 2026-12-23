package system

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	service            *Service
	authenticator      auth.TokenAuthenticator
	permissions        auth.PermissionMiddleware
	auditMiddleware    func(http.Handler) http.Handler
	clientErrorLimiter ClientErrorLimiter
	clientErrorLogger  *slog.Logger
	noticeHub          *NoticeStreamHub
	noticeHeartbeat    time.Duration
}

func NewHandler(service *Service, authenticator auth.TokenAuthenticator) *Handler {
	return &Handler{
		service:            service,
		authenticator:      authenticator,
		permissions:        auth.PermissionMiddleware{Evaluator: service},
		clientErrorLimiter: NewMemoryClientErrorLimiter(),
		clientErrorLogger:  slog.Default(),
		noticeHub:          NewNoticeStreamHub(),
		noticeHeartbeat:    defaultNoticeStreamHeartbeat,
	}
}

func (h *Handler) WithNoticeStream(hub *NoticeStreamHub, heartbeat time.Duration) *Handler {
	if hub != nil {
		h.noticeHub = hub
	}
	if heartbeat > 0 {
		h.noticeHeartbeat = heartbeat
	}
	return h
}

// WithAudit 挂载写请求审计中间件，保持 RequireAuth -> audit -> RequirePerm 顺序。
func (h *Handler) WithAudit(middleware func(http.Handler) http.Handler) *Handler {
	h.auditMiddleware = middleware
	return h
}

// WithClientError 挂载前端异常上报的限流器与结构化日志器。
func (h *Handler) WithClientError(limiter ClientErrorLimiter, logger *slog.Logger) *Handler {
	if limiter != nil {
		h.clientErrorLimiter = limiter
	}
	if logger != nil {
		h.clientErrorLogger = logger
	}
	return h
}

func (h *Handler) middlewares(permission string) []func(http.Handler) http.Handler {
	middlewares := []func(http.Handler) http.Handler{
		auth.RequireAuth(h.authenticator),
	}
	if h.auditMiddleware != nil {
		middlewares = append(middlewares, h.auditMiddleware)
	}
	return append(middlewares, h.permissions.RequirePerm(permission))
}

func (h *Handler) RegisterRoutes(routes *httpapi.RouteRegistry) {
	h.registerDepartmentRoutes(routes)
	h.registerMenuRoutes(routes)
	h.registerRoleRoutes(routes)
	h.registerUserRoutes(routes)
	h.registerLogRoutes(routes)
	h.registerClientErrorRoutes(routes)
	h.registerNoticeRoutes(routes)
}

func (h *Handler) registerDepartmentRoutes(routes *httpapi.RouteRegistry) {
	routes.Get("/api/v1/system/departments/", "listDepartments", "depts_tree", true, "system:departments:query", h.listDepartments, h.middlewares("system:departments:query")...)
	routes.Get("/api/v1/system/departments/options", "listDepartmentOptionsNoSlash", "", true, "system:departments:query", h.listDepartmentOptions, h.middlewares("system:departments:query")...)
	routes.Get("/api/v1/system/departments/options/", "listDepartmentOptions", "", true, "system:departments:query", h.listDepartmentOptions, h.middlewares("system:departments:query")...)
	routes.Get("/api/v1/system/departments/{id}/", "getDepartment", "", true, "system:departments:query", h.getDepartment, h.middlewares("system:departments:query")...)
	routes.Post("/api/v1/system/departments/", "createDepartment", "depts_create", true, "system:departments:add", h.createDepartment, h.middlewares("system:departments:add")...)
	routes.Put("/api/v1/system/departments/{id}/", "updateDepartment", "depts_update", true, "system:departments:edit", h.updateDepartment, h.middlewares("system:departments:edit")...)
	routes.Delete("/api/v1/system/departments/{id}/", "deleteDepartment", "", true, "system:departments:delete", h.deleteDepartment, h.middlewares("system:departments:delete")...)
	routes.Delete("/api/v1/system/departments/", "batchDeleteDepartments", "depts_delete", true, "system:departments:delete", h.bulkDeleteDepartments, h.middlewares("system:departments:delete")...)
}

func (h *Handler) registerMenuRoutes(routes *httpapi.RouteRegistry) {
	routes.Get("/api/v1/system/menus/", "listMenus", "menus_tree", true, "system:permissions:query", h.listMenus, h.middlewares("system:permissions:query")...)
	routes.Get("/api/v1/system/menus/options/", "listMenuOptions", "", true, "system:permissions:query", h.listMenuOptions, h.middlewares("system:permissions:query")...)
	routes.Get("/api/v1/system/menus/perms", "listMenuPerms", "", true, "system:permissions:query", h.listMenuPerms, h.middlewares("system:permissions:query")...)
	routes.Get("/api/v1/system/menus/perms/", "listMenuPermsAlias", "", true, "system:permissions:query", h.listMenuPerms, h.middlewares("system:permissions:query")...)
	routes.Get("/api/v1/system/menus/{id}/", "getMenu", "", true, "system:permissions:query", h.getMenu, h.middlewares("system:permissions:query")...)
	routes.Post("/api/v1/system/menus/", "createMenu", "menus_create", true, "system:permissions:add", h.createMenu, h.middlewares("system:permissions:add")...)
	routes.Put("/api/v1/system/menus/{id}/", "updateMenu", "menus_update", true, "system:permissions:edit", h.updateMenu, h.middlewares("system:permissions:edit")...)
	routes.Delete("/api/v1/system/menus/{id}/", "deleteMenu", "menus_delete", true, "system:permissions:delete", h.deleteMenu, h.middlewares("system:permissions:delete")...)
}

func (h *Handler) registerRoleRoutes(routes *httpapi.RouteRegistry) {
	routes.Get("/api/v1/system/roles/", "listRoles", "roles_page", true, "system:roles:query", h.listRoles, h.middlewares("system:roles:query")...)
	routes.Get("/api/v1/system/roles/options/", "listRoleOptions", "", true, "system:roles:query", h.listRoleOptions, h.middlewares("system:roles:query")...)
	routes.Post("/api/v1/system/roles/", "createRole", "roles_create", true, "system:roles:add", h.createRole, h.middlewares("system:roles:add")...)
	routes.Delete("/api/v1/system/roles/", "batchDeleteRoles", "roles_delete", true, "system:roles:delete", h.batchDeleteRoles, h.middlewares("system:roles:delete")...)
	routes.Post("/api/v1/system/roles/batch-delete/retry/", "retryBatchDeleteRoles", "roles_delete_retry", true, "system:roles:delete", h.retryBatchDeleteRoles, h.middlewares("system:roles:delete")...)
	routes.Get("/api/v1/system/roles/{id}/", "getRole", "roles_form", true, "system:roles:query", h.getRole, h.middlewares("system:roles:query")...)
	routes.Put("/api/v1/system/roles/{id}/", "updateRole", "roles_update", true, "system:roles:edit", h.updateRole, h.middlewares("system:roles:edit")...)
	routes.Delete("/api/v1/system/roles/{id}/", "deleteRole", "", true, "system:roles:delete", h.deleteRole, h.middlewares("system:roles:delete")...)
	routes.Get("/api/v1/system/roles/{id}/menu-ids/", "getRoleMenuIds", "roles_menu_ids", true, "system:roles:query", h.getRoleMenuIDs, h.middlewares("system:roles:query")...)
	routes.Put("/api/v1/system/roles/{id}/menus/", "assignRoleMenus", "roles_menu_assign", true, "system:roles:edit", h.assignRoleMenus, h.middlewares("system:roles:edit")...)
	routes.Get("/api/v1/system/roles/{id}/menus/", "getRoleMenus", "", true, "system:roles:query", h.getRoleMenus, h.middlewares("system:roles:query")...)
}

func (h *Handler) registerUserRoutes(routes *httpapi.RouteRegistry) {
	routes.Get("/api/v1/system/users/", "listUsers", "users_page", true, "system:users:query", h.listUsers, h.middlewares("system:users:query")...)
	routes.Get("/api/v1/system/users/options", "listUserOptionsNoSlash", "", true, "system:users:query", h.listUserOptions, h.middlewares("system:users:query")...)
	routes.Get("/api/v1/system/users/options/", "listUserOptions", "users_options", true, "system:users:query", h.listUserOptions, h.middlewares("system:users:query")...)
	routes.Get("/api/v1/system/users/template", "downloadUserImportTemplate", "users_template", true, "system:users:import", h.downloadUserImportTemplate, h.middlewares("system:users:import")...)
	routes.Post("/api/v1/system/users/import", "importUsers", "users_import", true, "system:users:import", h.importUsers, h.middlewares("system:users:import")...)
	routes.Post("/api/v1/system/users/export/", "exportUsers", "users_export", true, "system:users:export", h.exportUsers, h.middlewares("system:users:export")...)
	routes.Post("/api/v1/system/users/", "createUser", "users_create", true, "system:users:add", h.createUser, h.middlewares("system:users:add")...)
	routes.Delete("/api/v1/system/users/", "batchDeleteUsers", "users_delete", true, "system:users:delete", h.batchDeleteUsers, h.middlewares("system:users:delete")...)
	routes.Post("/api/v1/system/users/batch-delete/retry/", "retryBatchDeleteUsers", "users_delete_retry", true, "system:users:delete", h.retryBatchDeleteUsers, h.middlewares("system:users:delete")...)
	routes.Get("/api/v1/system/users/{id}/", "getUser", "users_form", true, "system:users:query", h.getUser, h.middlewares("system:users:query")...)
	routes.Put("/api/v1/system/users/{id}/", "updateUser", "users_update", true, "system:users:edit", h.updateUser, h.middlewares("system:users:edit")...)
	routes.Patch("/api/v1/system/users/{id}/", "partialUpdateUser", "", true, "system:users:edit", h.partialUpdateUser, h.middlewares("system:users:edit")...)
	routes.Delete("/api/v1/system/users/{id}/", "deleteUser", "", true, "system:users:delete", h.deleteUser, h.middlewares("system:users:delete")...)
	routes.Put("/api/v1/system/users/{id}/password/reset/", "resetUserPassword", "users_password_reset", true, "system:users:password:reset", h.resetUserPassword, h.middlewares("system:users:password:reset")...)
	routes.Post("/api/v1/system/users/{id}/password/reset/", "resetUserPasswordToDefault", "", true, "system:users:password:reset", h.resetUserPasswordToDefault, h.middlewares("system:users:password:reset")...)
	routes.Get("/api/v1/system/users/{id}/permissions/", "getUserPermissions", "", true, "system:users:query", h.getUserPermissions, h.middlewares("system:users:query")...)
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, destination any) error {
	if r.Body == nil {
		return io.EOF
	}
	limited := http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(limited)
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	return nil
}

func writeValidationFailure(w http.ResponseWriter) {
	httpapi.WriteError(w, http.StatusUnprocessableEntity, httpapi.CodeUnprocessable, "请求参数验证失败")
}

func parsePathID(r *http.Request) (int32, error) {
	raw := chi.URLParam(r, "id")
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value > 2147483647 || value < -2147483648 {
		return 0, unprocessableError()
	}
	return int32(value), nil
}

func parsePagination(r *http.Request) (int, int, error) {
	query := r.URL.Query()
	page := 1
	if query.Has("pageNum") && query.Get("pageNum") != "" {
		parsed, err := strconv.Atoi(strings.TrimSpace(query.Get("pageNum")))
		if err != nil || parsed < 1 {
			return 0, 0, unprocessableError()
		}
		page = parsed
	} else if query.Has("page") && query.Get("page") != "" {
		parsed, err := strconv.Atoi(strings.TrimSpace(query.Get("page")))
		if err != nil || parsed < 1 {
			return 0, 0, unprocessableError()
		}
		page = parsed
	} else if query.Has("pageNum") || query.Has("page") {
		return 0, 0, unprocessableError()
	}
	pageSize := 10
	if query.Has("pageSize") {
		if query.Get("pageSize") == "" {
			return 0, 0, unprocessableError()
		}
		parsed, err := strconv.Atoi(strings.TrimSpace(query.Get("pageSize")))
		if err != nil || parsed < 1 || parsed > 100 {
			return 0, 0, unprocessableError()
		}
		pageSize = parsed
	}
	return page, pageSize, nil
}

type optionalInt32 struct {
	Set   bool
	Value *int32
}

type flexibleBool struct {
	Set   bool
	Value *bool
}

func (b *flexibleBool) UnmarshalJSON(data []byte) error {
	b.Set = true
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		b.Value = nil
		return nil
	}
	var raw any
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	if err := decoder.Decode(&raw); err != nil {
		return err
	}
	switch typed := raw.(type) {
	case bool:
		value := typed
		b.Value = &value
		return nil
	case json.Number:
		number, err := typed.Int64()
		if err != nil || (number != 0 && number != 1) {
			return errors.New("boolean field must be 0 or 1")
		}
		value := number == 1
		b.Value = &value
		return nil
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "1", "true":
			value := true
			b.Value = &value
			return nil
		case "0", "false":
			value := false
			b.Value = &value
			return nil
		}
	}
	return errors.New("invalid boolean value")
}

func (o *optionalInt32) UnmarshalJSON(data []byte) error {
	o.Set = true
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		o.Value = nil
		return nil
	}
	var value int32
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return err
	}
	o.Value = &value
	return nil
}

func validateParamsPayload(raw json.RawMessage, allowEmpty bool) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		if allowEmpty {
			return json.RawMessage("[]"), nil
		}
		return nil, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(trimmed, &items); err != nil {
		return nil, unprocessableError()
	}
	return json.RawMessage(append([]byte(nil), trimmed...)), nil
}

func currentActor(r *http.Request) *auth.Principal {
	principal, ok := auth.CurrentPrincipal(r.Context())
	if !ok {
		return nil
	}
	return &principal
}

// ---- 部门 ----

func (h *Handler) listDepartments(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	search := query.Get("search")
	var status *int32
	if query.Has("status") {
		parsed, err := strconv.Atoi(strings.TrimSpace(query.Get("status")))
		if err != nil || parsed < 0 || parsed > 1 {
			writeAPIError(w, unprocessableError())
			return
		}
		value := int32(parsed)
		status = &value
	}
	tree, err := h.service.ListDepartments(r.Context(), search, status)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccess(w, tree)
}

func (h *Handler) listDepartmentOptions(w http.ResponseWriter, r *http.Request) {
	options, err := h.service.ListDepartmentOptions(r.Context())
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccess(w, options)
}

func (h *Handler) getDepartment(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	dept, err := h.service.GetDepartment(r.Context(), id)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccess(w, dept)
}

type deptCreatePayload struct {
	Name          *string `json:"name"`
	Status        *int32  `json:"status"`
	Sort          *int32  `json:"sort"`
	ParentID      *int32  `json:"parentId"`
	ParentIDSnake *int32  `json:"parent_id"`
}

func (h *Handler) createDepartment(w http.ResponseWriter, r *http.Request) {
	var payload deptCreatePayload
	if err := decodeJSONBody(w, r, &payload); err != nil || payload.Name == nil {
		writeValidationFailure(w)
		return
	}
	changedFields := []string{"name"}
	if payload.Status != nil {
		changedFields = append(changedFields, "status")
	}
	if payload.Sort != nil {
		changedFields = append(changedFields, "sort")
	}
	if payload.ParentID != nil || payload.ParentIDSnake != nil {
		changedFields = append(changedFields, "parentId")
	}
	audit.SetObject(r, "system.departments", "", audit.WithChangedFields(changedFields...))
	audit.SetOperation(r, "创建部门")
	input := DeptCreateInput{Name: *payload.Name, Status: 1}
	if payload.Status != nil {
		input.Status = *payload.Status
	}
	if payload.Sort != nil {
		input.Sort = *payload.Sort
	}
	if payload.ParentID != nil {
		input.ParentID = payload.ParentID
	} else if payload.ParentIDSnake != nil {
		input.ParentID = payload.ParentIDSnake
	}
	dept, err := h.service.CreateDepartment(r.Context(), input)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	audit.SetObject(r, "system.departments", dept.ID, audit.WithChangedFields(changedFields...))
	httpapi.WriteSuccessMessage(w, "创建成功", dept)
}

type deptUpdatePayload struct {
	Name          *string       `json:"name"`
	Status        *int32        `json:"status"`
	Sort          *int32        `json:"sort"`
	ParentID      optionalInt32 `json:"parentId"`
	ParentIDSnake optionalInt32 `json:"parent_id"`
}

func (h *Handler) updateDepartment(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	var payload deptUpdatePayload
	if err := decodeJSONBody(w, r, &payload); err != nil {
		writeValidationFailure(w)
		return
	}
	changedFields := make([]string, 0, 4)
	if payload.Name != nil {
		changedFields = append(changedFields, "name")
	}
	if payload.Status != nil {
		changedFields = append(changedFields, "status")
	}
	if payload.Sort != nil {
		changedFields = append(changedFields, "sort")
	}
	if payload.ParentID.Set || payload.ParentIDSnake.Set {
		changedFields = append(changedFields, "parentId")
	}
	audit.SetObject(r, "system.departments", id, audit.WithChangedFields(changedFields...))
	audit.SetOperation(r, "更新部门")
	input := DeptUpdateInput{
		Name:   payload.Name,
		Status: payload.Status,
		Sort:   payload.Sort,
	}
	if payload.ParentID.Set {
		input.ParentSet = true
		input.ParentID = payload.ParentID.Value
	} else if payload.ParentIDSnake.Set {
		input.ParentSet = true
		input.ParentID = payload.ParentIDSnake.Value
	}
	dept, err := h.service.UpdateDepartment(r.Context(), id, input)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccessMessage(w, "更新成功", dept)
}

func (h *Handler) deleteDepartment(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	audit.SetObject(r, "system.departments", id)
	audit.SetOperation(r, "删除部门")
	if err := h.service.DeleteDepartment(r.Context(), id); err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccessMessage(w, "删除成功", nil)
}

type idsPayload struct {
	IDs json.RawMessage `json:"ids"`
}

func (h *Handler) bulkDeleteDepartments(w http.ResponseWriter, r *http.Request) {
	var payload idsPayload
	if err := decodeJSONBody(w, r, &payload); err != nil {
		writeValidationFailure(w)
		return
	}
	ids, err := normalizeBatchIDs(payload.IDs, "部门", false)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	audit.SetObject(
		r,
		"system.departments",
		"",
		audit.WithChangedFields("ids"),
		audit.WithContext(batchIDsContext(ids)),
	)
	audit.SetOperation(r, "批量删除部门")
	if err := h.service.BulkDeleteDepartments(r.Context(), ids); err != nil {
		writeAPIError(w, err)
		return
	}
	audit.SetContext(r, map[string]any{
		"successCount": len(ids),
		"failedCount":  0,
		"failureCodes": []string{},
	})
	httpapi.WriteSuccessMessage(w, "删除成功", nil)
}

// ---- 菜单 ----

func (h *Handler) listMenus(w http.ResponseWriter, r *http.Request) {
	tree, err := h.service.ListMenus(r.Context())
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccess(w, tree)
}

func (h *Handler) listMenuOptions(w http.ResponseWriter, r *http.Request) {
	options, err := h.service.ListMenuOptions(r.Context())
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccess(w, options)
}

func (h *Handler) listMenuPerms(w http.ResponseWriter, r *http.Request) {
	perms, err := h.service.ListMenuPerms(r.Context())
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccess(w, perms)
}

func (h *Handler) getMenu(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	menu, err := h.service.GetMenu(r.Context(), id)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccess(w, menu)
}

type menuCreatePayload struct {
	Name        *string         `json:"name"`
	Type        *string         `json:"type"`
	RouteName   *string         `json:"routeName"`
	RoutePath   *string         `json:"routePath"`
	Component   *string         `json:"component"`
	Sort        *int32          `json:"sort"`
	Visible     *int32          `json:"visible"`
	Icon        *string         `json:"icon"`
	Redirect    *string         `json:"redirect"`
	Perm        *string         `json:"perm"`
	KeepAlive   flexibleBool    `json:"keepAlive"`
	AlwaysShow  flexibleBool    `json:"alwaysShow"`
	Params      json.RawMessage `json:"params"`
	Desc        *string         `json:"desc"`
	ParentID    *int32          `json:"parentId"`
	ParentSnake *int32          `json:"parent_id"`
}

func (h *Handler) createMenu(w http.ResponseWriter, r *http.Request) {
	var payload menuCreatePayload
	if err := decodeJSONBody(w, r, &payload); err != nil || payload.Name == nil {
		writeValidationFailure(w)
		return
	}
	changedFields := []string{"name"}
	if payload.Type != nil {
		changedFields = append(changedFields, "type")
	}
	if payload.RouteName != nil {
		changedFields = append(changedFields, "routeName")
	}
	if payload.RoutePath != nil {
		changedFields = append(changedFields, "routePath")
	}
	if payload.Component != nil {
		changedFields = append(changedFields, "component")
	}
	if payload.Sort != nil {
		changedFields = append(changedFields, "sort")
	}
	if payload.Visible != nil {
		changedFields = append(changedFields, "visible")
	}
	if payload.Icon != nil {
		changedFields = append(changedFields, "icon")
	}
	if payload.Redirect != nil {
		changedFields = append(changedFields, "redirect")
	}
	if payload.Perm != nil {
		changedFields = append(changedFields, "perm")
	}
	if payload.KeepAlive.Set {
		changedFields = append(changedFields, "keepAlive")
	}
	if payload.AlwaysShow.Set {
		changedFields = append(changedFields, "alwaysShow")
	}
	if len(payload.Params) > 0 {
		changedFields = append(changedFields, "params")
	}
	if payload.Desc != nil {
		changedFields = append(changedFields, "desc")
	}
	if payload.ParentID != nil || payload.ParentSnake != nil {
		changedFields = append(changedFields, "parentId")
	}
	audit.SetObject(r, "system.permissions", "", audit.WithChangedFields(changedFields...))
	audit.SetOperation(r, "创建菜单")
	params, err := validateParamsPayload(payload.Params, true)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	input := MenuCreateInput{
		Name:      *payload.Name,
		Type:      "MENU",
		RouteName: payload.RouteName,
		RoutePath: payload.RoutePath,
		Component: payload.Component,
		Visible:   1,
		Icon:      payload.Icon,
		Redirect:  payload.Redirect,
		Perm:      payload.Perm,
		Params:    params,
		Desc:      payload.Desc,
		ParentID:  payload.ParentID,
	}
	if payload.KeepAlive.Value != nil {
		input.KeepAlive = payload.KeepAlive.Value
	}
	if payload.AlwaysShow.Value != nil {
		input.AlwaysShow = payload.AlwaysShow.Value
	}
	if payload.Type != nil {
		input.Type = *payload.Type
	}
	if payload.Sort != nil {
		input.Sort = *payload.Sort
	}
	if payload.Visible != nil {
		input.Visible = *payload.Visible
	}
	if input.ParentID == nil && payload.ParentSnake != nil {
		input.ParentID = payload.ParentSnake
	}
	menu, err := h.service.CreateMenu(r.Context(), input)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	audit.SetObject(r, "system.permissions", menu.ID, audit.WithChangedFields(changedFields...))
	httpapi.WriteSuccessMessage(w, "创建成功", menu)
}

type menuUpdatePayload struct {
	Name        *string         `json:"name"`
	Type        *string         `json:"type"`
	RouteName   *string         `json:"routeName"`
	RoutePath   *string         `json:"routePath"`
	Component   *string         `json:"component"`
	Sort        *int32          `json:"sort"`
	Visible     *int32          `json:"visible"`
	Icon        *string         `json:"icon"`
	Redirect    *string         `json:"redirect"`
	Perm        *string         `json:"perm"`
	KeepAlive   flexibleBool    `json:"keepAlive"`
	AlwaysShow  flexibleBool    `json:"alwaysShow"`
	Params      json.RawMessage `json:"params"`
	Desc        *string         `json:"desc"`
	ParentID    optionalInt32   `json:"parentId"`
	ParentSnake optionalInt32   `json:"parent_id"`
}

func (h *Handler) updateMenu(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	var payload menuUpdatePayload
	if err := decodeJSONBody(w, r, &payload); err != nil {
		writeValidationFailure(w)
		return
	}
	changedFields := make([]string, 0, 17)
	if payload.Name != nil {
		changedFields = append(changedFields, "name")
	}
	if payload.Type != nil {
		changedFields = append(changedFields, "type")
	}
	if payload.RouteName != nil {
		changedFields = append(changedFields, "routeName")
	}
	if payload.RoutePath != nil {
		changedFields = append(changedFields, "routePath")
	}
	if payload.Component != nil {
		changedFields = append(changedFields, "component")
	}
	if payload.Sort != nil {
		changedFields = append(changedFields, "sort")
	}
	if payload.Visible != nil {
		changedFields = append(changedFields, "visible")
	}
	if payload.Icon != nil {
		changedFields = append(changedFields, "icon")
	}
	if payload.Redirect != nil {
		changedFields = append(changedFields, "redirect")
	}
	if payload.Perm != nil {
		changedFields = append(changedFields, "perm")
	}
	if payload.KeepAlive.Set {
		changedFields = append(changedFields, "keepAlive")
	}
	if payload.AlwaysShow.Set {
		changedFields = append(changedFields, "alwaysShow")
	}
	if len(payload.Params) > 0 {
		changedFields = append(changedFields, "params")
	}
	if payload.Desc != nil {
		changedFields = append(changedFields, "desc")
	}
	if payload.ParentID.Set || payload.ParentSnake.Set {
		changedFields = append(changedFields, "parentId")
	}
	audit.SetObject(r, "system.permissions", id, audit.WithChangedFields(changedFields...))
	audit.SetOperation(r, "更新菜单")
	params, err := validateParamsPayload(payload.Params, false)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	input := MenuUpdateInput{
		Name:      payload.Name,
		Type:      payload.Type,
		RouteName: payload.RouteName,
		RoutePath: payload.RoutePath,
		Component: payload.Component,
		Sort:      payload.Sort,
		Visible:   payload.Visible,
		Icon:      payload.Icon,
		Redirect:  payload.Redirect,
		Perm:      payload.Perm,
		Params:    params,
		Desc:      payload.Desc,
	}
	if payload.KeepAlive.Value != nil {
		input.KeepAlive = payload.KeepAlive.Value
	}
	if payload.AlwaysShow.Value != nil {
		input.AlwaysShow = payload.AlwaysShow.Value
	}
	if input.RouteName != nil {
		input.RouteNameSet = true
	}
	if input.RoutePath != nil {
		input.RoutePathSet = true
	}
	if input.Component != nil {
		input.ComponentSet = true
	}
	if input.Icon != nil {
		input.IconSet = true
	}
	if input.Redirect != nil {
		input.RedirectSet = true
	}
	if input.Perm != nil {
		input.PermSet = true
	}
	if input.Desc != nil {
		input.DescSet = true
	}
	if payload.ParentID.Set {
		input.ParentSet = true
		input.ParentID = payload.ParentID.Value
	} else if payload.ParentSnake.Set {
		input.ParentSet = true
		input.ParentID = payload.ParentSnake.Value
	}
	menu, err := h.service.UpdateMenu(r.Context(), id, input)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccessMessage(w, "更新成功", menu)
}

func (h *Handler) deleteMenu(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	audit.SetObject(r, "system.permissions", id)
	audit.SetOperation(r, "删除菜单")
	if err := h.service.DeleteMenu(r.Context(), id); err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccessMessage(w, "删除成功", nil)
}
