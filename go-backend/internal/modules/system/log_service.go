package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	"github.com/jackc/pgx/v5"
)

const (
	maxVisitTrendDays   = 366
	maxLogRetentionDays = 36500
)

var shanghaiLocation = time.FixedZone("Asia/Shanghai", 8*60*60)

type OperationLogOut struct {
	ID             int32          `json:"id"`
	UserID         *int32         `json:"userId"`
	Username       string         `json:"username"`
	Name           string         `json:"name"`
	Operation      string         `json:"operation"`
	Method         string         `json:"method"`
	Path           string         `json:"path"`
	RequestID      string         `json:"requestId"`
	ObjectType     string         `json:"objectType"`
	ObjectID       string         `json:"objectId"`
	QueryParams    string         `json:"queryParams"`
	RequestContext map[string]any `json:"requestContext"`
	RequestBody    string         `json:"requestBody"`
	ResponseStatus int32          `json:"responseStatus"`
	ResponseBody   string         `json:"responseBody"`
	IP             string         `json:"ip"`
	Browser        string         `json:"browser"`
	OS             string         `json:"os"`
	ExecutionTime  int32          `json:"executionTime"`
	Status         int32          `json:"status"`
	ErrorMsg       string         `json:"errorMsg"`
	CreatedAt      time.Time      `json:"createdAt"`
	UpdatedAt      time.Time      `json:"updatedAt"`
}

type VisitTrendOut struct {
	Date  string `json:"date"`
	Count int64  `json:"count"`
}

type TopUserOut struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Count    int64  `json:"count"`
}

type TopPathOut struct {
	Path   string `json:"path"`
	Method string `json:"method"`
	Count  int64  `json:"count"`
}

type VisitStatsOut struct {
	TotalCount       int64        `json:"totalCount"`
	TodayCount       int64        `json:"todayCount"`
	WeekCount        int64        `json:"weekCount"`
	MonthCount       int64        `json:"monthCount"`
	SuccessCount     int64        `json:"successCount"`
	FailCount        int64        `json:"failCount"`
	AvgExecutionTime float64      `json:"avgExecutionTime"`
	TopUsers         []TopUserOut `json:"topUsers"`
	TopPaths         []TopPathOut `json:"topPaths"`
}

type LogPageParams struct {
	Page       int
	PageSize   int
	Username   string
	Operation  string
	RequestID  string
	ObjectType string
	ObjectID   string
	Method     string
	Status     *int
	StartTime  *time.Time
	EndTime    *time.Time
}

func localNow() time.Time {
	return time.Now().In(shanghaiLocation)
}

func parseOperationLogRow(scanner rowScanner) (sqlcgen.SystemOperationLog, error) {
	var row sqlcgen.SystemOperationLog
	err := scanner.Scan(
		&row.ID,
		&row.CreatedAt,
		&row.UpdatedAt,
		&row.UserID,
		&row.Username,
		&row.Name,
		&row.Operation,
		&row.Method,
		&row.Path,
		&row.RequestID,
		&row.ObjectType,
		&row.ObjectID,
		&row.QueryParams,
		&row.RequestContext,
		&row.RequestBody,
		&row.ResponseStatus,
		&row.ResponseBody,
		&row.Ip,
		&row.Browser,
		&row.Os,
		&row.ExecutionTime,
		&row.Status,
		&row.ErrorMsg,
	)
	return row, err
}

func (s *Service) buildLogScopeClauses(
	ctx context.Context,
	db sqlcgen.DBTX,
	actor *auth.Principal,
	alias string,
	args *[]any,
) ([]string, error) {
	if actor == nil {
		return nil, nil
	}
	scope, err := s.scopes.WithDBTX(db).Resolve(ctx, actor.ID, actor.IsSuperuser)
	if err != nil {
		return nil, err
	}
	if scope.All {
		return nil, nil
	}
	predicate := scope.UserIDSubqueryPredicate(alias+".user_id", "u", args)
	return []string{predicate}, nil
}

func (s *Service) canViewPlainLogFields(
	ctx context.Context,
	db sqlcgen.DBTX,
	actor *auth.Principal,
) (bool, error) {
	if actor == nil {
		return true, nil
	}
	return s.fieldPermissions.WithDBTX(db).CanViewPlainFields(ctx, *actor, LogFieldPlainPermission)
}

func (s *Service) serializeOperationLog(
	row sqlcgen.SystemOperationLog,
	canViewPlain bool,
) OperationLogOut {
	requestContext := map[string]any{}
	if len(row.RequestContext) > 0 {
		_ = json.Unmarshal(row.RequestContext, &requestContext)
	}
	requestBody := row.RequestBody
	responseBody := row.ResponseBody
	ip := row.Ip
	if !canViewPlain {
		requestBody = maskPayloadString(requestBody)
		responseBody = maskPayloadString(responseBody)
		ip = maskIPString(ip)
		requestContext = MaskLogRequestContext(requestContext)
	}
	return OperationLogOut{
		ID:             row.ID,
		UserID:         row.UserID,
		Username:       row.Username,
		Name:           row.Name,
		Operation:      row.Operation,
		Method:         row.Method,
		Path:           row.Path,
		RequestID:      row.RequestID,
		ObjectType:     row.ObjectType,
		ObjectID:       row.ObjectID,
		QueryParams:    row.QueryParams,
		RequestContext: requestContext,
		RequestBody:    requestBody,
		ResponseStatus: row.ResponseStatus,
		ResponseBody:   responseBody,
		IP:             ip,
		Browser:        row.Browser,
		OS:             row.Os,
		ExecutionTime:  row.ExecutionTime,
		Status:         row.Status,
		ErrorMsg:       row.ErrorMsg,
		CreatedAt:      timestampValue(row.CreatedAt),
		UpdatedAt:      timestampValue(row.UpdatedAt),
	}
}

func maskPayloadString(value string) string {
	if value == "" {
		return ""
	}
	return MaskedText
}

func maskIPString(value string) string {
	if value == "" {
		return ""
	}
	masked := MaskIP(&value)
	if masked == nil {
		return ""
	}
	return *masked
}

func (s *Service) ListLogs(
	ctx context.Context,
	actor *auth.Principal,
	params LogPageParams,
) (ContractPage[OperationLogOut], error) {
	args := make([]any, 0)
	scopeClauses, err := s.buildLogScopeClauses(ctx, s.pool, actor, "l", &args)
	if err != nil {
		return ContractPage[OperationLogOut]{}, err
	}
	clauses := append([]string{}, scopeClauses...)
	clauses = append(clauses, buildLogListFilterClauses(params, &args)...)
	whereSQL := ""
	if len(clauses) > 0 {
		whereSQL = " WHERE " + strings.Join(clauses, " AND ")
	}
	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM system_operation_log l"+whereSQL, args...).Scan(&total); err != nil {
		return ContractPage[OperationLogOut]{}, err
	}
	pageArgs := append([]any{}, args...)
	pageArgs = append(pageArgs, params.PageSize, (params.Page-1)*params.PageSize)
	listSQL := fmt.Sprintf(`
		SELECT l.id, l.created_at, l.updated_at, l.user_id, l.username, l.name,
		       l.operation, l.method, l.path, l.request_id, l.object_type, l.object_id,
		       l.query_params, l.request_context, l.request_body, l.response_status,
		       l.response_body, l.ip, l.browser, l.os, l.execution_time, l.status, l.error_msg
		FROM system_operation_log l%s
		ORDER BY l.created_at DESC, l.id DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, len(args)+1, len(args)+2)
	rows, err := s.pool.Query(ctx, listSQL, pageArgs...)
	if err != nil {
		return ContractPage[OperationLogOut]{}, err
	}
	defer rows.Close()
	canViewPlain, err := s.canViewPlainLogFields(ctx, s.pool, actor)
	if err != nil {
		return ContractPage[OperationLogOut]{}, err
	}
	list := make([]OperationLogOut, 0)
	for rows.Next() {
		row, scanErr := parseOperationLogRow(rows)
		if scanErr != nil {
			return ContractPage[OperationLogOut]{}, scanErr
		}
		list = append(list, s.serializeOperationLog(row, canViewPlain))
	}
	if err := rows.Err(); err != nil {
		return ContractPage[OperationLogOut]{}, err
	}
	return newContractPage(list, total), nil
}

func buildLogListFilterClauses(params LogPageParams, args *[]any) []string {
	clauses := make([]string, 0)
	if trimmedUsername := strings.TrimSpace(params.Username); trimmedUsername != "" {
		*args = append(*args, "%"+escapeLikePattern(trimmedUsername)+"%")
		clauses = append(
			clauses,
			fmt.Sprintf("(l.username ILIKE $%d OR l.name ILIKE $%d)", len(*args), len(*args)),
		)
	}
	if strings.TrimSpace(params.Operation) != "" {
		*args = append(*args, "%"+escapeLikePattern(strings.TrimSpace(params.Operation))+"%")
		clauses = append(clauses, fmt.Sprintf("l.operation ILIKE $%d", len(*args)))
	}
	if params.RequestID != "" {
		*args = append(*args, params.RequestID)
		clauses = append(clauses, fmt.Sprintf("l.request_id = $%d", len(*args)))
	}
	if params.ObjectType != "" {
		*args = append(*args, params.ObjectType)
		clauses = append(clauses, fmt.Sprintf("l.object_type = $%d", len(*args)))
	}
	if params.ObjectID != "" {
		*args = append(*args, params.ObjectID)
		clauses = append(clauses, fmt.Sprintf("l.object_id = $%d", len(*args)))
	}
	if params.Method != "" {
		*args = append(*args, strings.ToUpper(params.Method))
		clauses = append(clauses, fmt.Sprintf("l.method = $%d", len(*args)))
	}
	if params.Status != nil {
		*args = append(*args, *params.Status)
		clauses = append(clauses, fmt.Sprintf("l.status = $%d", len(*args)))
	}
	if params.StartTime != nil {
		*args = append(*args, *params.StartTime)
		clauses = append(clauses, fmt.Sprintf("l.created_at >= $%d", len(*args)))
	}
	if params.EndTime != nil {
		*args = append(*args, *params.EndTime)
		clauses = append(clauses, fmt.Sprintf("l.created_at <= $%d", len(*args)))
	}
	return clauses
}

func (s *Service) GetLogDetail(
	ctx context.Context,
	actor *auth.Principal,
	logID int32,
) (OperationLogOut, error) {
	args := []any{logID}
	clauses := []string{"l.id = $1"}
	scopeClauses, err := s.buildLogScopeClauses(ctx, s.pool, actor, "l", &args)
	if err != nil {
		return OperationLogOut{}, err
	}
	clauses = append(clauses, scopeClauses...)
	querySQL := `
		SELECT l.id, l.created_at, l.updated_at, l.user_id, l.username, l.name,
		       l.operation, l.method, l.path, l.request_id, l.object_type, l.object_id,
		       l.query_params, l.request_context, l.request_body, l.response_status,
		       l.response_body, l.ip, l.browser, l.os, l.execution_time, l.status, l.error_msg
		FROM system_operation_log l
		WHERE ` + strings.Join(clauses, " AND ") + `
		LIMIT 1
	`
	row, err := parseOperationLogRow(s.pool.QueryRow(ctx, querySQL, args...))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OperationLogOut{}, notFoundError("操作日志不存在")
		}
		return OperationLogOut{}, err
	}
	canViewPlain, err := s.canViewPlainLogFields(ctx, s.pool, actor)
	if err != nil {
		return OperationLogOut{}, err
	}
	return s.serializeOperationLog(row, canViewPlain), nil
}

func (s *Service) GetVisitTrend(
	ctx context.Context,
	actor *auth.Principal,
	startDate, endDate *time.Time,
) ([]VisitTrendOut, error) {
	now := localNow()
	start := now.Add(-7 * 24 * time.Hour)
	if startDate != nil {
		start = startDate.In(shanghaiLocation)
	}
	end := now
	if endDate != nil {
		end = endDate.In(shanghaiLocation)
	}
	startDay := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, shanghaiLocation)
	endDay := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, shanghaiLocation)
	if start.After(end) {
		return nil, validationError("startDate 不能晚于 endDate")
	}
	rangeDays := int(endDay.Sub(startDay)/(24*time.Hour)) + 1
	if rangeDays > maxVisitTrendDays {
		return nil, validationError(fmt.Sprintf("访问趋势查询范围不能超过 %d 天", maxVisitTrendDays))
	}
	args := []any{start, end}
	clauses := []string{"l.created_at >= $1", "l.created_at <= $2"}
	scopeClauses, err := s.buildLogScopeClauses(ctx, s.pool, actor, "l", &args)
	if err != nil {
		return nil, err
	}
	clauses = append(clauses, scopeClauses...)
	querySQL := `
		SELECT to_char((l.created_at AT TIME ZONE 'Asia/Shanghai')::date, 'YYYY-MM-DD') AS visit_date,
		       count(*)
		FROM system_operation_log l
		WHERE ` + strings.Join(clauses, " AND ") + `
		GROUP BY visit_date
		ORDER BY visit_date
	`
	rows, err := s.pool.Query(ctx, querySQL, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := make(map[string]int64)
	for rows.Next() {
		var day string
		var count int64
		if err := rows.Scan(&day, &count); err != nil {
			return nil, err
		}
		counts[day] = count
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	result := make([]VisitTrendOut, 0, rangeDays)
	for cursor := startDay; !cursor.After(endDay); cursor = cursor.AddDate(0, 0, 1) {
		key := cursor.Format("2006-01-02")
		result = append(result, VisitTrendOut{Date: key, Count: counts[key]})
	}
	return result, nil
}

func (s *Service) GetVisitStats(
	ctx context.Context,
	actor *auth.Principal,
) (VisitStatsOut, error) {
	now := localNow()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, shanghaiLocation)
	weekdayOffset := (int(now.Weekday()) + 6) % 7
	weekStart := todayStart.AddDate(0, 0, -weekdayOffset)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, shanghaiLocation)
	args := []any{todayStart, weekStart, monthStart}
	clauses := make([]string, 0)
	scopeClauses, err := s.buildLogScopeClauses(ctx, s.pool, actor, "l", &args)
	if err != nil {
		return VisitStatsOut{}, err
	}
	clauses = append(clauses, scopeClauses...)
	whereSQL := ""
	if len(clauses) > 0 {
		whereSQL = " WHERE " + strings.Join(clauses, " AND ")
	}
	statsSQL := `
		SELECT count(*),
		       count(*) FILTER (WHERE l.created_at >= $1),
		       count(*) FILTER (WHERE l.created_at >= $2),
		       count(*) FILTER (WHERE l.created_at >= $3),
		       count(*) FILTER (WHERE l.status = 1),
		       count(*) FILTER (WHERE l.status = 0),
		       COALESCE(AVG(l.execution_time) FILTER (WHERE l.execution_time > 0), 0)::double precision
		FROM system_operation_log l` + whereSQL
	var stats VisitStatsOut
	if err := s.pool.QueryRow(ctx, statsSQL, args...).Scan(
		&stats.TotalCount,
		&stats.TodayCount,
		&stats.WeekCount,
		&stats.MonthCount,
		&stats.SuccessCount,
		&stats.FailCount,
		&stats.AvgExecutionTime,
	); err != nil {
		return VisitStatsOut{}, err
	}
	stats.AvgExecutionTime = math.Round(stats.AvgExecutionTime*100) / 100
	topUserArgs := make([]any, 0)
	topUserClauses := []string{"l.username <> ''"}
	topUserScope, err := s.buildLogScopeClauses(ctx, s.pool, actor, "l", &topUserArgs)
	if err != nil {
		return VisitStatsOut{}, err
	}
	topUserClauses = append(topUserClauses, topUserScope...)
	topUsersSQL := `
		SELECT l.username, l.name, count(*) AS visit_count
		FROM system_operation_log l
		WHERE ` + strings.Join(topUserClauses, " AND ") + `
		GROUP BY l.username, l.name
		ORDER BY visit_count DESC, l.username ASC
		LIMIT 10
	`
	userRows, err := s.pool.Query(ctx, topUsersSQL, topUserArgs...)
	if err != nil {
		return VisitStatsOut{}, err
	}
	stats.TopUsers = make([]TopUserOut, 0)
	for userRows.Next() {
		var item TopUserOut
		if err := userRows.Scan(&item.Username, &item.Name, &item.Count); err != nil {
			userRows.Close()
			return VisitStatsOut{}, err
		}
		stats.TopUsers = append(stats.TopUsers, item)
	}
	if err := userRows.Err(); err != nil {
		userRows.Close()
		return VisitStatsOut{}, err
	}
	userRows.Close()
	topPathArgs := make([]any, 0)
	topPathClauses := []string{"l.path <> ''"}
	topPathScope, err := s.buildLogScopeClauses(ctx, s.pool, actor, "l", &topPathArgs)
	if err != nil {
		return VisitStatsOut{}, err
	}
	topPathClauses = append(topPathClauses, topPathScope...)
	topPathsSQL := `
		SELECT l.path, l.method, count(*) AS visit_count
		FROM system_operation_log l
		WHERE ` + strings.Join(topPathClauses, " AND ") + `
		GROUP BY l.path, l.method
		ORDER BY visit_count DESC, l.path ASC
		LIMIT 10
	`
	pathRows, err := s.pool.Query(ctx, topPathsSQL, topPathArgs...)
	if err != nil {
		return VisitStatsOut{}, err
	}
	stats.TopPaths = make([]TopPathOut, 0)
	for pathRows.Next() {
		var item TopPathOut
		if err := pathRows.Scan(&item.Path, &item.Method, &item.Count); err != nil {
			pathRows.Close()
			return VisitStatsOut{}, err
		}
		stats.TopPaths = append(stats.TopPaths, item)
	}
	if err := pathRows.Err(); err != nil {
		pathRows.Close()
		return VisitStatsOut{}, err
	}
	pathRows.Close()
	return stats, nil
}

func (s *Service) DeleteLogs(
	ctx context.Context,
	actor *auth.Principal,
	ids []int32,
) (int64, error) {
	if len(ids) == 0 {
		return 0, validationError("日志 ID 必须是正整数列表")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	args := []any{ids}
	clauses := []string{"l.id = ANY($1::integer[])"}
	scopeClauses, err := s.buildLogScopeClauses(ctx, tx, actor, "l", &args)
	if err != nil {
		return 0, err
	}
	clauses = append(clauses, scopeClauses...)
	rows, err := tx.Query(
		ctx,
		"SELECT l.id FROM system_operation_log l WHERE "+strings.Join(clauses, " AND ")+" FOR UPDATE",
		args...,
	)
	if err != nil {
		return 0, err
	}
	lockedIDs := make([]int32, 0, len(ids))
	for rows.Next() {
		var id int32
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		lockedIDs = append(lockedIDs, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	if len(lockedIDs) != len(ids) {
		return 0, notFoundError("操作日志不存在")
	}
	if _, err := tx.Exec(ctx, "DELETE FROM system_operation_log l WHERE l.id = ANY($1::integer[])", ids); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return int64(len(ids)), nil
}

func (s *Service) ClearOldLogs(
	ctx context.Context,
	actor *auth.Principal,
	days int,
) (int64, error) {
	if days < 1 {
		return 0, validationError("保留天数必须在 1–36500 之间")
	}
	if days > maxLogRetentionDays {
		return 0, validationError("保留天数必须在 1–36500 之间")
	}
	threshold := localNow().AddDate(0, 0, -days)
	args := []any{threshold}
	clauses := []string{"l.created_at < $1"}
	scopeClauses, err := s.buildLogScopeClauses(ctx, s.pool, actor, "l", &args)
	if err != nil {
		return 0, err
	}
	clauses = append(clauses, scopeClauses...)
	tag, err := s.pool.Exec(
		ctx,
		"DELETE FROM system_operation_log l WHERE "+strings.Join(clauses, " AND "),
		args...,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
