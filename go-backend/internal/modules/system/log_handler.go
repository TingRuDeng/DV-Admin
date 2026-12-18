package system

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/go-chi/chi/v5"
)

func (h *Handler) registerLogRoutes(routes *httpapi.RouteRegistry) {
	routes.Get("/api/v1/system/logs/page", "listLogs", "logs_page", true, "system:logs:query", h.listLogs, h.middlewares("system:logs:query")...)
	routes.Get("/api/v1/system/logs/visit-trend", "getLogVisitTrend", "", true, "system:logs:query", h.getVisitTrend, h.middlewares("system:logs:query")...)
	routes.Get("/api/v1/system/logs/visit-stats", "getLogVisitStats", "", true, "system:logs:query", h.getVisitStats, h.middlewares("system:logs:query")...)
	routes.Delete("/api/v1/system/logs/clear/{days}", "clearOldLogs", "", true, "system:logs:delete", h.clearOldLogs, h.middlewares("system:logs:delete")...)
	routes.Delete("/api/v1/system/logs/{ids}", "deleteLogs", "", true, "system:logs:delete", h.deleteLogs, h.middlewares("system:logs:delete")...)
	routes.Get("/api/v1/system/logs/{id}", "getLogDetail", "logs_detail", true, "system:logs:query", h.getLogDetail, h.middlewares("system:logs:query")...)
}

func parseLogDateTime(raw string) (*time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, validationError("必须是 ISO 8601 日期时间")
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			value := parsed
			return &value, nil
		}
	}
	for _, layout := range []string{
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02",
	} {
		if parsed, err := time.ParseInLocation(layout, trimmed, shanghaiLocation); err == nil {
			value := parsed
			return &value, nil
		}
	}
	return nil, validationError("必须是 ISO 8601 日期时间")
}

func (h *Handler) listLogs(writer http.ResponseWriter, request *http.Request) {
	page, pageSize, err := parsePagination(request)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	query := request.URL.Query()
	params := LogPageParams{
		Page:       page,
		PageSize:   pageSize,
		Username:   query.Get("username"),
		Operation:  query.Get("operation"),
		RequestID:  strings.TrimSpace(query.Get("requestId")),
		ObjectType: strings.TrimSpace(query.Get("objectType")),
		ObjectID:   strings.TrimSpace(query.Get("objectId")),
		Method:     strings.TrimSpace(query.Get("method")),
	}
	if len(params.RequestID) > 64 {
		writeAPIError(writer, validationError("requestId 长度不能超过 64 个字符"))
		return
	}
	if len(params.ObjectType) > 100 {
		writeAPIError(writer, validationError("objectType 长度不能超过 100 个字符"))
		return
	}
	if len(params.ObjectID) > 255 {
		writeAPIError(writer, validationError("objectId 长度不能超过 255 个字符"))
		return
	}
	if query.Has("status") {
		raw := strings.TrimSpace(query.Get("status"))
		parsed, parseErr := strconv.Atoi(raw)
		if raw == "" || parseErr != nil {
			writeAPIError(writer, validationError("status 必须是整数"))
			return
		}
		params.Status = &parsed
	}
	if query.Has("startTime") {
		parsed, parseErr := parseLogDateTime(query.Get("startTime"))
		if parseErr != nil {
			writeAPIError(writer, parseErr)
			return
		}
		params.StartTime = parsed
	}
	if query.Has("endTime") {
		parsed, parseErr := parseLogDateTime(query.Get("endTime"))
		if parseErr != nil {
			writeAPIError(writer, parseErr)
			return
		}
		params.EndTime = parsed
	}
	result, err := h.service.ListLogs(request.Context(), currentActor(request), params)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccess(writer, result)
}

func (h *Handler) getLogDetail(writer http.ResponseWriter, request *http.Request) {
	id, err := parsePathID(request)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	result, err := h.service.GetLogDetail(request.Context(), currentActor(request), id)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccess(writer, result)
}

func (h *Handler) getVisitTrend(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	var startTime, endTime *time.Time
	if query.Has("startDate") {
		parsed, err := parseLogDateTime(query.Get("startDate"))
		if err != nil {
			writeAPIError(writer, err)
			return
		}
		startTime = parsed
	} else if query.Has("start_date") {
		parsed, err := parseLogDateTime(query.Get("start_date"))
		if err != nil {
			writeAPIError(writer, err)
			return
		}
		startTime = parsed
	}
	if query.Has("endDate") {
		parsed, err := parseLogDateTime(query.Get("endDate"))
		if err != nil {
			writeAPIError(writer, err)
			return
		}
		endTime = parsed
	} else if query.Has("end_date") {
		parsed, err := parseLogDateTime(query.Get("end_date"))
		if err != nil {
			writeAPIError(writer, err)
			return
		}
		endTime = parsed
	}
	result, err := h.service.GetVisitTrend(request.Context(), currentActor(request), startTime, endTime)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccess(writer, result)
}

func (h *Handler) getVisitStats(writer http.ResponseWriter, request *http.Request) {
	result, err := h.service.GetVisitStats(request.Context(), currentActor(request))
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccess(writer, result)
}

func parsePositiveIDList(raw, invalidMessage, emptyMessage string) ([]int32, error) {
	parts := strings.Split(raw, ",")
	result := make([]int32, 0, len(parts))
	seen := make(map[int32]struct{}, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		parsed, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil || parsed < 1 || parsed > math.MaxInt32 {
			return nil, validationError(invalidMessage)
		}
		id := int32(parsed)
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	if len(result) == 0 {
		return nil, validationError(emptyMessage)
	}
	return result, nil
}

func batchIDsContext(ids []int32) map[string]any {
	batchIDs := make([]string, 0, len(ids))
	for index, id := range ids {
		if index >= 100 {
			break
		}
		batchIDs = append(batchIDs, strconv.FormatInt(int64(id), 10))
	}
	return map[string]any{
		"batchCount": len(ids),
		"batchIds":   batchIDs,
	}
}

func (h *Handler) deleteLogs(writer http.ResponseWriter, request *http.Request) {
	ids, err := parsePositiveIDList(
		chi.URLParam(request, "ids"),
		"日志 ID 必须是正整数列表",
		"日志 ID 必须是正整数列表",
	)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	audit.SetObject(
		request,
		"system.logs",
		"",
		audit.WithChangedFields("ids"),
		audit.WithContext(batchIDsContext(ids)),
	)
	audit.SetOperation(request, "删除操作日志")
	deleted, err := h.service.DeleteLogs(request.Context(), currentActor(request), ids)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	audit.SetContext(request, map[string]any{
		"successCount": deleted,
		"failedCount":  0,
		"failureCodes": []string{},
	})
	httpapi.WriteSuccessMessage(writer, "成功删除 "+strconv.FormatInt(deleted, 10)+" 条日志", nil)
}

func (h *Handler) clearOldLogs(writer http.ResponseWriter, request *http.Request) {
	raw := strings.TrimSpace(chi.URLParam(request, "days"))
	days, err := strconv.Atoi(raw)
	if err != nil || days < 1 || days > maxLogRetentionDays {
		writeAPIError(writer, validationError("保留天数必须在 1–36500 之间"))
		return
	}
	audit.SetObject(
		request,
		"system.logs",
		"",
		audit.WithChangedFields("days"),
		audit.WithContext(map[string]any{"days": days}),
	)
	audit.SetOperation(request, "清理历史日志")
	deleted, err := h.service.ClearOldLogs(request.Context(), currentActor(request), days)
	if err != nil {
		writeAPIError(writer, err)
		return
	}
	httpapi.WriteSuccessMessage(writer, "成功清理 "+strconv.FormatInt(deleted, 10)+" 条历史日志", nil)
}
