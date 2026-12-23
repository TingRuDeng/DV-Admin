package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type NoticeOut struct {
	ID            int32      `json:"id"`
	Title         string     `json:"title"`
	Content       string     `json:"content"`
	Type          int32      `json:"type"`
	Level         string     `json:"level"`
	TargetType    int32      `json:"targetType"`
	TargetUserIDs []int32    `json:"targetUserIds"`
	PublisherID   *int32     `json:"publisherId"`
	PublisherName string     `json:"publisherName"`
	PublishStatus int32      `json:"publishStatus"`
	CreateTime    time.Time  `json:"createTime"`
	UpdateTime    time.Time  `json:"updateTime"`
	PublishTime   *time.Time `json:"publishTime"`
	RevokeTime    *time.Time `json:"revokeTime"`
}

type NoticeFormOut struct {
	ID            int32   `json:"id"`
	Title         string  `json:"title"`
	Content       string  `json:"content"`
	Type          int32   `json:"type"`
	Level         string  `json:"level"`
	TargetType    int32   `json:"targetType"`
	TargetUserIDs []int32 `json:"targetUserIds"`
}

type NoticeDetailOut struct {
	ID            int32      `json:"id"`
	Title         string     `json:"title"`
	Content       string     `json:"content"`
	Type          int32      `json:"type"`
	Level         string     `json:"level"`
	PublisherName string     `json:"publisherName"`
	PublishTime   *time.Time `json:"publishTime"`
	PublishStatus int32      `json:"publishStatus"`
}

type NoticeMyPageOut struct {
	NoticeOut
	IsRead int32 `json:"isRead"`
}

type NoticeCreateInput struct {
	Title         string
	Content       string
	Type          int32
	Level         string
	TargetType    int32
	TargetUserIDs []int32
}

type NoticeUpdateInput struct {
	Title         *string
	Content       *string
	Type          *int32
	Level         *string
	TargetType    *int32
	TargetUserIDs *[]int32
}

type NoticePageParams struct {
	Page          int
	PageSize      int
	Title         string
	PublishStatus *int32
}

type NoticeMyPageParams struct {
	UserID   int32
	Page     int
	PageSize int
	Title    string
	IsRead   *int
}

const noticeSelectColumns = `n.id, n.created_at, n.updated_at, n.title, n.content,
	n.type, n.level, n.target_type, n.target_user_ids, n.publisher_id,
	n.publisher_name, n.publish_status, n.publish_time, n.revoke_time`

func timestampPointer(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	result := value.Time.UTC()
	return &result
}

func scanSystemNotice(scanner rowScanner) (sqlcgen.SystemNotice, error) {
	var row sqlcgen.SystemNotice
	err := scanner.Scan(
		&row.ID,
		&row.CreatedAt,
		&row.UpdatedAt,
		&row.Title,
		&row.Content,
		&row.Type,
		&row.Level,
		&row.TargetType,
		&row.TargetUserIds,
		&row.PublisherID,
		&row.PublisherName,
		&row.PublishStatus,
		&row.PublishTime,
		&row.RevokeTime,
	)
	return row, err
}

func decodeNoticeTargetIDs(raw []byte) []int32 {
	result := make([]int32, 0)
	if len(raw) == 0 {
		return result
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return []int32{}
	}
	if result == nil {
		result = make([]int32, 0)
	}
	return result
}

func encodeNoticeTargetIDs(ids []int32) ([]byte, error) {
	if ids == nil {
		ids = make([]int32, 0)
	}
	return json.Marshal(ids)
}

func noticeContainsUser(ids []int32, userID int32) bool {
	for _, id := range ids {
		if id == userID {
			return true
		}
	}
	return false
}

func noticeTitleOrFallback(row sqlcgen.SystemNotice) string {
	if row.Title != "" {
		return row.Title
	}
	return strconv.FormatInt(int64(row.ID), 10)
}

func (s *Service) noticeAdminFields(
	ctx context.Context,
	db sqlcgen.DBTX,
	actor *auth.Principal,
) (bool, bool, error) {
	if actor == nil {
		return true, true, nil
	}
	permissions, superuser, err := s.fieldPermissions.WithDBTX(db).permissionSet(ctx, *actor)
	if err != nil {
		return false, false, err
	}
	if superuser {
		return true, true, nil
	}
	_, targetPlain := permissions[NoticeTargetPlainPermission]
	_, contentPlain := permissions[NoticeContentPlainPermission]
	return targetPlain, contentPlain, nil
}

func (s *Service) canWriteNoticeTarget(
	ctx context.Context,
	db sqlcgen.DBTX,
	actor *auth.Principal,
) (bool, error) {
	if actor == nil {
		return true, nil
	}
	return s.fieldPermissions.WithDBTX(db).HasPermission(ctx, *actor, NoticeTargetWritePermission)
}

func (s *Service) canViewNoticeTargetPlain(
	ctx context.Context,
	db sqlcgen.DBTX,
	actor *auth.Principal,
) (bool, error) {
	if actor == nil {
		return true, nil
	}
	return s.fieldPermissions.WithDBTX(db).CanViewPlainFields(ctx, *actor, NoticeTargetPlainPermission)
}

func filterNoticeTargetIDs(ids []int32, canViewPlain bool) []int32 {
	if canViewPlain {
		return append([]int32{}, ids...)
	}
	return []int32{}
}

func filterNoticeContent(content string, canViewPlain bool) string {
	if canViewPlain {
		return content
	}
	if content == "" {
		return ""
	}
	return MaskedText
}

func noticePageOut(
	row sqlcgen.SystemNotice,
	canViewTarget, canViewContent bool,
) NoticeOut {
	return NoticeOut{
		ID:            row.ID,
		Title:         row.Title,
		Content:       filterNoticeContent(row.Content, canViewContent),
		Type:          row.Type,
		Level:         row.Level,
		TargetType:    row.TargetType,
		TargetUserIDs: filterNoticeTargetIDs(decodeNoticeTargetIDs(row.TargetUserIds), canViewTarget),
		PublisherID:   row.PublisherID,
		PublisherName: row.PublisherName,
		PublishStatus: row.PublishStatus,
		CreateTime:    timestampValue(row.CreatedAt),
		UpdateTime:    timestampValue(row.UpdatedAt),
		PublishTime:   timestampPointer(row.PublishTime),
		RevokeTime:    timestampPointer(row.RevokeTime),
	}
}

func noticeFormOut(
	row sqlcgen.SystemNotice,
	canViewTarget, canViewContent bool,
) NoticeFormOut {
	return NoticeFormOut{
		ID:            row.ID,
		Title:         row.Title,
		Content:       filterNoticeContent(row.Content, canViewContent),
		Type:          row.Type,
		Level:         row.Level,
		TargetType:    row.TargetType,
		TargetUserIDs: filterNoticeTargetIDs(decodeNoticeTargetIDs(row.TargetUserIds), canViewTarget),
	}
}

func noticeDetailOut(row sqlcgen.SystemNotice) NoticeDetailOut {
	return NoticeDetailOut{
		ID:            row.ID,
		Title:         row.Title,
		Content:       row.Content,
		Type:          row.Type,
		Level:         row.Level,
		PublisherName: row.PublisherName,
		PublishTime:   timestampPointer(row.PublishTime),
		PublishStatus: row.PublishStatus,
	}
}

func (s *Service) buildNoticeAdminScopeClauses(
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
	predicate := scope.UserIDSubqueryPredicate(alias+".publisher_id", "u", args)
	return []string{predicate}, nil
}

func (s *Service) getScopedNotice(
	ctx context.Context,
	db sqlcgen.DBTX,
	actor *auth.Principal,
	noticeID int32,
	forUpdate bool,
) (sqlcgen.SystemNotice, error) {
	args := []any{noticeID}
	clauses := []string{"n.id = $1"}
	scopeClauses, err := s.buildNoticeAdminScopeClauses(ctx, db, actor, "n", &args)
	if err != nil {
		return sqlcgen.SystemNotice{}, err
	}
	clauses = append(clauses, scopeClauses...)
	querySQL := "SELECT " + noticeSelectColumns + " FROM system_notices n WHERE " +
		strings.Join(clauses, " AND ")
	if forUpdate {
		querySQL += " FOR UPDATE"
	}
	row, err := scanSystemNotice(db.QueryRow(ctx, querySQL, args...))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlcgen.SystemNotice{}, notFoundError("通知不存在")
		}
		return sqlcgen.SystemNotice{}, err
	}
	return row, nil
}

func (s *Service) ListNotices(
	ctx context.Context,
	actor *auth.Principal,
	params NoticePageParams,
) (ContractPage[NoticeOut], error) {
	args := make([]any, 0)
	clauses := make([]string, 0)
	scopeClauses, err := s.buildNoticeAdminScopeClauses(ctx, s.pool, actor, "n", &args)
	if err != nil {
		return ContractPage[NoticeOut]{}, err
	}
	clauses = append(clauses, scopeClauses...)
	if strings.TrimSpace(params.Title) != "" {
		args = append(args, "%"+escapeLikePattern(strings.TrimSpace(params.Title))+"%")
		clauses = append(clauses, fmt.Sprintf("n.title ILIKE $%d", len(args)))
	}
	if params.PublishStatus != nil {
		args = append(args, *params.PublishStatus)
		clauses = append(clauses, fmt.Sprintf("n.publish_status = $%d", len(args)))
	}
	whereSQL := ""
	if len(clauses) > 0 {
		whereSQL = " WHERE " + strings.Join(clauses, " AND ")
	}
	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM system_notices n"+whereSQL, args...).Scan(&total); err != nil {
		return ContractPage[NoticeOut]{}, err
	}
	pageArgs := append([]any{}, args...)
	pageArgs = append(pageArgs, params.PageSize, (params.Page-1)*params.PageSize)
	listSQL := "SELECT " + noticeSelectColumns + " FROM system_notices n" + whereSQL +
		fmt.Sprintf(" ORDER BY n.created_at DESC, n.id DESC LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	rows, err := s.pool.Query(ctx, listSQL, pageArgs...)
	if err != nil {
		return ContractPage[NoticeOut]{}, err
	}
	defer rows.Close()
	canViewTarget, canViewContent, err := s.noticeAdminFields(ctx, s.pool, actor)
	if err != nil {
		return ContractPage[NoticeOut]{}, err
	}
	list := make([]NoticeOut, 0)
	for rows.Next() {
		row, scanErr := scanSystemNotice(rows)
		if scanErr != nil {
			return ContractPage[NoticeOut]{}, scanErr
		}
		list = append(list, noticePageOut(row, canViewTarget, canViewContent))
	}
	if err := rows.Err(); err != nil {
		return ContractPage[NoticeOut]{}, err
	}
	return newContractPage(list, total), nil
}

func (s *Service) GetNoticeForm(
	ctx context.Context,
	actor *auth.Principal,
	noticeID int32,
) (NoticeFormOut, error) {
	row, err := s.getScopedNotice(ctx, s.pool, actor, noticeID, false)
	if err != nil {
		return NoticeFormOut{}, err
	}
	canViewTarget, canViewContent, err := s.noticeAdminFields(ctx, s.pool, actor)
	if err != nil {
		return NoticeFormOut{}, err
	}
	return noticeFormOut(row, canViewTarget, canViewContent), nil
}

func (s *Service) validateNoticeTargetWrite(
	ctx context.Context,
	db sqlcgen.DBTX,
	actor *auth.Principal,
	targetUserIDs []int32,
) error {
	if len(targetUserIDs) == 0 {
		return nil
	}
	allowed, err := s.canWriteNoticeTarget(ctx, db, actor)
	if err != nil {
		return err
	}
	if !allowed {
		return validationError("缺少通知目标字段写入权限，不能写入指定用户范围")
	}
	return nil
}

func (s *Service) CreateNotice(
	ctx context.Context,
	actor *auth.Principal,
	input NoticeCreateInput,
) (NoticeOut, error) {
	if input.TargetType == 2 && len(input.TargetUserIDs) == 0 {
		return NoticeOut{}, validationError("目标类型为指定时，必须选择目标用户")
	}
	if err := s.validateNoticeTargetWrite(ctx, s.pool, actor, input.TargetUserIDs); err != nil {
		return NoticeOut{}, err
	}
	targetIDs := []int32{}
	if input.TargetType == 2 {
		targetIDs = append(targetIDs, input.TargetUserIDs...)
	}
	encodedTargets, err := encodeNoticeTargetIDs(targetIDs)
	if err != nil {
		return NoticeOut{}, err
	}
	var publisherID *int32
	publisherName := ""
	if actor != nil {
		id := actor.ID
		publisherID = &id
		publisherName = actor.Name
		if publisherName == "" {
			publisherName = actor.Username
		}
	}
	row, err := s.queries.InsertNotice(ctx, sqlcgen.InsertNoticeParams{
		Title:         input.Title,
		Content:       input.Content,
		Type:          input.Type,
		Level:         input.Level,
		TargetType:    input.TargetType,
		TargetUserIds: encodedTargets,
		PublisherID:   publisherID,
		PublisherName: publisherName,
		PublishStatus: 0,
	})
	if err != nil {
		return NoticeOut{}, err
	}
	canViewTarget, canViewContent, err := s.noticeAdminFields(ctx, s.pool, actor)
	if err != nil {
		return NoticeOut{}, err
	}
	return noticePageOut(row, canViewTarget, canViewContent), nil
}

func (s *Service) UpdateNotice(
	ctx context.Context,
	actor *auth.Principal,
	noticeID int32,
	input NoticeUpdateInput,
) (NoticeOut, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return NoticeOut{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row, err := s.getScopedNotice(ctx, tx, actor, noticeID, true)
	if err != nil {
		return NoticeOut{}, err
	}
	if row.PublishStatus == 1 {
		return NoticeOut{}, validationError("已发布通知不允许编辑")
	}
	if input.TargetUserIDs != nil {
		if err := s.validateNoticeTargetWrite(ctx, tx, actor, *input.TargetUserIDs); err != nil {
			return NoticeOut{}, err
		}
	}
	title := row.Title
	if input.Title != nil {
		title = *input.Title
	}
	content := row.Content
	if input.Content != nil {
		content = *input.Content
	}
	noticeType := row.Type
	if input.Type != nil {
		noticeType = *input.Type
	}
	level := row.Level
	if input.Level != nil {
		level = *input.Level
	}
	targetType := row.TargetType
	if input.TargetType != nil {
		targetType = *input.TargetType
	}
	targetIDs := decodeNoticeTargetIDs(row.TargetUserIds)
	if input.TargetUserIDs != nil {
		targetIDs = append([]int32{}, (*input.TargetUserIDs)...)
	}
	if targetType != 2 {
		targetIDs = []int32{}
	}
	if targetType == 2 && len(targetIDs) == 0 {
		return NoticeOut{}, validationError("目标类型为指定时，必须选择目标用户")
	}
	encodedTargets, err := encodeNoticeTargetIDs(targetIDs)
	if err != nil {
		return NoticeOut{}, err
	}
	updated, err := sqlcgen.New(tx).UpdateNotice(ctx, sqlcgen.UpdateNoticeParams{
		ID:            row.ID,
		Title:         title,
		Content:       content,
		Type:          noticeType,
		Level:         level,
		TargetType:    targetType,
		TargetUserIds: encodedTargets,
	})
	if err != nil {
		return NoticeOut{}, err
	}
	canViewTarget, canViewContent, err := s.noticeAdminFields(ctx, tx, actor)
	if err != nil {
		return NoticeOut{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return NoticeOut{}, err
	}
	return noticePageOut(updated, canViewTarget, canViewContent), nil
}

func (s *Service) PublishNotice(
	ctx context.Context,
	actor *auth.Principal,
	noticeID int32,
) error {
	tx, err := s.beginNoticeTxFn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row, err := s.getScopedNotice(ctx, tx, actor, noticeID, true)
	if err != nil {
		return err
	}
	if row.PublishStatus == 1 {
		return tx.Commit(ctx)
	}
	published, err := sqlcgen.New(tx).PublishNotice(ctx, sqlcgen.PublishNoticeParams{
		ID:          row.ID,
		PublishTime: pgtype.Timestamptz{Time: localNow(), Valid: true},
	})
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if s.noticeEventSink != nil {
		s.noticeEventSink.PublishNoticePublished(ctx, published)
	}
	return nil
}

func (s *Service) RevokeNotice(
	ctx context.Context,
	actor *auth.Principal,
	noticeID int32,
) error {
	tx, err := s.beginNoticeTxFn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row, err := s.getScopedNotice(ctx, tx, actor, noticeID, true)
	if err != nil {
		return err
	}
	if row.PublishStatus != 1 {
		return tx.Commit(ctx)
	}
	revoked, err := sqlcgen.New(tx).RevokeNotice(ctx, sqlcgen.RevokeNoticeParams{
		ID:         row.ID,
		RevokeTime: pgtype.Timestamptz{Time: localNow(), Valid: true},
	})
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if s.noticeEventSink != nil {
		s.noticeEventSink.PublishNoticeRevoked(ctx, revoked)
	}
	return nil
}

func (s *Service) GetNoticeDetail(
	ctx context.Context,
	userID int32,
	noticeID int32,
) (NoticeDetailOut, error) {
	row, err := s.queries.GetNoticeByID(ctx, noticeID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return NoticeDetailOut{}, notFoundError("通知不存在")
		}
		return NoticeDetailOut{}, err
	}
	targetIDs := decodeNoticeTargetIDs(row.TargetUserIds)
	if row.PublishStatus != 1 || (row.TargetType != 1 && !noticeContainsUser(targetIDs, userID)) {
		return NoticeDetailOut{}, notFoundError("通知不存在")
	}
	if err := s.queries.MarkNoticeRead(ctx, sqlcgen.MarkNoticeReadParams{
		NoticeID: noticeID,
		UserID:   userID,
	}); err != nil {
		return NoticeDetailOut{}, err
	}
	return noticeDetailOut(row), nil
}

func (s *Service) ReadAllNotices(ctx context.Context, userID int32) error {
	return s.queries.MarkVisiblePublishedNoticesRead(ctx, userID)
}

func (s *Service) ListMyNotices(
	ctx context.Context,
	actor *auth.Principal,
	params NoticeMyPageParams,
) (ContractPage[NoticeMyPageOut], error) {
	args := []any{params.UserID}
	clauses := []string{
		"n.publish_status = 1",
		"(n.target_type = 1 OR n.target_user_ids @> jsonb_build_array($1::integer))",
	}
	if strings.TrimSpace(params.Title) != "" {
		args = append(args, "%"+escapeLikePattern(strings.TrimSpace(params.Title))+"%")
		clauses = append(clauses, fmt.Sprintf("n.title ILIKE $%d", len(args)))
	}
	if params.IsRead != nil {
		if *params.IsRead == 1 {
			clauses = append(clauses, "nr.id IS NOT NULL")
		} else {
			clauses = append(clauses, "nr.id IS NULL")
		}
	}
	fromSQL := ` FROM system_notices n
		LEFT JOIN system_notice_reads nr ON nr.notice_id = n.id AND nr.user_id = $1
		WHERE ` + strings.Join(clauses, " AND ")
	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT count(*)"+fromSQL, args...).Scan(&total); err != nil {
		return ContractPage[NoticeMyPageOut]{}, err
	}
	pageArgs := append([]any{}, args...)
	pageArgs = append(pageArgs, params.PageSize, (params.Page-1)*params.PageSize)
	listSQL := "SELECT " + noticeSelectColumns + ", (nr.id IS NOT NULL)" + fromSQL +
		fmt.Sprintf(" ORDER BY n.publish_time DESC NULLS LAST, n.created_at DESC, n.id DESC LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	rows, err := s.pool.Query(ctx, listSQL, pageArgs...)
	if err != nil {
		return ContractPage[NoticeMyPageOut]{}, err
	}
	defer rows.Close()
	canViewTarget, err := s.canViewNoticeTargetPlain(ctx, s.pool, actor)
	if err != nil {
		return ContractPage[NoticeMyPageOut]{}, err
	}
	list := make([]NoticeMyPageOut, 0)
	for rows.Next() {
		var row sqlcgen.SystemNotice
		var isRead bool
		if err := rows.Scan(
			&row.ID,
			&row.CreatedAt,
			&row.UpdatedAt,
			&row.Title,
			&row.Content,
			&row.Type,
			&row.Level,
			&row.TargetType,
			&row.TargetUserIds,
			&row.PublisherID,
			&row.PublisherName,
			&row.PublishStatus,
			&row.PublishTime,
			&row.RevokeTime,
			&isRead,
		); err != nil {
			return ContractPage[NoticeMyPageOut]{}, err
		}
		readValue := int32(0)
		if isRead {
			readValue = 1
		}
		list = append(list, NoticeMyPageOut{
			NoticeOut: noticePageOut(row, canViewTarget, true),
			IsRead:    readValue,
		})
	}
	if err := rows.Err(); err != nil {
		return ContractPage[NoticeMyPageOut]{}, err
	}
	return newContractPage(list, total), nil
}

func sortedFailureCodes(failures []BatchDeleteFailure) []string {
	set := make(map[string]struct{}, len(failures))
	for _, failure := range failures {
		if failure.ErrorCode != "" {
			set[failure.ErrorCode] = struct{}{}
		}
	}
	codes := make([]string, 0, len(set))
	for code := range set {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

func (s *Service) BatchDeleteNotices(
	ctx context.Context,
	actor *auth.Principal,
	ids []int32,
	retry bool,
) (BatchDeleteResult, error) {
	successItems := make([]BatchDeleteSuccessItem, 0)
	failures := make([]BatchDeleteFailure, 0)
	if !retry {
		rows, err := s.queries.ListNoticesByIDs(ctx, ids)
		if err != nil {
			return BatchDeleteResult{}, err
		}
		if len(rows) != len(ids) {
			return BatchDeleteResult{}, notFoundError("通知不存在")
		}
		noticesByID := make(map[int32]sqlcgen.SystemNotice, len(rows))
		for _, row := range rows {
			noticesByID[row.ID] = row
		}
		args := []any{ids}
		clauses := []string{"n.id = ANY($1::integer[])"}
		scopeClauses, err := s.buildNoticeAdminScopeClauses(ctx, s.pool, actor, "n", &args)
		if err != nil {
			return BatchDeleteResult{}, err
		}
		clauses = append(clauses, scopeClauses...)
		visibleRows, err := s.pool.Query(
			ctx,
			"SELECT n.id FROM system_notices n WHERE "+strings.Join(clauses, " AND "),
			args...,
		)
		if err != nil {
			return BatchDeleteResult{}, err
		}
		visibleIDs := make(map[int32]struct{}, len(ids))
		for visibleRows.Next() {
			var id int32
			if err := visibleRows.Scan(&id); err != nil {
				visibleRows.Close()
				return BatchDeleteResult{}, err
			}
			visibleIDs[id] = struct{}{}
		}
		if err := visibleRows.Err(); err != nil {
			visibleRows.Close()
			return BatchDeleteResult{}, err
		}
		visibleRows.Close()
		if len(visibleIDs) != len(ids) {
			return BatchDeleteResult{}, notFoundError("通知不存在")
		}
		for _, noticeID := range ids {
			row := noticesByID[noticeID]
			success, failure, err := s.deleteNoticeForBatch(
				ctx,
				actor,
				noticeID,
				noticeTitleOrFallback(row),
				false,
			)
			if err != nil {
				return BatchDeleteResult{}, err
			}
			if failure != nil {
				failures = append(failures, *failure)
				continue
			}
			successItems = append(successItems, success)
		}
		return buildBatchDeleteResult(ids, successItems, failures), nil
	}
	fullScope := true
	if actor != nil {
		value, err := s.scopes.HasFullScope(ctx, actor.ID, actor.IsSuperuser)
		if err != nil {
			return BatchDeleteResult{}, err
		}
		fullScope = value
	}
	for _, noticeID := range ids {
		objectID := strconv.FormatInt(int64(noticeID), 10)
		success, failure, err := s.deleteNoticeForBatchRetry(
			ctx,
			actor,
			noticeID,
			fullScope,
		)
		if err != nil {
			return BatchDeleteResult{}, err
		}
		if failure != nil {
			if failure.ObjectID == "" {
				failure.ObjectID = objectID
			}
			failures = append(failures, *failure)
			continue
		}
		successItems = append(successItems, success)
	}
	return buildBatchDeleteResult(ids, successItems, failures), nil
}

func (s *Service) deleteNoticeForBatch(
	ctx context.Context,
	actor *auth.Principal,
	noticeID int32,
	objectName string,
	retry bool,
) (BatchDeleteSuccessItem, *BatchDeleteFailure, error) {
	objectID := strconv.FormatInt(int64(noticeID), 10)
	deleteFailed := &BatchDeleteFailure{
		ObjectID:   objectID,
		ObjectName: objectName,
		ErrorCode:  "DELETE_FAILED",
		Message:    "删除通知失败",
		Retryable:  true,
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return BatchDeleteSuccessItem{}, deleteFailed, nil
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row, err := s.getScopedNotice(ctx, tx, actor, noticeID, true)
	if err != nil {
		if isNotFoundError(err) {
			if retry {
				return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
					ObjectID:  objectID,
					ErrorCode: "NOT_FOUND",
					Message:   "通知不存在",
					Retryable: false,
				}, nil
			}
			return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
				ObjectID:   objectID,
				ObjectName: objectName,
				ErrorCode:  "NOT_FOUND",
				Message:    "通知不存在",
				Retryable:  false,
			}, nil
		}
		return BatchDeleteSuccessItem{}, deleteFailed, nil
	}
	if row.PublishStatus == 1 {
		return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
			ObjectID:   objectID,
			ObjectName: objectName,
			ErrorCode:  "PUBLISHED_OBJECT",
			Message:    "已发布通知不允许删除",
			Retryable:  true,
		}, nil
	}
	if err := sqlcgen.New(tx).DeleteNoticeByID(ctx, row.ID); err != nil {
		return BatchDeleteSuccessItem{}, deleteFailed, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return BatchDeleteSuccessItem{}, deleteFailed, nil
	}
	return BatchDeleteSuccessItem{ObjectID: objectID, ObjectName: objectName}, nil, nil
}

func isNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	var apiError *httpapi.APIError
	if errors.As(err, &apiError) {
		return apiError.StatusCode == 404
	}
	return false
}

func (s *Service) deleteNoticeForBatchRetry(
	ctx context.Context,
	actor *auth.Principal,
	noticeID int32,
	fullScope bool,
) (BatchDeleteSuccessItem, *BatchDeleteFailure, error) {
	objectID := strconv.FormatInt(int64(noticeID), 10)
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
			ObjectID:  objectID,
			ErrorCode: "DELETE_FAILED",
			Message:   "删除通知失败",
			Retryable: true,
		}, nil
	}
	defer func() { _ = tx.Rollback(ctx) }()
	txFullScope := fullScope
	if actor != nil {
		value, scopeErr := s.scopes.WithDBTX(tx).HasFullScope(ctx, actor.ID, actor.IsSuperuser)
		if scopeErr != nil {
			return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
				ObjectID:  objectID,
				ErrorCode: "DELETE_FAILED",
				Message:   "删除通知失败",
				Retryable: true,
			}, nil
		}
		txFullScope = value
	}
	row, err := s.getScopedNotice(ctx, tx, actor, noticeID, true)
	if err != nil {
		if !isNotFoundError(err) {
			return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
				ObjectID:  objectID,
				ErrorCode: "DELETE_FAILED",
				Message:   "删除通知失败",
				Retryable: true,
			}, nil
		}
		code := "NOT_FOUND"
		message := "通知不存在"
		if txFullScope {
			code = "ALREADY_DELETED"
			message = "通知已不存在"
		}
		return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
			ObjectID:  objectID,
			ErrorCode: code,
			Message:   message,
			Retryable: false,
		}, nil
	}
	objectName := noticeTitleOrFallback(row)
	if row.PublishStatus == 1 {
		return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
			ObjectID:   objectID,
			ObjectName: objectName,
			ErrorCode:  "PUBLISHED_OBJECT",
			Message:    "已发布通知不允许删除",
			Retryable:  true,
		}, nil
	}
	if err := sqlcgen.New(tx).DeleteNoticeByID(ctx, row.ID); err != nil {
		return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
			ObjectID:   objectID,
			ObjectName: objectName,
			ErrorCode:  "DELETE_FAILED",
			Message:    "删除通知失败",
			Retryable:  true,
		}, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return BatchDeleteSuccessItem{}, &BatchDeleteFailure{
			ObjectID:   objectID,
			ObjectName: objectName,
			ErrorCode:  "DELETE_FAILED",
			Message:    "删除通知失败",
			Retryable:  true,
		}, nil
	}
	return BatchDeleteSuccessItem{ObjectID: objectID, ObjectName: objectName}, nil, nil
}
