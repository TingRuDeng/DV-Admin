package files

import (
	"errors"
	"mime"
	"net/http"
	"os"
	"strings"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/media"
	"github.com/go-chi/chi/v5"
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

func (h *Handler) RegisterRoutes(router chi.Router) {
	router.With(h.middlewares()...).Post("/api/v1/files/", h.upload)
	router.With(h.middlewares()...).Delete("/api/v1/files/", h.delete)
}

func (h *Handler) upload(writer http.ResponseWriter, request *http.Request) {
	principal, ok := auth.CurrentPrincipal(request.Context())
	if !ok {
		httpapi.WriteError(writer, http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid, "未提供认证令牌")
		return
	}
	audit.SetObject(request, "files", "", audit.WithChangedFields("file"))
	audit.SetOperation(request, "上传文件")
	mediaType, _, parseErr := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if parseErr != nil || !strings.EqualFold(mediaType, "multipart/form-data") {
		writeAPIError(writer, validationError("文件名不能为空"))
		return
	}
	reader, err := request.MultipartReader()
	if err != nil {
		writeAPIError(writer, validationError("文件名不能为空"))
		return
	}
	var relativePath string
	var originalName string
	for {
		part, nextErr := reader.NextPart()
		if nextErr != nil {
			break
		}
		if part.FormName() != "file" {
			_ = part.Close()
			continue
		}
		originalName = part.FileName()
		if strings.TrimSpace(originalName) == "" {
			_ = part.Close()
			writeAPIError(writer, validationError("文件名不能为空"))
			return
		}
		if !media.AllowedFile(originalName) {
			_ = part.Close()
			writeAPIError(writer, validationError("不支持的文件类型"))
			return
		}
		relativePath, err = h.service.SaveUpload(part, originalName, principal.ID)
		_ = part.Close()
		if err != nil {
			var tooLarge *media.FileTooLargeError
			if errors.As(err, &tooLarge) {
				writeAPIError(writer, validationError(tooLarge.Error()))
				return
			}
			writeAPIError(writer, validationError("文件上传失败"))
			return
		}
		break
	}
	if relativePath == "" {
		writeAPIError(writer, validationError("文件名不能为空"))
		return
	}
	audit.SetObject(request, "files", relativePath, audit.WithChangedFields("file"))
	fileURL := "/media/" + relativePath
	result := FileUploadOut{
		Name: originalName,
		URL:  fileURL,
		Path: relativePath,
	}
	httpapi.WriteSuccessMessage(writer, "文件上传成功", result)
}

func (h *Handler) delete(writer http.ResponseWriter, request *http.Request) {
	principal, ok := auth.CurrentPrincipal(request.Context())
	if !ok {
		httpapi.WriteError(writer, http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid, "未提供认证令牌")
		return
	}
	audit.SetObject(request, "files", "", audit.WithChangedFields("filePath"))
	audit.SetOperation(request, "删除文件")
	query := request.URL.Query()
	rawPath := query.Get("filePath")
	if rawPath == "" {
		rawPath = query.Get("file_path")
	}
	normalized, err := media.NormalizeRelativePath(rawPath)
	if err != nil {
		writeAPIError(writer, validationError("非法的文件路径"))
		return
	}
	if err := media.EnsureUserFileOwner(normalized, principal.ID); err != nil {
		writeAPIError(writer, permissionDeniedError("无权删除该文件"))
		return
	}
	resolved, err := media.ResolveExistingPath(h.service.MediaRoot(), normalized)
	if err != nil {
		writeAPIError(writer, validationError("非法的文件路径"))
		return
	}
	info, statErr := os.Stat(resolved)
	if statErr != nil || !info.Mode().IsRegular() {
		writeAPIError(writer, validationError("文件不存在"))
		return
	}
	if removeErr := os.Remove(resolved); removeErr != nil {
		writeAPIError(writer, validationError("文件不存在"))
		return
	}
	audit.SetObject(request, "files", normalized, audit.WithChangedFields("filePath"))
	httpapi.WriteSuccessMessage(writer, "文件删除成功", nil)
}
