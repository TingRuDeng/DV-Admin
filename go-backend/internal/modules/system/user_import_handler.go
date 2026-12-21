package system

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/media"
)

func (h *Handler) downloadUserImportTemplate(writer http.ResponseWriter, request *http.Request) {
	result, err := BuildUserImportTemplate()
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccess(writer, result)
}

func parseImportDeptQuery(request *http.Request) (*int32, error) {
	query := request.URL.Query()
	raw := ""
	present := false
	if query.Has("deptId") {
		raw = query.Get("deptId")
		present = true
	} else if query.Has("dept_id") {
		raw = query.Get("dept_id")
		present = true
	}
	if !present || strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	parsed, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || parsed < -2147483648 || parsed > 2147483647 {
		return nil, validationError("deptId 必须为整数")
	}
	value := int32(parsed)
	return &value, nil
}

func nextUploadPart(reader *multipart.Reader, names map[string]struct{}) (*multipart.Part, error) {
	for {
		part, err := reader.NextPart()
		if err != nil {
			return nil, err
		}
		if _, wanted := names[part.FormName()]; wanted {
			return part, nil
		}
		_ = part.Close()
	}
}

func (h *Handler) importUsers(writer http.ResponseWriter, request *http.Request) {
	defaultDeptID, err := parseImportDeptQuery(request)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	audit.SetObject(
		request,
		"system.users",
		"",
		audit.WithChangedFields("file", "deptId"),
	)
	audit.SetOperation(request, "导入用户")
	mediaType, _, parseErr := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if parseErr != nil || !strings.EqualFold(mediaType, "multipart/form-data") {
		writeValidationFailure(writer)
		return
	}
	reader, err := request.MultipartReader()
	if err != nil {
		writeValidationFailure(writer)
		return
	}
	part, err := nextUploadPart(reader, map[string]struct{}{"file": {}})
	if err != nil {
		if errors.Is(err, io.EOF) {
			writeAPIError(writer, validationError("文件不能为空"))
			return
		}
		writeValidationFailure(writer)
		return
	}
	defer func() { _ = part.Close() }()
	filename := part.FileName()
	if strings.TrimSpace(filename) == "" {
		writeAPIError(writer, validationError("文件不能为空"))
		return
	}
	if !strings.EqualFold(fileExtension(filename), ".xlsx") {
		writeAPIError(writer, validationError("文件格式错误，仅支持 .xlsx 格式"))
		return
	}
	maxUpload := int64(h.service.config.MaxUploadSize)
	content, readErr := io.ReadAll(io.LimitReader(part, maxUpload+1))
	if readErr != nil {
		writeAPIError(writer, validationError("文件上传失败"))
		return
	}
	if int64(len(content)) > maxUpload {
		writeAPIError(
			writer,
			validationError("文件大小不能超过 "+media.FormatFileSize(maxUpload)),
		)
		return
	}
	result, err := h.service.ImportUsers(
		request.Context(),
		currentActor(request),
		content,
		defaultDeptID,
	)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	processed := result.ValidCount + result.SkippedCount + result.InvalidCount
	audit.SetContext(request, map[string]any{
		"batchCount":     processed,
		"processedCount": processed,
		"successCount":   result.ValidCount,
		"failedCount":    result.InvalidCount,
	})
	httpapi.WriteSuccessMessage(writer, "导入完成", result)
}

func fileExtension(name string) string {
	index := strings.LastIndex(name, ".")
	if index < 0 {
		return ""
	}
	return name[index:]
}

type exportFilterPayload struct {
	Search        *string `json:"search"`
	IsActive      *int32  `json:"isActive"`
	IsActiveSnake *int32  `json:"is_active"`
	DeptID        *int32  `json:"deptId"`
	Dept          *int32  `json:"dept"`
	DeptIDSnake   *int32  `json:"dept_id"`
	RoleID        *int32  `json:"roleId"`
	RoleIDSnake   *int32  `json:"role_id"`
	Ordering      *string `json:"ordering"`
}

func parseOptionalQueryInt32(request *http.Request, keys ...string) (*int32, error) {
	query := request.URL.Query()
	for _, key := range keys {
		if !query.Has(key) {
			continue
		}
		raw := strings.TrimSpace(query.Get(key))
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if raw == "" || err != nil || parsed < -2147483648 || parsed > 2147483647 {
			return nil, unprocessableError()
		}
		value := int32(parsed)
		return &value, nil
	}
	return nil, nil
}

func (h *Handler) parseExportUserFilters(request *http.Request) (UserPageParams, error) {
	params := UserPageParams{
		Search:   request.URL.Query().Get("search"),
		Ordering: strings.TrimSpace(request.URL.Query().Get("ordering")),
	}
	isActive, err := parseOptionalQueryInt32(request, "isActive", "is_active")
	if err != nil {
		return UserPageParams{}, err
	}
	deptID, err := parseOptionalQueryInt32(request, "deptId", "dept", "dept_id")
	if err != nil {
		return UserPageParams{}, err
	}
	roleID, err := parseOptionalQueryInt32(request, "roleId", "role_id")
	if err != nil {
		return UserPageParams{}, err
	}
	params.IsActive = isActive
	params.DeptID = deptID
	params.RoleID = roleID
	contentType := strings.ToLower(request.Header.Get("Content-Type"))
	if strings.Contains(contentType, "application/json") && request.Body != nil {
		var payload exportFilterPayload
		decoder := json.NewDecoder(request.Body)
		decodeErr := decoder.Decode(&payload)
		if decodeErr != nil && !errors.Is(decodeErr, io.EOF) {
			return UserPageParams{}, unprocessableError()
		}
		if decodeErr == nil {
			if payload.Search != nil {
				params.Search = *payload.Search
			}
			if value := firstInt32(payload.IsActive, payload.IsActiveSnake); value != nil {
				params.IsActive = value
			}
			if value := firstInt32(payload.DeptID, firstInt32(payload.Dept, payload.DeptIDSnake)); value != nil {
				params.DeptID = value
			}
			if value := firstInt32(payload.RoleID, payload.RoleIDSnake); value != nil {
				params.RoleID = value
			}
			if payload.Ordering != nil {
				params.Ordering = strings.TrimSpace(*payload.Ordering)
			}
		}
	}
	return params, nil
}

func (h *Handler) exportUsers(writer http.ResponseWriter, request *http.Request) {
	params, err := h.parseExportUserFilters(request)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	audit.SetObject(
		request,
		"system.users",
		"",
		audit.WithChangedFields("export"),
	)
	audit.SetOperation(request, "导出用户")
	result, err := h.service.ExportUsers(request.Context(), currentActor(request), params)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	audit.SetContext(request, map[string]any{
		"exportFields": []string{"filename", "content", "contentType"},
	})
	httpapi.WriteSuccess(writer, result)
}
