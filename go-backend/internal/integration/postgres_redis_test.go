//go:build integration

package integration

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

func TestMigrateCommandProductionOnlyRequiresDatabaseURL(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		t.Skip("DATABASE_URL is required for migration integration test")
	}
	resetSchema(t, databaseURL)
	binaryPath := buildLiveServerBinary(t)
	command := exec.Command(binaryPath, "migrate")
	command.Env = []string{
		"APP_ENV=production",
		"DATABASE_URL=" + databaseURL,
	}
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("migrate command failed without Redis/app secrets: %v\n%s", err, string(output))
	}
	if !strings.Contains(string(output), "migrations complete") {
		t.Fatalf("unexpected migrate output: %s", string(output))
	}
	pool := openIntegrationPool(t, databaseURL)
	var gooseCount int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM goose_db_version`).Scan(&gooseCount); err != nil || gooseCount == 0 {
		t.Fatalf("goose version count after migrate = %d, err = %v", gooseCount, err)
	}
}

func TestMigrationsSeedIdempotentAndIdentitySequence(t *testing.T) {
	databaseURL, _ := requireIntegrationEnvironment(t)
	resetSchema(t, databaseURL)
	ctx := context.Background()
	if err := db.RunMigrations(ctx, databaseURL); err != nil {
		t.Fatalf("first RunMigrations() error = %v", err)
	}
	if err := db.RunMigrations(ctx, databaseURL); err != nil {
		t.Fatalf("second RunMigrations() error = %v", err)
	}
	pool := openIntegrationPool(t, databaseURL)

	rows, err := pool.Query(ctx, `
		SELECT table_name
		FROM information_schema.tables
		WHERE table_schema = 'public'
	`)
	if err != nil {
		t.Fatalf("query tables: %v", err)
	}
	defer rows.Close()
	tables := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan table name: %v", err)
		}
		tables[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate tables: %v", err)
	}
	expectedTables := []string{
		"system_departments",
		"system_permissions",
		"system_roles",
		"system_users",
		"system_notices",
		"system_notice_reads",
		"system_operation_log",
		"oauth_oidc_identities",
		"system_users_to_system_roles",
		"system_roles_to_system_permissions",
		"system_roles_to_system_departments",
		"goose_db_version",
	}
	for _, name := range expectedTables {
		if !tables[name] {
			t.Fatalf("missing table %s after migrations", name)
		}
	}
	var gooseCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM goose_db_version`).Scan(&gooseCount); err != nil || gooseCount == 0 {
		t.Fatalf("goose version count = %d, err = %v", gooseCount, err)
	}

	if err := db.RunSeed(ctx, pool, "test"); err != nil {
		t.Fatalf("first RunSeed() error = %v", err)
	}
	countedTables := []string{
		"system_departments",
		"system_permissions",
		"system_roles",
		"system_users",
		"system_notices",
		"system_notice_reads",
		"system_operation_log",
		"oauth_oidc_identities",
		"system_users_to_system_roles",
		"system_roles_to_system_permissions",
		"system_roles_to_system_departments",
	}
	beforeCounts := queryTableCounts(t, pool, countedTables)
	if beforeCounts["system_users"] != 2 || beforeCounts["system_roles"] != 2 || beforeCounts["system_departments"] != 1 {
		t.Fatalf("unexpected seed counts: %#v", beforeCounts)
	}

	verifySeedComponentsExist(t, pool)

	if _, err := pool.Exec(ctx, `
		UPDATE system_users
		SET name = '人工修改管理员', password = '!manual-lock'
		WHERE username = 'admin'
	`); err != nil {
		t.Fatalf("manually edit seeded admin: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		DELETE FROM system_users_to_system_roles
		WHERE users_id = (SELECT id FROM system_users WHERE username = 'visitor')
	`); err != nil {
		t.Fatalf("delete visitor role relation: %v", err)
	}
	if err := db.RunSeed(ctx, pool, "test"); err != nil {
		t.Fatalf("second RunSeed() error = %v", err)
	}
	afterCounts := queryTableCounts(t, pool, countedTables)
	if !reflect.DeepEqual(beforeCounts, afterCounts) {
		t.Fatalf("seed idempotency count drift: before=%#v after=%#v", beforeCounts, afterCounts)
	}
	var adminName, adminPassword string
	if err := pool.QueryRow(ctx, `
		SELECT name, password FROM system_users WHERE username = 'admin'
	`).Scan(&adminName, &adminPassword); err != nil {
		t.Fatalf("query seeded admin: %v", err)
	}
	if adminName != "人工修改管理员" || adminPassword != "!manual-lock" {
		t.Fatalf("seed overwrote existing user fields: name=%q password=%q", adminName, adminPassword)
	}
	var visitorRelationCount int
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM system_users_to_system_roles ur
		INNER JOIN system_users u ON u.id = ur.users_id
		WHERE u.username = 'visitor'
	`).Scan(&visitorRelationCount); err != nil {
		t.Fatalf("query visitor role relation: %v", err)
	}
	if visitorRelationCount != 1 {
		t.Fatalf("seed should restore missing join relation, count = %d", visitorRelationCount)
	}
	if err := db.RunSeed(ctx, pool, "production"); err == nil {
		t.Fatal("RunSeed must reject production environment")
	}

	var maxDepartmentID int32
	if err := pool.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM system_departments`).Scan(&maxDepartmentID); err != nil {
		t.Fatalf("query max department id: %v", err)
	}
	var firstNewID, secondNewID int32
	if err := pool.QueryRow(ctx, `
		INSERT INTO system_departments (name) VALUES ('临时部门一') RETURNING id
	`).Scan(&firstNewID); err != nil {
		t.Fatalf("insert department via identity: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO system_departments (name) VALUES ('临时部门二') RETURNING id
	`).Scan(&secondNewID); err != nil {
		t.Fatalf("insert second department via identity: %v", err)
	}
	if firstNewID <= maxDepartmentID || secondNewID != firstNewID+1 {
		t.Fatalf("identity sequence abnormal: max=%d first=%d second=%d", maxDepartmentID, firstNewID, secondNewID)
	}
}

func TestRefreshConcurrencyLogoutRevocationAndRedisDisconnect(t *testing.T) {
	pool, redisClient := prepareSeededIntegration(t)
	tokens := integrationTokenManager()
	server := newIntegrationHTTPServer(t, pool, redisClient, tokens)
	client := newIntegrationHTTPClient()
	loginPayload := map[string]string{
		"username": integrationUsername,
		"password": integrationPassword,
	}

	loginResponse := requestJSON(t, client, http.MethodPost, server.URL+"/api/v1/oauth/login/", "", loginPayload)
	login := decodeLoginResult(t, loginResponse)
	if login.TokenType != "bearer" || login.ExpiresIn != 1800 || login.RefreshExpiresIn != 604800 {
		t.Fatalf("unexpected login result: %#v", login)
	}

	const workers = 10
	start := make(chan struct{})
	results := make(chan struct {
		status int
		code   int
		err    error
	}, workers)
	var waitGroup sync.WaitGroup
	for range workers {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			<-start
			response, err := doJSONRequest(
				client,
				http.MethodPost,
				server.URL+"/api/v1/oauth/refresh-token/",
				"",
				map[string]string{"refreshToken": login.RefreshToken},
			)
			results <- struct {
				status int
				code   int
				err    error
			}{status: response.Status, code: response.Envelope.Code, err: err}
		}()
	}
	close(start)
	waitGroup.Wait()
	close(results)
	successCount := 0
	invalidCount := 0
	for result := range results {
		if result.err != nil {
			t.Fatalf("concurrent refresh request error = %v", result.err)
		}
		switch {
		case result.status == http.StatusOK && result.code == httpapi.CodeSuccess:
			successCount++
		case result.status == http.StatusUnauthorized && result.code == httpapi.CodeRefreshInvalid:
			invalidCount++
		default:
			t.Fatalf("unexpected concurrent refresh result: status=%d code=%d", result.status, result.code)
		}
	}
	if successCount != 1 || invalidCount != workers-1 {
		t.Fatalf("concurrent refresh success=%d invalid=%d", successCount, invalidCount)
	}

	secondLoginResponse := requestJSON(t, client, http.MethodPost, server.URL+"/api/v1/oauth/login/", "", loginPayload)
	secondLogin := decodeLoginResult(t, secondLoginResponse)
	logoutResponse := requestJSON(
		t,
		client,
		http.MethodPost,
		server.URL+"/api/v1/oauth/logout/",
		secondLogin.AccessToken,
		map[string]string{"refreshToken": secondLogin.RefreshToken},
	)
	requireSuccessEnvelope(t, logoutResponse)
	if logoutResponse.Envelope.Message != "登出成功" || string(logoutResponse.Envelope.Data) != "null" {
		t.Fatalf("unexpected logout response: %s", string(logoutResponse.Raw))
	}
	infoAfterLogout := requestJSON(
		t,
		client,
		http.MethodGet,
		server.URL+"/api/v1/oauth/info/",
		secondLogin.AccessToken,
		nil,
	)
	requireErrorEnvelope(t, infoAfterLogout, http.StatusUnauthorized, httpapi.CodeAccessTokenInvalid)
	refreshAfterLogout := requestJSON(
		t,
		client,
		http.MethodPost,
		server.URL+"/api/v1/oauth/refresh-token/",
		"",
		map[string]string{"refreshToken": secondLogin.RefreshToken},
	)
	requireErrorEnvelope(t, refreshAfterLogout, http.StatusUnauthorized, httpapi.CodeRefreshInvalid)

	parsedAccess, err := tokens.ParseAccess(secondLogin.AccessToken)
	if err != nil {
		t.Fatalf("ParseAccess() error = %v", err)
	}
	parsedRefresh, err := tokens.ParseRefresh(secondLogin.RefreshToken)
	if err != nil {
		t.Fatalf("ParseRefresh() error = %v", err)
	}
	assertRedisKey(t, redisClient, auth.AccessRevokedKey(parsedAccess.JTI), parsedAccess.ExpiresAt)
	assertRedisKey(t, redisClient, auth.RefreshConsumedKey(parsedRefresh.JTI), parsedRefresh.ExpiresAt)

	throttleUsername := "throttle_probe_user"
	for attempt := 1; attempt <= 4; attempt++ {
		response := requestJSON(t, client, http.MethodPost, server.URL+"/api/v1/oauth/login/", "", map[string]string{
			"username": throttleUsername,
			"password": "wrong-password",
		})
		requireErrorEnvelope(t, response, http.StatusUnauthorized, httpapi.CodeError)
	}
	fifthAttempt := requestJSON(t, client, http.MethodPost, server.URL+"/api/v1/oauth/login/", "", map[string]string{
		"username": throttleUsername,
		"password": "wrong-password",
	})
	requireErrorEnvelope(t, fifthAttempt, http.StatusTooManyRequests, httpapi.CodeRateLimit)
	retryAfter, err := strconv.Atoi(fifthAttempt.Header.Get("Retry-After"))
	if err != nil || retryAfter < 1 || retryAfter > 300 {
		t.Fatalf("unexpected Retry-After header %q (err=%v)", fifthAttempt.Header.Get("Retry-After"), err)
	}
	blockedAttempt := requestJSON(t, client, http.MethodPost, server.URL+"/api/v1/oauth/login/", "", map[string]string{
		"username": throttleUsername,
		"password": integrationPassword,
	})
	requireErrorEnvelope(t, blockedAttempt, http.StatusTooManyRequests, httpapi.CodeRateLimit)

	validLoginResponse := requestJSON(t, client, http.MethodPost, server.URL+"/api/v1/oauth/login/", "", loginPayload)
	validLogin := decodeLoginResult(t, validLoginResponse)
	brokenRedis := redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:1",
		DialTimeout:  100 * time.Millisecond,
		ReadTimeout:  100 * time.Millisecond,
		WriteTimeout: 100 * time.Millisecond,
		MaxRetries:   0,
	})
	t.Cleanup(func() { _ = brokenRedis.Close() })
	brokenServer := newIntegrationHTTPServer(t, pool, brokenRedis, tokens)

	loginUnavailable := requestJSON(t, client, http.MethodPost, brokenServer.URL+"/api/v1/oauth/login/", "", loginPayload)
	requireErrorEnvelope(t, loginUnavailable, http.StatusServiceUnavailable, httpapi.CodeServiceUnavailable)
	refreshUnavailable := requestJSON(
		t,
		client,
		http.MethodPost,
		brokenServer.URL+"/api/v1/oauth/refresh-token/",
		"",
		map[string]string{"refreshToken": validLogin.RefreshToken},
	)
	requireErrorEnvelope(t, refreshUnavailable, http.StatusServiceUnavailable, httpapi.CodeServiceUnavailable)
	protectedUnavailable := requestJSON(
		t,
		client,
		http.MethodGet,
		brokenServer.URL+"/api/v1/oauth/info/",
		validLogin.AccessToken,
		nil,
	)
	requireErrorEnvelope(t, protectedUnavailable, http.StatusServiceUnavailable, httpapi.CodeServiceUnavailable)
}

func queryTableCounts(t *testing.T, pool *pgxpool.Pool, tables []string) map[string]int {
	t.Helper()
	counts := make(map[string]int, len(tables))
	for _, table := range tables {
		var count int
		if err := pool.QueryRow(context.Background(), fmt.Sprintf("SELECT count(*) FROM %s", table)).Scan(&count); err != nil {
			t.Fatalf("count table %s: %v", table, err)
		}
		counts[table] = count
	}
	return counts
}

func assertRedisKey(t *testing.T, client *redis.Client, key string, expiresAt time.Time) {
	t.Helper()
	ctx := context.Background()
	value, err := client.Get(ctx, key).Result()
	if err != nil {
		t.Fatalf("redis GET %s error = %v", key, err)
	}
	if value != "1" {
		t.Fatalf("redis %s = %q, want 1", key, value)
	}
	ttl, err := client.TTL(ctx, key).Result()
	if err != nil {
		t.Fatalf("redis TTL %s error = %v", key, err)
	}
	if ttl <= 0 || ttl > time.Until(expiresAt)+2*time.Second {
		t.Fatalf("redis %s TTL = %v, expiresAt=%v", key, ttl, expiresAt)
	}
}

func verifySeedComponentsExist(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT DISTINCT component
		FROM system_permissions
		WHERE component IS NOT NULL AND component <> '' AND component <> 'Layout'
	`)
	if err != nil {
		t.Fatalf("query seeded menu components: %v", err)
	}
	defer rows.Close()
	viewsRoot := filepath.Join(repositoryRoot(t), "frontend", "src", "views")
	seen := 0
	for rows.Next() {
		var component string
		if err := rows.Scan(&component); err != nil {
			t.Fatalf("scan menu component: %v", err)
		}
		seen++
		componentPath := filepath.Join(viewsRoot, component+".vue")
		if _, err := os.Stat(componentPath); err != nil {
			t.Fatalf("seeded component %q does not exist at %s: %v", component, componentPath, err)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate menu components: %v", err)
	}
	if seen == 0 {
		t.Fatal("seed did not write any menu components")
	}
}
