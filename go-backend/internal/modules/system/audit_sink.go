package system

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OperationLogSink 将平台审计条目写入 system_operation_log。
type OperationLogSink struct {
	queries *sqlcgen.Queries
}

// NewOperationLogSink 使用连接池创建操作日志 Sink。
func NewOperationLogSink(pool *pgxpool.Pool) *OperationLogSink {
	if pool == nil {
		return &OperationLogSink{}
	}
	return &OperationLogSink{queries: sqlcgen.New(pool)}
}

// NewOperationLogSinkWithDB 使用任意 DBTX 创建 Sink，便于测试与事务复用。
func NewOperationLogSinkWithDB(db sqlcgen.DBTX) *OperationLogSink {
	if db == nil {
		return &OperationLogSink{}
	}
	return &OperationLogSink{queries: sqlcgen.New(db)}
}

// Write 实现 audit.Sink。
func (s *OperationLogSink) Write(ctx context.Context, entry audit.Entry) error {
	if s == nil || s.queries == nil {
		return errors.New("operation log sink not configured")
	}
	requestContext := entry.RequestContext
	if requestContext == nil {
		requestContext = map[string]any{}
	}
	encodedContext, err := json.Marshal(requestContext)
	if err != nil {
		return err
	}
	var userID *int32
	if entry.UserID != nil {
		value := *entry.UserID
		userID = &value
	}
	return s.queries.InsertOperationLog(ctx, sqlcgen.InsertOperationLogParams{
		UserID:         userID,
		Username:       entry.Username,
		Name:           entry.Name,
		Operation:      entry.Operation,
		Method:         entry.Method,
		Path:           entry.Path,
		RequestID:      entry.RequestID,
		ObjectType:     entry.ObjectType,
		ObjectID:       entry.ObjectID,
		QueryParams:    entry.QueryParams,
		RequestContext: encodedContext,
		RequestBody:    entry.RequestBody,
		ResponseStatus: int32(entry.ResponseStatus),
		ResponseBody:   entry.ResponseBody,
		Ip:             entry.IP,
		Browser:        entry.Browser,
		Os:             entry.OS,
		ExecutionTime:  int32(entry.ExecutionTime),
		Status:         int32(entry.Status),
		ErrorMsg:       entry.ErrorMsg,
	})
}
