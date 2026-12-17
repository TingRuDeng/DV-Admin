//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/oauth"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type phase2Environment struct {
	pool        *pgxpool.Pool
	redisClient *redis.Client
	tokens      *auth.TokenManager
	server      *httptestServer
	client      *http.Client
	adminID     int32
	adminToken  string
}

func newPhase2Environment(t *testing.T) *phase2Environment {
	t.Helper()
	pool, redisClient := prepareSeededIntegration(t)
	tokens := integrationTokenManager()
	server := newIntegrationHTTPServer(t, pool, redisClient, tokens)
	adminID := queryScalarInt32(t, pool, `SELECT id FROM system_users WHERE username = 'admin'`)
	adminToken := issueToken(t, tokens, adminID, "admin", "超级管理员", time.Now().UTC())
	return &phase2Environment{
		pool:        pool,
		redisClient: redisClient,
		tokens:      tokens,
		server:      server,
		client:      newIntegrationHTTPClient(),
		adminID:     adminID,
		adminToken:  adminToken,
	}
}

func issueToken(
	t *testing.T,
	tokens *auth.TokenManager,
	userID int32,
	username, name string,
	sessionStartedAt time.Time,
) string {
	t.Helper()
	pair, err := tokens.IssuePair(int64(userID), username, name, sessionStartedAt)
	if err != nil {
		t.Fatalf("IssuePair() error = %v", err)
	}
	return pair.AccessToken
}

func issueTokenPair(
	t *testing.T,
	tokens *auth.TokenManager,
	userID int32,
	username, name string,
	sessionStartedAt time.Time,
) auth.TokenPair {
	t.Helper()
	pair, err := tokens.IssuePair(int64(userID), username, name, sessionStartedAt)
	if err != nil {
		t.Fatalf("IssuePair() error = %v", err)
	}
	return pair
}

func queryScalarInt32(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int32 {
	t.Helper()
	var value int32
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&value); err != nil {
		t.Fatalf("query scalar int32 %q error = %v", sql, err)
	}
	return value
}

func execSQL(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q error = %v", sql, err)
	}
}

func insertPhase2Dept(t *testing.T, pool *pgxpool.Pool, name string, parentID *int32) int32 {
	t.Helper()
	return queryScalarInt32(
		t,
		pool,
		`INSERT INTO system_departments (name, status, sort, parent_id) VALUES ($1, 1, 0, $2) RETURNING id`,
		name,
		parentID,
	)
}

func insertPhase2Permission(t *testing.T, pool *pgxpool.Pool, perm string) int32 {
	t.Helper()
	name := perm
	if len([]rune(name)) > 30 {
		name = string([]rune(name)[:30])
	}
	return queryScalarInt32(
		t,
		pool,
		`INSERT INTO system_permissions (name, type, perm, sort, visible) VALUES ($1, 'BUTTON', $2, 0, 1) RETURNING id`,
		name,
		perm,
	)
}

func insertPhase2Role(
	t *testing.T,
	pool *pgxpool.Pool,
	name, code string,
	status, dataScope int32,
) int32 {
	t.Helper()
	return queryScalarInt32(
		t,
		pool,
		`INSERT INTO system_roles (name, code, status, sort, is_default, "desc", data_scope)
		 VALUES ($1, $2, $3, 0, 0, '', $4) RETURNING id`,
		name,
		code,
		status,
		dataScope,
	)
}

func attachRolePermissions(t *testing.T, pool *pgxpool.Pool, roleID int32, permissionIDs ...int32) {
	t.Helper()
	for _, permissionID := range permissionIDs {
		execSQL(
			t,
			pool,
			`INSERT INTO system_roles_to_system_permissions (roles_id, permissions_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			roleID,
			permissionID,
		)
	}
}

func attachRoleDepartments(t *testing.T, pool *pgxpool.Pool, roleID int32, deptIDs ...int32) {
	t.Helper()
	for _, deptID := range deptIDs {
		execSQL(
			t,
			pool,
			`INSERT INTO system_roles_to_system_departments (roles_id, departments_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			roleID,
			deptID,
		)
	}
}

func insertPhase2User(
	t *testing.T,
	pool *pgxpool.Pool,
	username, password, name string,
	deptID *int32,
	isActive int32,
	isSuperuser bool,
) int32 {
	t.Helper()
	hashed := "!"
	if password != "" {
		value, err := auth.HashPassword(password)
		if err != nil {
			t.Fatalf("HashPassword() error = %v", err)
		}
		hashed = value
	}
	return queryScalarInt32(
		t,
		pool,
		`INSERT INTO system_users (username, password, name, name_pinyin, name_pinyin_initials, is_active, is_superuser, dept_id, avatar)
		 VALUES ($1, $2, $3, '', '', $4, $5, $6, 'avatar/default.png') RETURNING id`,
		username,
		hashed,
		name,
		isActive,
		isSuperuser,
		deptID,
	)
}

func attachUserRoles(t *testing.T, pool *pgxpool.Pool, userID int32, roleIDs ...int32) {
	t.Helper()
	for _, roleID := range roleIDs {
		execSQL(
			t,
			pool,
			`INSERT INTO system_users_to_system_roles (users_id, roles_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			userID,
			roleID,
		)
	}
}

func createOperatorWithPermission(
	t *testing.T,
	pool *pgxpool.Pool,
	username string,
	perm string,
	extraRoleBuilder func(roleID int32),
) (int32, int32) {
	t.Helper()
	permissionID := insertPhase2Permission(t, pool, perm)
	roleID := insertPhase2Role(t, pool, "role_"+username, "code_"+username, 1, 1)
	attachRolePermissions(t, pool, roleID, permissionID)
	if extraRoleBuilder != nil {
		extraRoleBuilder(roleID)
	}
	userID := insertPhase2User(t, pool, username, "", username, nil, 1, false)
	attachUserRoles(t, pool, userID, roleID)
	return userID, roleID
}

func (e *phase2Environment) request(
	t *testing.T,
	method, path, token string,
	payload any,
) integrationHTTPResponse {
	t.Helper()
	return requestJSON(t, e.client, method, e.server.URL+path, token, payload)
}

func decodeEnvelopeData[T any](t *testing.T, response integrationHTTPResponse) T {
	t.Helper()
	requireSuccessEnvelope(t, response)
	var result T
	if err := json.Unmarshal(response.Envelope.Data, &result); err != nil {
		t.Fatalf("decode response data %s: %v", string(response.Envelope.Data), err)
	}
	return result
}

func requireAnyErrorEnvelope(t *testing.T, response integrationHTTPResponse) {
	t.Helper()
	if response.Status == http.StatusOK && response.Envelope.Code == 20000 {
		t.Fatalf("expected error response, got success: %s", string(response.Raw))
	}
	if string(response.Envelope.Data) != "null" {
		t.Fatalf("error response data should be null: %s", string(response.Raw))
	}
}

func (e *phase2Environment) login(
	t *testing.T,
	username, password string,
) integrationHTTPResponse {
	t.Helper()
	return e.request(t, http.MethodPost, "/api/v1/oauth/login/", "", map[string]string{
		"username": username,
		"password": password,
	})
}

func (e *phase2Environment) loginSuccess(t *testing.T, username, password string) oauth.LoginResult {
	t.Helper()
	return decodeLoginResult(t, e.login(t, username, password))
}

func formatInt32(id int32) string {
	return fmt.Sprintf("%d", id)
}

func queryScalarText(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) string {
	t.Helper()
	var value string
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&value); err != nil {
		t.Fatalf("query scalar text %q error = %v", sql, err)
	}
	return value
}
