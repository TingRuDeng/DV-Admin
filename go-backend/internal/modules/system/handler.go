package system

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	service         *Service
	authenticator   auth.TokenAuthenticator
	permissions     auth.PermissionMiddleware
	auditMiddleware func(http.Handler) http.Handler
}

func NewHandler(service *Service, authenticator auth.TokenAuthenticator) *Handler {
	return &Handler{
		service:       service,
		authenticator: authenticator,
		permissions:   auth.PermissionMiddleware{Evaluator: service},
	}
}

// WithAudit 挂载写请求审计中间件，保持 RequireAuth -> audit -> RequirePerm 顺序。
func (h *Handler) WithAudit(middleware func(http.Handler) http.Handler) *Handler {
	h.auditMiddleware = middleware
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

func (h *Handler) RegisterRoutes(router chi.Router) {
	h.registerDepartmentRoutes(router)
	h.registerMenuRoutes(router)
	h.registerRoleRoutes(router)
	h.registerUserRoutes(router)
	h.registerLogRoutes(router)
	h.registerNoticeRoutes(router)
}

func (h *Handler) registerDepartmentRoutes(router chi.Router) {
	router.With(h.middlewares("system:departments:query")...).Get("/api/v1/system/departments/", h.listDepartments)
	router.With(h.middlewares("system:departments:query")...).Get("/api/v1/system/departments/options", h.listDepartmentOptions)
	router.With(h.middlewares("system:departments:query")...).Get("/api/v1/system/departments/options/", h.listDepartmentOptions)
	router.With(h.middlewares("system:departments:query")...).Get("/api/v1/system/departments/{id}/", h.getDepartment)
	router.With(h.middlewares("system:departments:add")...).Post("/api/v1/system/departments/", h.createDepartment)
	router.With(h.middlewares("system:departments:edit")...).Put("/api/v1/system/departments/{id}/", h.updateDepartment)
	router.With(h.middlewares("system:departments:delete")...).Delete("/api/v1/system/departments/{id}/", h.deleteDepartment)
	router.With(h.middlewares("system:departments:delete")...).Delete("/api/v1/system/departments/", h.bulkDeleteDepartments)
}

func (h *Handler) registerMenuRoutes(router chi.Router) {
	router.With(h.middlewares("system:permissions:query")...).Get("/api/v1/system/menus/", h.listMenus)
	router.With(h.middlewares("system:permissions:query")...).Get("/api/v1/system/menus/options/", h.listMenuOptions)
	router.With(h.middlewares("system:permissions:query")...).Get("/api/v1/system/menus/perms", h.listMenuPerms)
	router.With(h.middlewares("system:permissions:query")...).Get("/api/v1/system/menus/perms/", h.listMenuPerms)
	router.With(h.middlewares("system:permissions:query")...).Get("/api/v1/system/menus/{id}/", h.getMenu)
	router.With(h.middlewares("system:permissions:add")...).Post("/api/v1/system/menus/", h.createMenu)
	router.With(h.middlewares("system:permissions:edit")...).Put("/api/v1/system/menus/{id}/", h.updateMenu)
	router.With(h.middlewares("system:permissions:delete")...).Delete("/api/v1/system/menus/{id}/", h.deleteMenu)
}

func (h *Handler) registerRoleRoutes(router chi.Router) {
	router.With(h.middlewares("system:roles:query")...).Get("/api/v1/system/roles/", h.listRoles)
	router.With(h.middlewares("system:roles:query")...).Get("/api/v1/system/roles/options/", h.listRoleOptions)
	router.With(h.middlewares("system:roles:add")...).Post("/api/v1/system/roles/", h.createRole)
	router.With(h.middlewares("system:roles:delete")...).Delete("/api/v1/system/roles/", h.batchDeleteRoles)
	router.With(h.middlewares("system:roles:delete")...).Post("/api/v1/system/roles/batch-delete/retry/", h.retryBatchDeleteRoles)
	router.With(h.middlewares("system:roles:query")...).Get("/api/v1/system/roles/{id}/", h.getRole)
	router.With(h.middlewares("system:roles:edit")...).Put("/api/v1/system/roles/{id}/", h.updateRole)
	router.With(h.middlewares("system:roles:delete")...).Delete("/api/v1/system/roles/{id}/", h.deleteRole)
	router.With(h.middlewares("system:roles:query")...).Get("/api/v1/system/roles/{id}/menu-ids/", h.getRoleMenuIDs)
	router.With(h.middlewares("system:roles:edit")...).Put("/api/v1/system/roles/{id}/menus/", h.assignRoleMenus)
	router.With(h.middlewares("system:roles:query")...).Get("/api/v1/system/roles/{id}/menus/", h.getRoleMenus)
}

func (h *Handler) registerUserRoutes(router chi.Router) {
	router.With(h.middlewares("system:users:query")...).Get("/api/v1/system/users/", h.listUsers)
	router.With(h.middlewares("system:users:query")...).Get("/api/v1/system/users/options", h.listUserOptions)
	router.With(h.middlewares("system:users:query")...).Get("/api/v1/system/users/options/", h.listUserOptions)
	router.With(h.middlewares("system:users:import")...).Get("/api/v1/system/users/template", h.downloadUserImportTemplate)
	router.With(h.middlewares("system:users:import")...).Post("/api/v1/system/users/import", h.importUsers)
	router.With(h.middlewares("system:users:export")...).Post("/api/v1/system/users/export/", h.exportUsers)
	router.With(h.middlewares("system:users:add")...).Post("/api/v1/system/users/", h.createUser)
	router.With(h.middlewares("system:users:delete")...).Delete("/api/v1/system/users/", h.batchDeleteUsers)
	router.With(h.middlewares("system:users:delete")...).Post("/api/v1/system/users/batch-delete/retry/", h.retryBatchDeleteUsers)
	router.With(h.middlewares("system:users:query")...).Get("/api/v1/system/users/{id}/", h.getUser)
	router.With(h.middlewares("system:users:edit")...).Put("/api/v1/system/users/{id}/", h.updateUser)
	router.With(h.middlewares("system:users:edit")...).Patch("/api/v1/system/users/{id}/", h.partialUpdateUser)
	router.With(h.middlewares("system:users:delete")...).Delete("/api/v1/system/users/{id}/", h.deleteUser)
	router.With(h.middlewares("system:users:password:reset")...).Put("/api/v1/system/users/{id}/password/reset/", h.resetUserPassword)
	router.With(h.middlewares("system:users:password:reset")...).Post("/api/v1/system/users/{id}/password/reset/", h.resetUserPasswordToDefault)
	router.With(h.middlewares("system:users:query")...).Get("/api/v1/system/users/{id}/permissions/", h.getUserPermissions)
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
