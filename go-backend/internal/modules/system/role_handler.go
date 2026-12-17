package system

import (
	"net/http"
	"strings"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
)

func (h *Handler) listRoles(w http.ResponseWriter, r *http.Request) {
	page, pageSize, err := parsePagination(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	result, err := h.service.ListRoles(r.Context(), page, pageSize, search)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccess(w, result)
}

func (h *Handler) listRoleOptions(w http.ResponseWriter, r *http.Request) {
	options, err := h.service.ListRoleOptions(r.Context())
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccess(w, options)
}

type rolePayload struct {
	Name               *string  `json:"name"`
	Code               *string  `json:"code"`
	Status             *int32   `json:"status"`
	Sort               *int32   `json:"sort"`
	IsDefault          *int32   `json:"isDefault"`
	IsDefaultSnake     *int32   `json:"is_default"`
	DataScope          *int32   `json:"dataScope"`
	DataScopeSnake     *int32   `json:"data_scope"`
	Desc               *string  `json:"desc"`
	PermissionIDs      *[]int32 `json:"permissionIds"`
	PermissionIDsSnake *[]int32 `json:"permission_ids"`
	Permissions        *[]int32 `json:"permissions"`
	DeptIDs            *[]int32 `json:"deptIds"`
	DeptIDsSnake       *[]int32 `json:"dept_ids"`
}

func firstInt32(primary, fallback *int32) *int32 {
	if primary != nil {
		return primary
	}
	return fallback
}

func firstSlice(primary, fallback *[]int32) *[]int32 {
	if primary != nil {
		return primary
	}
	return fallback
}

func (h *Handler) createRole(w http.ResponseWriter, r *http.Request) {
	var payload rolePayload
	if err := decodeJSONBody(w, r, &payload); err != nil || payload.Name == nil {
		writeValidationFailure(w)
		return
	}
	changedFields := []string{"name"}
	if payload.Code != nil {
		changedFields = append(changedFields, "code")
	}
	if payload.Status != nil {
		changedFields = append(changedFields, "status")
	}
	if payload.Sort != nil {
		changedFields = append(changedFields, "sort")
	}
	if payload.IsDefault != nil || payload.IsDefaultSnake != nil {
		changedFields = append(changedFields, "isDefault")
	}
	if payload.DataScope != nil || payload.DataScopeSnake != nil {
		changedFields = append(changedFields, "dataScope")
	}
	if payload.Desc != nil {
		changedFields = append(changedFields, "desc")
	}
	if payload.PermissionIDs != nil || payload.PermissionIDsSnake != nil || payload.Permissions != nil {
		changedFields = append(changedFields, "permissions")
	}
	if payload.DeptIDs != nil || payload.DeptIDsSnake != nil {
		changedFields = append(changedFields, "deptIds")
	}
	audit.SetObject(r, "system.roles", "", audit.WithChangedFields(changedFields...))
	audit.SetOperation(r, "创建角色")
	input := RoleCreateInput{
		Name:      *payload.Name,
		Code:      payload.Code,
		Status:    1,
		Sort:      0,
		IsDefault: 0,
		DataScope: DataScopeAll,
		Desc:      payload.Desc,
	}
	if payload.Status != nil {
		input.Status = *payload.Status
	}
	if payload.Sort != nil {
		input.Sort = *payload.Sort
	}
	if value := firstInt32(payload.IsDefault, payload.IsDefaultSnake); value != nil {
		input.IsDefault = *value
	}
	if value := firstInt32(payload.DataScope, payload.DataScopeSnake); value != nil {
		input.DataScope = *value
	}
	if value := firstSlice(payload.PermissionIDs, firstSlice(payload.PermissionIDsSnake, payload.Permissions)); value != nil {
		input.PermissionIDs = append([]int32(nil), (*value)...)
	}
	if value := firstSlice(payload.DeptIDs, payload.DeptIDsSnake); value != nil {
		input.DeptIDs = append([]int32(nil), (*value)...)
	}
	role, err := h.service.CreateRole(r.Context(), currentActor(r), input)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	audit.SetObject(r, "system.roles", role.ID, audit.WithChangedFields(changedFields...))
	httpapi.WriteSuccessMessage(w, "创建成功", role)
}

func (h *Handler) updateRole(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	var payload rolePayload
	if err := decodeJSONBody(w, r, &payload); err != nil {
		writeValidationFailure(w)
		return
	}
	changedFields := make([]string, 0)
	if payload.Name != nil {
		changedFields = append(changedFields, "name")
	}
	if payload.Code != nil {
		changedFields = append(changedFields, "code")
	}
	if payload.Status != nil {
		changedFields = append(changedFields, "status")
	}
	if payload.Sort != nil {
		changedFields = append(changedFields, "sort")
	}
	if payload.IsDefault != nil || payload.IsDefaultSnake != nil {
		changedFields = append(changedFields, "isDefault")
	}
	if payload.DataScope != nil || payload.DataScopeSnake != nil {
		changedFields = append(changedFields, "dataScope")
	}
	if payload.Desc != nil {
		changedFields = append(changedFields, "desc")
	}
	if payload.PermissionIDs != nil || payload.PermissionIDsSnake != nil || payload.Permissions != nil {
		changedFields = append(changedFields, "permissions")
	}
	if payload.DeptIDs != nil || payload.DeptIDsSnake != nil {
		changedFields = append(changedFields, "deptIds")
	}
	audit.SetObject(r, "system.roles", id, audit.WithChangedFields(changedFields...))
	audit.SetOperation(r, "更新角色")
	input := RoleUpdateInput{
		Name:      payload.Name,
		Code:      payload.Code,
		Status:    payload.Status,
		Sort:      payload.Sort,
		IsDefault: firstInt32(payload.IsDefault, payload.IsDefaultSnake),
		DataScope: firstInt32(payload.DataScope, payload.DataScopeSnake),
		Desc:      payload.Desc,
	}
	input.PermissionIDs = firstSlice(payload.PermissionIDs, firstSlice(payload.PermissionIDsSnake, payload.Permissions))
	input.DeptIDs = firstSlice(payload.DeptIDs, payload.DeptIDsSnake)
	role, err := h.service.UpdateRole(r.Context(), currentActor(r), id, input)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccessMessage(w, "更新成功", role)
}

func (h *Handler) getRole(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	role, err := h.service.GetRole(r.Context(), id)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccess(w, role)
}

func (h *Handler) deleteRole(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	audit.SetObject(r, "system.roles", id)
	audit.SetOperation(r, "删除角色")
	if err := h.service.DeleteRole(r.Context(), currentActor(r), id); err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccessMessage(w, "删除成功", nil)
}

func (h *Handler) decodeRoleBatchIDs(w http.ResponseWriter, r *http.Request, resource string) ([]int32, bool) {
	var payload idsPayload
	if err := decodeJSONBody(w, r, &payload); err != nil {
		writeValidationFailure(w)
		return nil, false
	}
	ids, err := normalizeBatchIDs(payload.IDs, resource, true)
	if err != nil {
		writeAPIError(w, err)
		return nil, false
	}
	return ids, true
}

func (h *Handler) batchDeleteRoles(w http.ResponseWriter, r *http.Request) {
	ids, ok := h.decodeRoleBatchIDs(w, r, "角色")
	if !ok {
		return
	}
	audit.SetObject(
		r,
		"system.roles",
		"",
		audit.WithChangedFields("ids"),
		audit.WithContext(batchIDsContext(ids)),
	)
	audit.SetOperation(r, "批量删除角色")
	result, err := h.service.BatchDeleteRoles(r.Context(), currentActor(r), ids, false)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	audit.SetContext(r, batchResultAuditContext(result))
	httpapi.WriteSuccessMessage(w, "批量删除完成", result)
}

func (h *Handler) retryBatchDeleteRoles(w http.ResponseWriter, r *http.Request) {
	ids, ok := h.decodeRoleBatchIDs(w, r, "角色")
	if !ok {
		return
	}
	audit.SetObject(
		r,
		"system.roles",
		"",
		audit.WithChangedFields("ids", "retry"),
		audit.WithContext(batchIDsContext(ids)),
	)
	audit.SetOperation(r, "重试批量删除角色")
	result, err := h.service.BatchDeleteRoles(r.Context(), currentActor(r), ids, true)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	audit.SetContext(r, batchResultAuditContext(result))
	httpapi.WriteSuccessMessage(w, "批量删除重试完成", result)
}

func batchResultAuditContext(result BatchDeleteResult) map[string]any {
	return map[string]any{
		"processedCount": result.ProcessedCount,
		"successCount":   result.SuccessCount,
		"failedCount":    result.FailedCount,
		"failureCodes":   sortedFailureCodes(result.Failures),
	}
}

func (h *Handler) getRoleMenuIDs(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	menuIDs, err := h.service.GetRoleMenuIDs(r.Context(), id)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccess(w, menuIDs)
}

func (h *Handler) getRoleMenus(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	menus, err := h.service.GetRoleMenus(r.Context(), id)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccess(w, menus)
}

type roleMenusPayload struct {
	MenuIDs      *[]int32 `json:"menuIds"`
	MenuIDsSnake *[]int32 `json:"menu_ids"`
}

func (h *Handler) assignRoleMenus(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	var payload roleMenusPayload
	if err := decodeJSONBody(w, r, &payload); err != nil {
		writeValidationFailure(w)
		return
	}
	audit.SetObject(r, "system.roles", id, audit.WithChangedFields("menuIds"))
	audit.SetOperation(r, "分配角色菜单")
	menuIDs := []int32{}
	value := firstSlice(payload.MenuIDs, payload.MenuIDsSnake)
	if value != nil {
		menuIDs = append([]int32(nil), (*value)...)
	}
	result, err := h.service.AssignRoleMenus(r.Context(), currentActor(r), id, menuIDs)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccessMessage(w, "分配权限成功", result)
}
