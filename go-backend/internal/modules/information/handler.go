package information

import (
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/media"
)

type Handler struct {
	service         *Service
	authenticator   auth.TokenAuthenticator
	auditMiddleware func(http.Handler) http.Handler
}

func NewHandler(service *Service, authenticator auth.TokenAuthenticator) *Handler {
	return &Handler{service: service, authenticator: authenticator}
}

func (h *Handler) WithAudit(middleware func(http.Handler) http.Handler) *Handler {
	h.auditMiddleware = middleware
	return h
}

func (h *Handler) middlewares() []func(http.Handler) http.Handler {
	middlewares := []func(http.Handler) http.Handler{
		auth.RequireAuth(h.authenticator),
	}
	if h.auditMiddleware != nil {
		middlewares = append(middlewares, h.auditMiddleware)
	}
	return middlewares
}

func (h *Handler) RegisterRoutes(routes *httpapi.RouteRegistry) {
	middlewares := h.middlewares()
	routes.Get("/api/v1/information/password-policy", "getPasswordPolicy", "information_password_policy", true, "", h.getPasswordPolicy, middlewares...)
	routes.Get("/api/v1/information/profile/", "getProfile", "information_profile", true, "", h.getProfile, middlewares...)
	routes.Put("/api/v1/information/profile/", "updateProfile", "information_profile_update", true, "", h.updateProfile, middlewares...)
	routes.Put("/api/v1/information/password", "changePassword", "information_password", true, "", h.changePassword, middlewares...)
	routes.Put("/api/v1/information/password/", "changePasswordAlias", "", true, "", h.changePassword, middlewares...)
	routes.Post("/api/v1/information/change-avatar/", "changeAvatar", "information_avatar", true, "", h.changeAvatar, middlewares...)
}

func decodeJSON(writer http.ResponseWriter, request *http.Request, destination any) error {
	if request.Body == nil {
		return io.EOF
	}
	limited := http.MaxBytesReader(writer, request.Body, 1<<20)
	decoder := json.NewDecoder(limited)
	return decoder.Decode(destination)
}

func (h *Handler) getPasswordPolicy(writer http.ResponseWriter, request *http.Request) {
	httpapi.WriteSuccess(writer, h.service.PasswordPolicy())
}

func (h *Handler) getProfile(writer http.ResponseWriter, request *http.Request) {
	principal, ok := auth.CurrentPrincipal(request.Context())
	if !ok {
		httpapi.WriteError(writer, http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid, "未提供认证令牌")
		return
	}
	result, err := h.service.GetProfile(request.Context(), principal.ID)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccess(writer, result)
}

type profilePayload struct {
	Name   *string `json:"name"`
	Email  *string `json:"email"`
	Mobile *string `json:"mobile"`
	Gender *int32  `json:"gender"`
}

func (h *Handler) updateProfile(writer http.ResponseWriter, request *http.Request) {
	principal, ok := auth.CurrentPrincipal(request.Context())
	if !ok {
		httpapi.WriteError(writer, http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid, "未提供认证令牌")
		return
	}
	var payload profilePayload
	if err := decodeJSON(writer, request, &payload); err != nil {
		httpapi.WriteError(writer, http.StatusUnprocessableEntity, httpapi.CodeUnprocessable, "请求参数验证失败")
		return
	}
	changedFields := make([]string, 0, 4)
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
	audit.SetObject(
		request,
		"system.users",
		principal.ID,
		audit.WithChangedFields(changedFields...),
	)
	audit.SetOperation(request, "更新个人资料")
	result, err := h.service.UpdateProfile(
		request.Context(),
		principal.ID,
		UpdateProfileInput(payload),
	)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccess(writer, result)
}

type passwordPayload struct {
	OldPassword          *string `json:"oldPassword"`
	OldPasswordSnake     *string `json:"old_password"`
	CurrentPassword      *string `json:"currentPassword"`
	NewPassword          *string `json:"newPassword"`
	NewPasswordSnake     *string `json:"new_password"`
	Password             *string `json:"password"`
	ConfirmPassword      *string `json:"confirmPassword"`
	ConfirmPasswordSnake *string `json:"confirm_password"`
}

func firstString(values ...*string) *string {
	for _, value := range values {
		if value != nil {
			return value
		}
	}
	return nil
}

func (h *Handler) changePassword(writer http.ResponseWriter, request *http.Request) {
	principal, ok := auth.CurrentPrincipal(request.Context())
	if !ok {
		httpapi.WriteError(writer, http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid, "未提供认证令牌")
		return
	}
	var payload passwordPayload
	if err := decodeJSON(writer, request, &payload); err != nil {
		httpapi.WriteError(writer, http.StatusUnprocessableEntity, httpapi.CodeUnprocessable, "请求参数验证失败")
		return
	}
	oldPassword := firstString(payload.OldPassword, payload.OldPasswordSnake, payload.CurrentPassword)
	newPassword := firstString(payload.NewPassword, payload.NewPasswordSnake, payload.Password)
	confirmPassword := firstString(payload.ConfirmPassword, payload.ConfirmPasswordSnake)
	if oldPassword == nil || newPassword == nil || confirmPassword == nil {
		httpapi.WriteError(writer, http.StatusUnprocessableEntity, httpapi.CodeUnprocessable, "请求参数验证失败")
		return
	}
	if *newPassword != *confirmPassword {
		httpapi.WriteError(writer, http.StatusUnprocessableEntity, httpapi.CodeUnprocessable, "请求参数验证失败")
		return
	}
	if err := h.service.ValidateNewPassword(*newPassword); err != nil {
		httpapi.WriteError(writer, http.StatusUnprocessableEntity, httpapi.CodeUnprocessable, "请求参数验证失败")
		return
	}
	audit.SetObject(
		request,
		"system.users",
		principal.ID,
		audit.WithChangedFields("oldPassword", "newPassword", "confirmPassword"),
	)
	audit.SetOperation(request, "修改密码")
	if err := h.service.ChangePassword(
		request.Context(),
		principal.ID,
		*oldPassword,
		*newPassword,
	); err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccessMessage(writer, "密码修改成功", nil)
}

func (h *Handler) changeAvatar(writer http.ResponseWriter, request *http.Request) {
	principal, ok := auth.CurrentPrincipal(request.Context())
	if !ok {
		httpapi.WriteError(writer, http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid, "未提供认证令牌")
		return
	}
	audit.SetObject(request, "system.users", principal.ID, audit.WithChangedFields("file"))
	audit.SetOperation(request, "上传头像")
	mediaType, _, parseErr := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if parseErr != nil || !strings.EqualFold(mediaType, "multipart/form-data") {
		httpapi.WriteError(writer, http.StatusBadRequest, httpapi.CodeValidationError, "请求参数验证失败")
		return
	}
	reader, err := request.MultipartReader()
	if err != nil {
		httpapi.WriteError(writer, http.StatusBadRequest, httpapi.CodeValidationError, "请求参数验证失败")
		return
	}
	var target *multipart.Part
	for {
		part, nextErr := reader.NextPart()
		if nextErr != nil {
			break
		}
		name := part.FormName()
		if name == "file" || name == "image" {
			target = part
			break
		}
		_ = part.Close()
	}
	if target == nil {
		writeAPIError(writer, validationError("请求中未包含图片文件"))
		return
	}
	defer func() { _ = target.Close() }()
	filename := target.FileName()
	if strings.TrimSpace(filename) == "" {
		writeAPIError(writer, validationError("文件名不能为空"))
		return
	}
	contentType := target.Header.Get("Content-Type")
	content, readErr := io.ReadAll(io.LimitReader(target, media.MaxAvatarBytes+1))
	if readErr != nil {
		writeAPIError(writer, validationError("头像上传失败"))
		return
	}
	if len(content) < 1 || len(content) > media.MaxAvatarBytes {
		writeAPIError(writer, validationError("Avatar size must be between 1 byte and 2 MiB"))
		return
	}
	result, err := h.service.ChangeAvatar(
		request.Context(),
		principal.ID,
		filename,
		contentType,
		content,
	)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccessMessage(writer, "头像上传成功", result)
}
