package oauth

import (
	"context"
	"errors"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("record not found")

type Repository interface {
	GetUserByUsername(ctx context.Context, username string) (User, error)
	GetUserByMobile(ctx context.Context, mobile string) (User, error)
	GetUserByID(ctx context.Context, id int32) (User, error)
	UpdateLastLogin(ctx context.Context, id int32, at time.Time) error
	GetDepartmentName(ctx context.Context, id int32) (string, error)
	ListUserRoles(ctx context.Context, userID int32) ([]Role, error)
	ListUserPermissionCodes(ctx context.Context, userID int32) ([]string, error)
	ListUserMenuPermissions(ctx context.Context, userID int32) ([]PermissionRecord, error)
}

type SQLRepository struct {
	pool    *pgxpool.Pool
	queries *sqlcgen.Queries
}

func NewSQLRepository(pool *pgxpool.Pool) *SQLRepository {
	return &SQLRepository{pool: pool, queries: sqlcgen.New(pool)}
}

func (r *SQLRepository) GetUserByUsername(ctx context.Context, username string) (User, error) {
	row, err := r.queries.GetUserByUsername(ctx, username)
	if err != nil {
		return User{}, mapQueryError(err)
	}
	return User{
		ID:          row.ID,
		Username:    row.Username,
		Password:    row.Password,
		Name:        row.Name,
		Email:       row.Email,
		Mobile:      row.Mobile,
		Avatar:      row.Avatar,
		Gender:      row.Gender,
		IsActive:    row.IsActive,
		IsSuperuser: row.IsSuperuser,
		IsStaff:     row.IsStaff,
		DeptID:      row.DeptID,
		CreatedAt:   timestampValue(row.CreatedAt),
		UpdatedAt:   timestampValue(row.UpdatedAt),
	}, nil
}

func (r *SQLRepository) GetUserByMobile(ctx context.Context, mobile string) (User, error) {
	row, err := r.queries.GetUserByMobile(ctx, &mobile)
	if err != nil {
		return User{}, mapQueryError(err)
	}
	return User{
		ID:          row.ID,
		Username:    row.Username,
		Password:    row.Password,
		Name:        row.Name,
		Email:       row.Email,
		Mobile:      row.Mobile,
		Avatar:      row.Avatar,
		Gender:      row.Gender,
		IsActive:    row.IsActive,
		IsSuperuser: row.IsSuperuser,
		IsStaff:     row.IsStaff,
		DeptID:      row.DeptID,
		CreatedAt:   timestampValue(row.CreatedAt),
		UpdatedAt:   timestampValue(row.UpdatedAt),
	}, nil
}

func (r *SQLRepository) GetUserByID(ctx context.Context, id int32) (User, error) {
	row, err := r.queries.GetUserByID(ctx, id)
	if err != nil {
		return User{}, mapQueryError(err)
	}
	return User{
		ID:          row.ID,
		Username:    row.Username,
		Password:    row.Password,
		Name:        row.Name,
		Email:       row.Email,
		Mobile:      row.Mobile,
		Avatar:      row.Avatar,
		Gender:      row.Gender,
		IsActive:    row.IsActive,
		IsSuperuser: row.IsSuperuser,
		IsStaff:     row.IsStaff,
		DeptID:      row.DeptID,
		CreatedAt:   timestampValue(row.CreatedAt),
		UpdatedAt:   timestampValue(row.UpdatedAt),
	}, nil
}

func (r *SQLRepository) UpdateLastLogin(ctx context.Context, id int32, at time.Time) error {
	return r.queries.UpdateUserLastLogin(ctx, sqlcgen.UpdateUserLastLoginParams{
		ID:        id,
		LastLogin: pgtype.Timestamptz{Time: at, Valid: true},
	})
}

func (r *SQLRepository) GetDepartmentName(ctx context.Context, id int32) (string, error) {
	name, err := r.queries.GetDepartmentName(ctx, id)
	if err != nil {
		return "", mapQueryError(err)
	}
	return name, nil
}

func (r *SQLRepository) ListUserRoles(ctx context.Context, userID int32) ([]Role, error) {
	rows, err := r.queries.ListUserRoles(ctx, userID)
	if err != nil {
		return nil, err
	}
	roles := make([]Role, 0, len(rows))
	for _, row := range rows {
		roles = append(roles, Role{
			ID:     row.ID,
			Name:   row.Name,
			Code:   row.Code,
			Status: row.Status,
			Sort:   row.Sort,
		})
	}
	return roles, nil
}

func (r *SQLRepository) ListUserPermissionCodes(ctx context.Context, userID int32) ([]string, error) {
	rows, err := r.queries.ListUserPermissionCodes(ctx, userID)
	if err != nil {
		return nil, err
	}
	permissions := make([]string, 0, len(rows))
	for _, row := range rows {
		if row != nil && *row != "" {
			permissions = append(permissions, *row)
		}
	}
	return permissions, nil
}

func (r *SQLRepository) ListUserMenuPermissions(ctx context.Context, userID int32) ([]PermissionRecord, error) {
	rows, err := r.queries.ListUserMenuPermissions(ctx, userID)
	if err != nil {
		return nil, err
	}
	permissions := make([]PermissionRecord, 0, len(rows))
	for _, row := range rows {
		permissions = append(permissions, PermissionRecord{
			ID:          row.ID,
			Name:        row.Name,
			Type:        row.Type,
			RouteName:   row.RouteName,
			RoutePath:   row.RoutePath,
			Component:   row.Component,
			Sort:        row.Sort,
			Visible:     row.Visible,
			Icon:        row.Icon,
			Redirect:    row.Redirect,
			Perm:        row.Perm,
			KeepAlive:   row.KeepAlive,
			AlwaysShow:  row.AlwaysShow,
			Params:      append([]byte(nil), row.Params...),
			Description: row.Description,
			ParentID:    row.ParentID,
		})
	}
	return permissions, nil
}

func mapQueryError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func timestampValue(value pgtype.Timestamptz) time.Time {
	if !value.Valid {
		return time.Time{}
	}
	return value.Time.UTC()
}
