package system

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
)

func firstInt32Value(primary, fallback *int32) *int32 {
	if primary != nil {
		return primary
	}
	return fallback
}

func firstInt32Slice(primary, fallback *[]int32) *[]int32 {
	if primary != nil {
		return primary
	}
	return fallback
}

func parseOptionalQueryInt(r *http.Request, key string) (*int32, error) {
	query := r.URL.Query()
	if !query.Has(key) {
		return nil, nil
	}
	raw := strings.TrimSpace(query.Get(key))
	if raw == "" {
		return nil, unprocessableError()
	}
	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || parsed > 2147483647 || parsed < -2147483648 {
		return nil, unprocessableError()
	}
	value := int32(parsed)
	return &value, nil
}

func parseUserListParams(r *http.Request) (UserPageParams, error) {
	query := r.URL.Query()
	if query.Has("deptId") && query.Has("dept") {
		return UserPageParams{}, validationError("deptId 与 dept 不能同时传入")
	}
	isActive, err := parseOptionalQueryInt(r, "isActive")
	if err != nil {
		return UserPageParams{}, err
	}
	if isActive == nil {
		isActive, err = parseOptionalQueryInt(r, "is_active")
		if err != nil {
			return UserPageParams{}, err
		}
	}
	var deptID *int32
	if query.Has("deptId") {
		deptID, err = parseOptionalQueryInt(r, "deptId")
		if err != nil {
			return UserPageParams{}, err
		}
	} else if query.Has("dept") {
		deptID, err = parseOptionalQueryInt(r, "dept")
		if err != nil {
			return UserPageParams{}, err
		}
	}
	roleID, err := parseOptionalQueryInt(r, "roleId")
	if err != nil {
		return UserPageParams{}, err
	}
	if roleID == nil {
		roleID, err = parseOptionalQueryInt(r, "role_id")
		if err != nil {
			return UserPageParams{}, err
		}
	}
	return UserPageParams{
		Search:   query.Get("search"),
		IsActive: isActive,
		DeptID:   deptID,
		RoleID:   roleID,
		Ordering: strings.TrimSpace(query.Get("ordering")),
	}, nil
}

func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	page, pageSize, err := parsePagination(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	params, err := parseUserListParams(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	params.Page = page
	params.PageSize = pageSize
	result, err := h.service.ListUsers(r.Context(), currentActor(r), params)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccess(w, result)
}

func (h *Handler) listUserOptions(w http.ResponseWriter, r *http.Request) {
	options, err := h.service.ListUserOptions(r.Context(), currentActor(r))
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccess(w, options)
}

func (h *Handler) getUser(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	user, err := h.service.GetUserForm(r.Context(), currentActor(r), id)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccess(w, user)
}

type userCreatePayload struct {
	Username      *string  `json:"username"`
	Password      *string  `json:"password"`
	Name          *string  `json:"name"`
	Email         *string  `json:"email"`
	Mobile        *string  `json:"mobile"`
	Gender        *int32   `json:"gender"`
	IsActive      *int32   `json:"isActive"`
	IsActiveSnake *int32   `json:"is_active"`
	DeptID        *int32   `json:"deptId"`
	DeptIDSnake   *int32   `json:"dept_id"`
	Avatar        *string  `json:"avatar"`
	Roles         *[]int32 `json:"roles"`
	RoleIDs       *[]int32 `json:"roleIds"`
	RoleIDsSnake  *[]int32 `json:"role_ids"`
}

func validateUserPassword(value string, minLength, maxLength int) error {
	if err := auth.ValidateNewPassword(value, minLength, maxLength); err != nil {
		return unprocessableError()
	}
	return nil
}

func (h *Handler) createUser(w http.ResponseWriter, r *http.Request) {
	var payload userCreatePayload
	if err := decodeJSONBody(w, r, &payload); err != nil || payload.Username == nil {
		writeValidationFailure(w)
		return
	}
	changedFields := []string{"username"}
	if payload.Password != nil {
		changedFields = append(changedFields, "password")
	}
	if payload.Name != nil {
		changedFields = append(changedFields, "name")
	}
	if payload.Email != nil {
		changedFields = append(changedFields, "email")
	}
	if payload.Mobile != nil {
		changedFields = append(changedFields, "mobile")
	}
	if payload.Gender != nil {
		changedFields = append(changedFields, "gender")
	}
	if payload.IsActive != nil || payload.IsActiveSnake != nil {
		changedFields = append(changedFields, "isActive")
	}
	if payload.DeptID != nil || payload.DeptIDSnake != nil {
		changedFields = append(changedFields, "deptId")
	}
	if payload.Avatar != nil {
		changedFields = append(changedFields, "avatar")
	}
	if payload.Roles != nil || payload.RoleIDs != nil || payload.RoleIDsSnake != nil {
		changedFields = append(changedFields, "roles")
	}
	audit.SetObject(r, "system.users", "", audit.WithChangedFields(changedFields...))
	audit.SetOperation(r, "创建用户")
	if payload.Password != nil {
		if err := validateUserPassword(
			*payload.Password,
			h.service.config.PasswordMinLength,
			h.service.config.PasswordMaxLength,
		); err != nil {
			writeAPIError(w, err)
			return
		}
	}
	input := UserCreateInput{
		Username: *payload.Username,
		Password: payload.Password,
		Name:     payload.Name,
		Email:    payload.Email,
		Mobile:   payload.Mobile,
		Gender:   0,
		IsActive: 1,
		DeptID:   firstInt32Value(payload.DeptID, payload.DeptIDSnake),
		Avatar:   payload.Avatar,
	}
	if payload.Gender != nil {
		input.Gender = *payload.Gender
	}
	if value := firstInt32Value(payload.IsActive, payload.IsActiveSnake); value != nil {
		input.IsActive = *value
	}
	roles := firstInt32Slice(payload.Roles, firstInt32Slice(payload.RoleIDs, payload.RoleIDsSnake))
	if roles != nil {
		input.RoleIDs = append([]int32(nil), (*roles)...)
	}
	user, err := h.service.CreateUser(r.Context(), currentActor(r), input)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	audit.SetObject(r, "system.users", user.ID, audit.WithChangedFields(changedFields...))
	httpapi.WriteSuccessMessage(w, "创建成功", user)
}

type userUpdatePayload struct {
	Name          *string  `json:"name"`
	Email         *string  `json:"email"`
	Mobile        *string  `json:"mobile"`
	Gender        *int32   `json:"gender"`
	IsActive      *int32   `json:"isActive"`
	IsActiveSnake *int32   `json:"is_active"`
	DeptID        *int32   `json:"deptId"`
	DeptIDSnake   *int32   `json:"dept_id"`
	Avatar        *string  `json:"avatar"`
	Roles         *[]int32 `json:"roles"`
	RoleIDs       *[]int32 `json:"roleIds"`
	RoleIDsSnake  *[]int32 `json:"role_ids"`
}

func (h *Handler) updateUser(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	var payload userUpdatePayload
	if err := decodeJSONBody(w, r, &payload); err != nil {
		writeValidationFailure(w)
		return
	}
	changedFields := make([]string, 0, 9)
	if payload.Name != nil {
		changedFields = append(changedFields, "name")
	}
	if payload.Email != nil {
		changedFields = append(changedFields, "email")
	}
	if payload.Mobile != nil {
		changedFields = append(changedFields, "mobile")
	}
	if payload.Gender != nil {
		changedFields = append(changedFields, "gender")
	}
	if payload.IsActive != nil || payload.IsActiveSnake != nil {
		changedFields = append(changedFields, "isActive")
	}
	if payload.DeptID != nil || payload.DeptIDSnake != nil {
		changedFields = append(changedFields, "deptId")
	}
	if payload.Avatar != nil {
		changedFields = append(changedFields, "avatar")
	}
	if payload.Roles != nil || payload.RoleIDs != nil || payload.RoleIDsSnake != nil {
		changedFields = append(changedFields, "roles")
	}
	audit.SetObject(r, "system.users", id, audit.WithChangedFields(changedFields...))
	audit.SetOperation(r, "更新用户")
	input := UserUpdateInput{
		Name:     payload.Name,
		Email:    payload.Email,
		Mobile:   payload.Mobile,
		Gender:   payload.Gender,
		IsActive: firstInt32Value(payload.IsActive, payload.IsActiveSnake),
		DeptID:   firstInt32Value(payload.DeptID, payload.DeptIDSnake),
		Avatar:   payload.Avatar,
		RoleIDs:  firstInt32Slice(payload.Roles, firstInt32Slice(payload.RoleIDs, payload.RoleIDsSnake)),
	}
	user, err := h.service.UpdateUser(r.Context(), currentActor(r), id, input)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccessMessage(w, "更新成功", user)
}

type userPartialUpdatePayload struct {
	IsActive      *int32 `json:"isActive"`
	IsActiveSnake *int32 `json:"is_active"`
}

func (h *Handler) partialUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	var payload userPartialUpdatePayload
	if err := decodeJSONBody(w, r, &payload); err != nil {
		writeValidationFailure(w)
		return
	}
	value := firstInt32Value(payload.IsActive, payload.IsActiveSnake)
	if value == nil {
		writeValidationFailure(w)
		return
	}
	audit.SetObject(r, "system.users", id, audit.WithChangedFields("isActive"))
	audit.SetOperation(r, "局部更新用户")
	user, err := h.service.PartialUpdateUser(r.Context(), currentActor(r), id, UserPartialUpdateInput{IsActive: *value})
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccessMessage(w, "更新成功", user)
}

func (h *Handler) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	audit.SetObject(r, "system.users", id)
	audit.SetOperation(r, "删除用户")
	if err := h.service.DeleteUser(r.Context(), currentActor(r), id); err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccessMessage(w, "删除成功", nil)
}

func (h *Handler) decodeUserBatchIDs(w http.ResponseWriter, r *http.Request) ([]int32, bool) {
	var payload idsPayload
	if err := decodeJSONBody(w, r, &payload); err != nil {
		writeValidationFailure(w)
		return nil, false
	}
	ids, err := normalizeBatchIDs(payload.IDs, "用户", true)
	if err != nil {
		writeAPIError(w, err)
		return nil, false
	}
	return ids, true
}

func (h *Handler) batchDeleteUsers(w http.ResponseWriter, r *http.Request) {
	ids, ok := h.decodeUserBatchIDs(w, r)
	if !ok {
		return
	}
	audit.SetObject(
		r,
		"system.users",
		"",
		audit.WithChangedFields("ids"),
		audit.WithContext(batchIDsContext(ids)),
	)
	audit.SetOperation(r, "批量删除用户")
	result, err := h.service.BatchDeleteUsers(r.Context(), currentActor(r), ids, false)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	audit.SetContext(r, batchResultAuditContext(result))
	httpapi.WriteSuccessMessage(w, "批量删除完成", result)
}

func (h *Handler) retryBatchDeleteUsers(w http.ResponseWriter, r *http.Request) {
	ids, ok := h.decodeUserBatchIDs(w, r)
	if !ok {
		return
	}
	audit.SetObject(
		r,
		"system.users",
		"",
		audit.WithChangedFields("ids", "retry"),
		audit.WithContext(batchIDsContext(ids)),
	)
	audit.SetOperation(r, "重试批量删除用户")
	result, err := h.service.BatchDeleteUsers(r.Context(), currentActor(r), ids, true)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	audit.SetContext(r, batchResultAuditContext(result))
	httpapi.WriteSuccessMessage(w, "批量删除重试完成", result)
}

type userPasswordResetPayload struct {
	Password             *string `json:"password"`
	ConfirmPassword      *string `json:"confirmPassword"`
	ConfirmPasswordSnake *string `json:"confirm_password"`
}

func (h *Handler) resetUserPassword(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	var payload userPasswordResetPayload
	if err := decodeJSONBody(w, r, &payload); err != nil {
		writeValidationFailure(w)
		return
	}
	confirm := payload.ConfirmPassword
	if confirm == nil {
		confirm = payload.ConfirmPasswordSnake
	}
	if payload.Password == nil || confirm == nil {
		writeValidationFailure(w)
		return
	}
	audit.SetObject(r, "system.users", id, audit.WithChangedFields("password"))
	audit.SetOperation(r, "重置用户密码")
	if err := validateUserPassword(
		*payload.Password,
		h.service.config.PasswordMinLength,
		h.service.config.PasswordMaxLength,
	); err != nil {
		writeAPIError(w, err)
		return
	}
	if *payload.Password != *confirm {
		writeValidationFailure(w)
		return
	}
	if err := h.service.ResetUserPassword(r.Context(), currentActor(r), id, UserResetPasswordInput{
		Password: payload.Password,
	}); err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccessMessage(w, "密码重置成功", nil)
}

func (h *Handler) resetUserPasswordToDefault(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	audit.SetObject(r, "system.users", id, audit.WithChangedFields("password"))
	audit.SetOperation(r, "重置用户密码为默认")
	if err := h.service.ResetUserPassword(r.Context(), currentActor(r), id, UserResetPasswordInput{}); err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccessMessage(w, "密码重置成功", nil)
}

func (h *Handler) getUserPermissions(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	result, err := h.service.GetUserPermissions(r.Context(), currentActor(r), id)
	if err != nil {
		writeAPIError(w, err)
		return
	}
	httpapi.WriteSuccess(w, result)
}
