package system

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/go-chi/chi/v5"
)

func (h *Handler) personalMiddlewares() []func(http.Handler) http.Handler {
	middlewares := []func(http.Handler) http.Handler{
		auth.RequireAuth(h.authenticator),
	}
	if h.auditMiddleware != nil {
		middlewares = append(middlewares, h.auditMiddleware)
	}
	return middlewares
}

func (h *Handler) registerNoticeRoutes(routes *httpapi.RouteRegistry) {
	routes.Get("/api/v1/system/notices/stream", "streamNoticeEvents", "notices_stream", true, "", h.streamNoticeEvents, auth.RequireAuth(h.authenticator))
	routes.Get("/api/v1/system/notices/page", "listNotices", "notices_page", true, "system:notices:query", h.listNotices, h.middlewares("system:notices:query")...)
	routes.Get("/api/v1/system/notices/{id}/form", "getNoticeForm", "notices_form", true, "system:notices:query", h.getNoticeForm, h.middlewares("system:notices:query")...)
	routes.Post("/api/v1/system/notices", "createNotice", "notices_create", true, "system:notices:add", h.createNotice, h.middlewares("system:notices:add")...)
	routes.Post("/api/v1/system/notices/", "createNoticeAlias", "", true, "system:notices:add", h.createNotice, h.middlewares("system:notices:add")...)
	routes.Put("/api/v1/system/notices/{id}", "updateNotice", "notices_update", true, "system:notices:edit", h.updateNotice, h.middlewares("system:notices:edit")...)
	routes.Delete("/api/v1/system/notices", "batchDeleteNoticesNoSlash", "", true, "system:notices:delete", h.batchDeleteNotices, h.middlewares("system:notices:delete")...)
	routes.Delete("/api/v1/system/notices/", "batchDeleteNotices", "notices_delete", true, "system:notices:delete", h.batchDeleteNotices, h.middlewares("system:notices:delete")...)
	routes.Post("/api/v1/system/notices/batch-delete/retry/", "retryBatchDeleteNotices", "notices_delete_retry", true, "system:notices:delete", h.retryBatchDeleteNotices, h.middlewares("system:notices:delete")...)
	routes.Delete("/api/v1/system/notices/{ids}", "deleteNoticesLegacy", "", true, "system:notices:delete", h.deleteNoticesLegacy, h.middlewares("system:notices:delete")...)
	routes.Put("/api/v1/system/notices/{id}/publish", "publishNotice", "notices_publish", true, "system:notices:publish", h.publishNotice, h.middlewares("system:notices:publish")...)
	routes.Put("/api/v1/system/notices/{id}/revoke", "revokeNotice", "notices_revoke", true, "system:notices:revoke", h.revokeNotice, h.middlewares("system:notices:revoke")...)
	routes.Get("/api/v1/system/notices/my-page/", "listMyNotices", "notices_my_page", true, "", h.listMyNotices, h.personalMiddlewares()...)
	routes.Get("/api/v1/system/notices/{id}/detail", "getNoticeDetail", "notices_detail", true, "", h.getNoticeDetail, h.personalMiddlewares()...)
	routes.Put("/api/v1/system/notices/read-all", "readAllNotices", "notices_read_all", true, "", h.readAllNotices, h.personalMiddlewares()...)
}

type noticePayload struct {
	Title              *string         `json:"title"`
	Content            *string         `json:"content"`
	Type               *int32          `json:"type"`
	Level              *string         `json:"level"`
	TargetType         *int32          `json:"targetType"`
	TargetTypeSnake    *int32          `json:"target_type"`
	TargetUserIDs      json.RawMessage `json:"targetUserIds"`
	TargetUserIDsSnake json.RawMessage `json:"target_user_ids"`
}

func parseNoticeTargetIDs(raw json.RawMessage) ([]int32, bool, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, false, nil
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return nil, true, nil
	}
	if trimmed[0] == '[' {
		var values []int64
		if err := json.Unmarshal(trimmed, &values); err != nil {
			return nil, false, err
		}
		ids, err := normalizeNoticeTargetIDValues(values)
		return ids, true, err
	}
	if trimmed[0] == '"' {
		var text string
		if err := json.Unmarshal(trimmed, &text); err != nil {
			return nil, false, err
		}
		ids, err := parseCommaSeparatedIDs(text)
		return ids, true, err
	}
	var single int64
	if err := json.Unmarshal(trimmed, &single); err != nil {
		return nil, false, err
	}
	ids, err := normalizeNoticeTargetIDValues([]int64{single})
	return ids, true, err
}

func parseCommaSeparatedIDs(raw string) ([]int32, error) {
	values := make([]int64, 0)
	for _, part := range strings.Split(raw, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		parsed, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil {
			return nil, validationError("目标用户 ID 必须为正整数")
		}
		values = append(values, parsed)
	}
	return normalizeNoticeTargetIDValues(values)
}

func normalizeNoticeTargetIDValues(values []int64) ([]int32, error) {
	ids := make([]int32, 0, len(values))
	seen := make(map[int32]struct{}, len(values))
	for _, parsed := range values {
		if parsed < 1 || parsed > math.MaxInt32 {
			return nil, validationError("目标用户 ID 必须为正整数")
		}
		id := int32(parsed)
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids, nil
}

func noticeChangedFields(payload noticePayload, targetPresent bool) []string {
	fields := make([]string, 0, 6)
	if payload.Title != nil {
		fields = append(fields, "title")
	}
	if payload.Content != nil {
		fields = append(fields, "content")
	}
	if payload.Type != nil {
		fields = append(fields, "type")
	}
	if payload.Level != nil {
		fields = append(fields, "level")
	}
	if payload.TargetType != nil || payload.TargetTypeSnake != nil {
		fields = append(fields, "targetType")
	}
	if targetPresent {
		fields = append(fields, "targetUserIds")
	}
	return fields
}

func (h *Handler) listNotices(writer http.ResponseWriter, request *http.Request) {
	page, pageSize, err := parsePagination(request)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	query := request.URL.Query()
	params := NoticePageParams{
		Page:     page,
		PageSize: pageSize,
		Title:    query.Get("title"),
	}
	if query.Has("publishStatus") {
		raw := strings.TrimSpace(query.Get("publishStatus"))
		parsed, parseErr := strconv.ParseInt(raw, 10, 64)
		if raw == "" || parseErr != nil || parsed < -2147483648 || parsed > 2147483647 {
			writeAPIError(writer, unprocessableError())
			return
		}
		value := int32(parsed)
		params.PublishStatus = &value
	}
	result, err := h.service.ListNotices(request.Context(), currentActor(request), params)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccess(writer, result)
}

func (h *Handler) getNoticeForm(writer http.ResponseWriter, request *http.Request) {
	id, err := parsePathID(request)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	result, err := h.service.GetNoticeForm(request.Context(), currentActor(request), id)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccess(writer, result)
}

func (h *Handler) createNotice(writer http.ResponseWriter, request *http.Request) {
	var payload noticePayload
	if err := decodeJSONBody(writer, request, &payload); err != nil || payload.Title == nil || payload.Content == nil {
		writeValidationFailure(writer)
		return
	}
	targetIDs, targetPresent, err := parseNoticeTargetIDs(payload.TargetUserIDs)
	if err != nil {
		writeNoticeParseError(writer, err)
		return
	}
	if !targetPresent || len(payload.TargetUserIDs) == 0 {
		snakeIDs, snakePresent, snakeErr := parseNoticeTargetIDs(payload.TargetUserIDsSnake)
		if snakeErr != nil {
			writeNoticeParseError(writer, snakeErr)
			return
		}
		if snakePresent {
			targetIDs = snakeIDs
			targetPresent = true
		}
	}
	input := NoticeCreateInput{
		Title:         *payload.Title,
		Content:       *payload.Content,
		Type:          0,
		Level:         "L",
		TargetType:    1,
		TargetUserIDs: targetIDs,
	}
	if payload.Type != nil {
		input.Type = *payload.Type
	}
	if payload.Level != nil {
		input.Level = *payload.Level
	}
	if value := firstInt32(payload.TargetType, payload.TargetTypeSnake); value != nil {
		input.TargetType = *value
	}
	changedFields := noticeChangedFields(payload, targetPresent)
	audit.SetObject(
		request,
		"system.notices",
		"",
		audit.WithChangedFields(changedFields...),
		audit.WithOperation("创建通知公告"),
	)
	result, err := h.service.CreateNotice(request.Context(), currentActor(request), input)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	audit.SetObject(
		request,
		"system.notices",
		result.ID,
		audit.WithChangedFields(changedFields...),
		audit.WithOperation("创建通知公告"),
	)
	httpapi.WriteSuccessMessage(writer, "创建成功", result)
}

func (h *Handler) updateNotice(writer http.ResponseWriter, request *http.Request) {
	id, err := parsePathID(request)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	var payload noticePayload
	if err := decodeJSONBody(writer, request, &payload); err != nil {
		writeValidationFailure(writer)
		return
	}
	targetIDs, targetPresent, err := parseNoticeTargetIDs(payload.TargetUserIDs)
	if err != nil {
		writeNoticeParseError(writer, err)
		return
	}
	if !targetPresent {
		snakeIDs, snakePresent, snakeErr := parseNoticeTargetIDs(payload.TargetUserIDsSnake)
		if snakeErr != nil {
			writeNoticeParseError(writer, snakeErr)
			return
		}
		if snakePresent {
			targetIDs = snakeIDs
			targetPresent = true
		}
	}
	input := NoticeUpdateInput{
		Title:      payload.Title,
		Content:    payload.Content,
		Type:       payload.Type,
		Level:      payload.Level,
		TargetType: firstInt32(payload.TargetType, payload.TargetTypeSnake),
	}
	if targetPresent && targetIDs != nil {
		copied := append([]int32{}, targetIDs...)
		input.TargetUserIDs = &copied
	}
	changedFields := noticeChangedFields(payload, targetPresent)
	audit.SetObject(
		request,
		"system.notices",
		id,
		audit.WithChangedFields(changedFields...),
		audit.WithOperation("更新通知公告"),
	)
	result, err := h.service.UpdateNotice(request.Context(), currentActor(request), id, input)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccessMessage(writer, "更新成功", result)
}

func (h *Handler) recordNoticeBatchAudit(
	request *http.Request,
	ids []int32,
	retry bool,
	result BatchDeleteResult,
) {
	setNoticeBatchAudit(request, ids, retry)
	audit.SetContext(request, batchResultAuditContext(result))
}

func setNoticeBatchAudit(request *http.Request, ids []int32, retry bool) {
	fields := []string{"ids"}
	operation := "批量删除通知公告"
	if retry {
		fields = append(fields, "retry")
		operation = "重试批量删除通知公告"
	}
	audit.SetObject(
		request,
		"system.notices",
		"",
		audit.WithChangedFields(fields...),
		audit.WithContext(batchIDsContext(ids)),
		audit.WithOperation(operation),
	)
}

func writeNoticeParseError(writer http.ResponseWriter, err error) {
	var apiError *httpapi.APIError
	if errors.As(err, &apiError) {
		httpapi.WriteAPIError(writer, apiError)
		return
	}
	writeValidationFailure(writer)
}

func (h *Handler) decodeNoticeBatchIDs(writer http.ResponseWriter, request *http.Request) ([]int32, bool) {
	var payload idsPayload
	if err := decodeJSONBody(writer, request, &payload); err != nil {
		writeValidationFailure(writer)
		return nil, false
	}
	ids, err := normalizeBatchIDs(payload.IDs, "通知", true)
	if err != nil {
		writeAPIError(writer, err)
		return nil, false
	}
	return ids, true
}

func (h *Handler) batchDeleteNotices(writer http.ResponseWriter, request *http.Request) {
	ids, ok := h.decodeNoticeBatchIDs(writer, request)
	if !ok {
		return
	}
	setNoticeBatchAudit(request, ids, false)
	result, err := h.service.BatchDeleteNotices(request.Context(), currentActor(request), ids, false)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	h.recordNoticeBatchAudit(request, ids, false, result)
	httpapi.WriteSuccessMessage(writer, "批量删除完成", result)
}

func (h *Handler) retryBatchDeleteNotices(writer http.ResponseWriter, request *http.Request) {
	ids, ok := h.decodeNoticeBatchIDs(writer, request)
	if !ok {
		return
	}
	setNoticeBatchAudit(request, ids, true)
	result, err := h.service.BatchDeleteNotices(request.Context(), currentActor(request), ids, true)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	h.recordNoticeBatchAudit(request, ids, true, result)
	httpapi.WriteSuccessMessage(writer, "批量删除重试完成", result)
}

func (h *Handler) deleteNoticesLegacy(writer http.ResponseWriter, request *http.Request) {
	raw := chi.URLParam(request, "ids")
	ids, err := parsePositiveIDList(raw, "通知 ID 必须为正整数", "通知 ID 列表不能为空")
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	setNoticeBatchAudit(request, ids, false)
	result, err := h.service.BatchDeleteNotices(request.Context(), currentActor(request), ids, false)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	audit.SetContext(request, map[string]any{
		"processedCount": result.ProcessedCount,
		"successCount":   result.SuccessCount,
		"failedCount":    result.FailedCount,
		"failureCodes":   sortedFailureCodes(result.Failures),
	})
	httpapi.WriteSuccessMessage(writer, "批量删除完成", result)
}

func (h *Handler) publishNotice(writer http.ResponseWriter, request *http.Request) {
	id, err := parsePathID(request)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	audit.SetObject(
		request,
		"system.notices",
		id,
		audit.WithChangedFields("publishStatus"),
		audit.WithOperation("发布通知公告"),
	)
	if err := h.service.PublishNotice(request.Context(), currentActor(request), id); err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccessMessage(writer, "发布成功", nil)
}

func (h *Handler) revokeNotice(writer http.ResponseWriter, request *http.Request) {
	id, err := parsePathID(request)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	audit.SetObject(
		request,
		"system.notices",
		id,
		audit.WithChangedFields("publishStatus"),
		audit.WithOperation("撤回通知公告"),
	)
	if err := h.service.RevokeNotice(request.Context(), currentActor(request), id); err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccessMessage(writer, "撤回成功", nil)
}

func (h *Handler) listMyNotices(writer http.ResponseWriter, request *http.Request) {
	principal, ok := auth.CurrentPrincipal(request.Context())
	if !ok {
		httpapi.WriteError(writer, http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid, "未提供认证令牌")
		return
	}
	page, pageSize, err := parsePagination(request)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	query := request.URL.Query()
	params := NoticeMyPageParams{
		UserID:   principal.ID,
		Page:     page,
		PageSize: pageSize,
		Title:    query.Get("title"),
	}
	if query.Has("isRead") {
		raw := strings.TrimSpace(query.Get("isRead"))
		parsed, parseErr := strconv.Atoi(raw)
		if raw == "" || parseErr != nil {
			writeAPIError(writer, validationError("isRead 只能为 0 或 1"))
			return
		}
		if parsed != 0 && parsed != 1 {
			writeAPIError(writer, validationError("isRead 只能为 0 或 1"))
			return
		}
		params.IsRead = &parsed
	}
	result, err := h.service.ListMyNotices(request.Context(), currentActor(request), params)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccess(writer, result)
}

func (h *Handler) getNoticeDetail(writer http.ResponseWriter, request *http.Request) {
	principal, ok := auth.CurrentPrincipal(request.Context())
	if !ok {
		httpapi.WriteError(writer, http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid, "未提供认证令牌")
		return
	}
	id, err := parsePathID(request)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	result, err := h.service.GetNoticeDetail(request.Context(), principal.ID, id)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccess(writer, result)
}

func (h *Handler) readAllNotices(writer http.ResponseWriter, request *http.Request) {
	principal, ok := auth.CurrentPrincipal(request.Context())
	if !ok {
		httpapi.WriteError(writer, http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid, "未提供认证令牌")
		return
	}
	audit.SetObject(
		request,
		"system.notices",
		"",
		audit.WithChangedFields("readAll"),
		audit.WithOperation("通知全部已读"),
	)
	if err := h.service.ReadAllNotices(request.Context(), principal.ID); err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccessMessage(writer, "操作成功", nil)
}
