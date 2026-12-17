package oauth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type OIDCIdentity struct {
	ID      int32
	Issuer  string
	Subject string
	Email   string
	UserID  int32
	User    User
}

type OIDCAccountRepository interface {
	FindOIDCIdentity(ctx context.Context, issuer, subject string) (OIDCIdentity, error)
	ListNonSuperUsersByEmail(ctx context.Context, email string) ([]User, error)
	HasOIDCIdentityForIssuerAndUser(ctx context.Context, issuer string, userID int32) (bool, error)
	CreateOrLinkOIDCIdentity(ctx context.Context, issuer string, profile OIDCProfile, existingUserID *int32) (User, error)
	RecordOIDCLogin(ctx context.Context, issuer, subject string, userID int32, at time.Time) error
}

func (r *SQLRepository) FindOIDCIdentity(ctx context.Context, issuer, subject string) (OIDCIdentity, error) {
	row, err := r.queries.GetOIDCIdentityByIssuerSubject(ctx, sqlcgen.GetOIDCIdentityByIssuerSubjectParams{
		Issuer:  issuer,
		Subject: subject,
	})
	if err != nil {
		return OIDCIdentity{}, mapQueryError(err)
	}
	user, err := r.GetUserByID(ctx, row.UserID)
	if err != nil {
		return OIDCIdentity{}, err
	}
	return OIDCIdentity{
		ID:      row.ID,
		Issuer:  row.Issuer,
		Subject: row.Subject,
		Email:   row.Email,
		UserID:  row.UserID,
		User:    user,
	}, nil
}

func (r *SQLRepository) ListNonSuperUsersByEmail(ctx context.Context, email string) ([]User, error) {
	rows, err := r.queries.ListNonSuperUsersByEmailInsensitive(ctx, email)
	if err != nil {
		return nil, err
	}
	users := make([]User, 0, len(rows))
	for _, row := range rows {
		users = append(users, User{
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
		})
	}
	return users, nil
}

func (r *SQLRepository) HasOIDCIdentityForIssuerAndUser(
	ctx context.Context,
	issuer string,
	userID int32,
) (bool, error) {
	return r.queries.HasOIDCIdentityForIssuerAndUser(ctx, sqlcgen.HasOIDCIdentityForIssuerAndUserParams{
		Issuer: issuer,
		UserID: userID,
	})
}

func (r *SQLRepository) CreateOrLinkOIDCIdentity(
	ctx context.Context,
	issuer string,
	profile OIDCProfile,
	existingUserID *int32,
) (User, error) {
	if r == nil || r.pool == nil {
		return User{}, errors.New("database pool not configured")
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return User{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	userID := int32(0)
	if existingUserID != nil {
		userID = *existingUserID
	} else {
		provisionedID, provisionErr := provisionOIDCUserTx(ctx, queries, issuer, profile)
		if provisionErr != nil {
			if !isUniqueViolation(provisionErr) {
				return User{}, provisionErr
			}
			_ = tx.Rollback(ctx)
			return r.recoverCommittedOIDCIdentity(ctx, issuer, profile.Subject)
		}
		userID = provisionedID
	}
	email := profile.Email
	if _, err := queries.InsertOIDCIdentity(ctx, sqlcgen.InsertOIDCIdentityParams{
		Issuer:  issuer,
		Subject: profile.Subject,
		UserID:  userID,
		Email:   email,
	}); err != nil {
		if !isUniqueViolation(err) {
			return User{}, err
		}
		_ = tx.Rollback(ctx)
		return r.recoverCommittedOIDCIdentity(ctx, issuer, profile.Subject)
	}
	row, err := queries.GetUserByID(ctx, userID)
	if err != nil {
		return User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, err
	}
	return userFromOIDCUserIDRow(row), nil
}

func userFromOIDCUserIDRow(row sqlcgen.GetUserByIDRow) User {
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
	}
}

func provisionOIDCUserTx(
	ctx context.Context,
	queries *sqlcgen.Queries,
	issuer string,
	profile OIDCProfile,
) (int32, error) {
	username, err := availableOIDCUsernameTx(ctx, queries, issuer, profile)
	if err != nil {
		return 0, err
	}
	roleID, hasRole, err := defaultOIDCRoleForUpdateTx(ctx, queries)
	if err != nil {
		return 0, err
	}
	secret, err := randomSecret()
	if err != nil {
		return 0, err
	}
	password := "!" + secret
	name := profile.Name
	if name == "" {
		name = truncateRunes(username, NameMaxLength)
	}
	email := profile.Email
	userID, err := queries.InsertOIDCUser(ctx, sqlcgen.InsertOIDCUserParams{
		Username: username,
		Password: password,
		Name:     name,
		Email:    &email,
	})
	if err != nil {
		return 0, err
	}
	if hasRole {
		if err := queries.InsertOIDCUserRole(ctx, sqlcgen.InsertOIDCUserRoleParams{
			UsersID: userID,
			RolesID: roleID,
		}); err != nil {
			return 0, err
		}
	}
	return userID, nil
}

func availableOIDCUsernameTx(
	ctx context.Context,
	queries *sqlcgen.Queries,
	issuer string,
	profile OIDCProfile,
) (string, error) {
	for _, candidate := range usernameCandidates(profile, issuer) {
		exists, err := queries.UsernameExists(ctx, candidate)
		if err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
	}
	return "", newOidcError()
}

func defaultOIDCRoleForUpdateTx(
	ctx context.Context,
	queries *sqlcgen.Queries,
) (int32, bool, error) {
	roleID, err := queries.GetDefaultOIDCRoleForUpdate(ctx)
	if err == nil {
		return roleID, true, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return 0, false, err
}

func (r *SQLRepository) recoverCommittedOIDCIdentity(
	ctx context.Context,
	issuer, subject string,
) (User, error) {
	identity, findErr := r.FindOIDCIdentity(ctx, issuer, subject)
	if findErr == nil {
		return identity.User, nil
	}
	if !errors.Is(findErr, ErrNotFound) {
		return User{}, findErr
	}
	return User{}, newOidcError()
}

func isUniqueViolation(err error) bool {
	var pgError *pgconn.PgError
	return errors.As(err, &pgError) && pgError.Code == "23505"
}

func (r *SQLRepository) RecordOIDCLogin(
	ctx context.Context,
	issuer, subject string,
	userID int32,
	at time.Time,
) error {
	if r == nil || r.pool == nil {
		return errors.New("database pool not configured")
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin oidc login record transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := sqlcgen.New(tx)
	timestamp := pgtype.Timestamptz{Time: at.UTC(), Valid: true}
	if err := queries.UpdateOIDCIdentityLastLogin(ctx, sqlcgen.UpdateOIDCIdentityLastLoginParams{
		Issuer:      issuer,
		Subject:     subject,
		LastLoginAt: timestamp,
	}); err != nil {
		return err
	}
	if err := queries.UpdateOIDCUserLastLogin(ctx, sqlcgen.UpdateOIDCUserLastLoginParams{
		ID:        userID,
		LastLogin: timestamp,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
