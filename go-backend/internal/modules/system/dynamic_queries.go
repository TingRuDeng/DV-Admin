package system

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	"github.com/jackc/pgx/v5"
)

const systemUserSelectColumns = `u.id, u.created_at, u.updated_at, u.username, u.password, u.name,
	u.name_pinyin, u.name_pinyin_initials, u.email, u.mobile, u.avatar, u.gender,
	u.is_active, u.is_superuser, u.is_staff, u.dept_id, u.last_login, u.first_name,
	u.last_name, u.date_joined`

var searchTokenSeparator = regexp.MustCompile(`[\s,，]+`)

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSystemUser(scanner rowScanner) (sqlcgen.SystemUser, error) {
	var user sqlcgen.SystemUser
	err := scanner.Scan(
		&user.ID,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.Username,
		&user.Password,
		&user.Name,
		&user.NamePinyin,
		&user.NamePinyinInitials,
		&user.Email,
		&user.Mobile,
		&user.Avatar,
		&user.Gender,
		&user.IsActive,
		&user.IsSuperuser,
		&user.IsStaff,
		&user.DeptID,
		&user.LastLogin,
		&user.FirstName,
		&user.LastName,
		&user.DateJoined,
	)
	return user, err
}

type UserPageParams struct {
	Actor    *auth.Principal
	Page     int
	PageSize int
	Search   string
	IsActive *int32
	DeptID   *int32
	RoleID   *int32
	Ordering string
}

func splitSearchTokens(search string) []string {
	trimmed := strings.TrimSpace(search)
	if trimmed == "" {
		return nil
	}
	parts := searchTokenSeparator.Split(trimmed, -1)
	tokens := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			tokens = append(tokens, part)
		}
	}
	return tokens
}

func (s *Service) buildUserScope(
	ctx context.Context,
	db sqlcgen.DBTX,
	actor *auth.Principal,
) (UserDataScope, error) {
	if actor == nil {
		return UserDataScope{All: true}, nil
	}
	return s.scopes.WithDBTX(db).Resolve(ctx, actor.ID, actor.IsSuperuser)
}

func (s *Service) queryUserPage(
	ctx context.Context,
	db sqlcgen.DBTX,
	params UserPageParams,
) (int64, []sqlcgen.SystemUser, error) {
	scope, err := s.buildUserScope(ctx, db, params.Actor)
	if err != nil {
		return 0, nil, err
	}
	args := make([]any, 0)
	clauses := make([]string, 0)
	if !scope.All {
		predicate := scope.UserPredicate("u", &args)
		clauses = append(clauses, predicate)
	}
	for _, token := range splitSearchTokens(params.Search) {
		args = append(args, "%"+escapeLikePattern(token)+"%")
		placeholder := fmt.Sprintf("$%d", len(args))
		clauses = append(clauses, fmt.Sprintf(
			"(u.username ILIKE %s OR u.name ILIKE %s OR u.name_pinyin ILIKE %s OR u.name_pinyin_initials ILIKE %s OR u.mobile ILIKE %s OR u.email ILIKE %s)",
			placeholder, placeholder, placeholder, placeholder, placeholder, placeholder,
		))
	}
	if params.IsActive != nil {
		args = append(args, *params.IsActive)
		clauses = append(clauses, fmt.Sprintf("u.is_active = $%d", len(args)))
	}
	if params.DeptID != nil && *params.DeptID != 0 {
		args = append(args, *params.DeptID)
		clauses = append(clauses, fmt.Sprintf("u.dept_id = $%d", len(args)))
	}
	if params.RoleID != nil {
		args = append(args, *params.RoleID)
		clauses = append(clauses, fmt.Sprintf(
			"EXISTS (SELECT 1 FROM system_users_to_system_roles ur WHERE ur.users_id = u.id AND ur.roles_id = $%d)",
			len(args),
		))
	}
	whereSQL := ""
	if len(clauses) > 0 {
		whereSQL = " WHERE " + strings.Join(clauses, " AND ")
	}
	var total int64
	countSQL := "SELECT count(*) FROM system_users u" + whereSQL
	if err := db.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return 0, nil, err
	}
	orderSQL := "u.is_active DESC, u.id ASC"
	switch params.Ordering {
	case "id":
		orderSQL = "u.id ASC"
	case "-id":
		orderSQL = "u.id DESC"
	}
	args = append(args, params.PageSize, (params.Page-1)*params.PageSize)
	limitPlaceholder := len(args) - 1
	offsetPlaceholder := len(args)
	listSQL := fmt.Sprintf(
		"SELECT %s FROM system_users u%s ORDER BY %s LIMIT $%d OFFSET $%d",
		systemUserSelectColumns,
		whereSQL,
		orderSQL,
		limitPlaceholder,
		offsetPlaceholder,
	)
	rows, err := db.Query(ctx, listSQL, args...)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	users := make([]sqlcgen.SystemUser, 0)
	for rows.Next() {
		user, err := scanSystemUser(rows)
		if err != nil {
			return 0, nil, err
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return 0, nil, err
	}
	return total, users, nil
}

func (s *Service) getScopedUser(
	ctx context.Context,
	db sqlcgen.DBTX,
	actor *auth.Principal,
	userID int32,
	forUpdate bool,
) (sqlcgen.SystemUser, error) {
	scope, err := s.buildUserScope(ctx, db, actor)
	if err != nil {
		return sqlcgen.SystemUser{}, err
	}
	args := []any{userID}
	query := fmt.Sprintf("SELECT %s FROM system_users u WHERE u.id = $1", systemUserSelectColumns)
	if !scope.All {
		predicate := scope.UserPredicate("u", &args)
		query += " AND " + predicate
	}
	if forUpdate {
		query += " FOR UPDATE"
	}
	user, err := scanSystemUser(db.QueryRow(ctx, query, args...))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlcgen.SystemUser{}, notFoundError("用户不存在")
		}
		return sqlcgen.SystemUser{}, err
	}
	return user, nil
}

func (s *Service) listScopedActiveUserOptions(
	ctx context.Context,
	db sqlcgen.DBTX,
	actor *auth.Principal,
) ([]sqlcgen.SystemUser, error) {
	scope, err := s.buildUserScope(ctx, db, actor)
	if err != nil {
		return nil, err
	}
	args := make([]any, 0)
	query := fmt.Sprintf("SELECT %s FROM system_users u WHERE u.is_active = 1", systemUserSelectColumns)
	if !scope.All {
		predicate := scope.UserPredicate("u", &args)
		query += " AND " + predicate
	}
	query += " ORDER BY u.id ASC"
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := make([]sqlcgen.SystemUser, 0)
	for rows.Next() {
		user, err := scanSystemUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return users, nil
}
