//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/files"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/information"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/oauth"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/system"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/media"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/xuri/excelize/v2"
)

type phase3aOptions struct {
	mediaRoot            string
	maxUploadSize        int
	infoStateStore       auth.StateStore
	auditSink            audit.Sink
	filesTrustedProxyIPs *string
}

type phase3aEnvironment struct {
	pool        *pgxpool.Pool
	redisClient *redis.Client
	tokens      *auth.TokenManager
	server      *httptestServer
	client      *http.Client
	mediaRoot   string
	adminID     int32
	adminToken  string
}

func newPhase3aEnvironment(t *testing.T) *phase3aEnvironment {
	t.Helper()
	return newPhase3aEnvironmentWithOptions(t, phase3aOptions{})
}

func newPhase3aEnvironmentWithOptions(t *testing.T, options phase3aOptions) *phase3aEnvironment {
	t.Helper()
	pool, redisClient := prepareSeededIntegration(t)
	tokens := integrationTokenManager()
	mediaRoot := options.mediaRoot
	if strings.TrimSpace(mediaRoot) == "" {
		mediaRoot = filepath.Join(t.TempDir(), "media")
	}
	maxUploadSize := options.maxUploadSize
	if maxUploadSize <= 0 {
		maxUploadSize = 10 * 1024 * 1024
	}
	store := auth.NewRedisStore(redisClient)
	limiter := auth.NewLoginThrottle(redisClient)
	accessCache := auth.NewAccessCache(redisClient)
	repository := oauth.NewSQLRepository(pool)
	oauthService := oauth.NewService(repository, tokens, store, limiter, oauth.Options{
		TrustedProxyIPs: "127.0.0.1/32,::1/128",
		AccessCache:     accessCache,
	})
	authenticator := oauth.NewAuthenticator(oauthService)
	systemService := system.NewService(pool, store, accessCache, system.ServiceConfig{
		DefaultPassword:   integrationDefault,
		PasswordMinLength: auth.MinPasswordLength,
		PasswordMaxLength: auth.MaxPasswordLength,
		RefreshTokenTTL:   tokens.RefreshTTL(),
		MaxUploadSize:     maxUploadSize,
	})
	var auditSink audit.Sink = system.NewOperationLogSink(pool)
	if options.auditSink != nil {
		auditSink = options.auditSink
	}
	auditMiddleware := audit.Middleware(auditSink, audit.Options{
		Logger:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		TrustedProxyIPs: "127.0.0.1/32,::1/128",
	})
	infoStore := auth.StateStore(store)
	if options.infoStateStore != nil {
		infoStore = options.infoStateStore
	}
	informationService := information.NewService(pool, infoStore, information.ServiceConfig{
		PasswordMinLength: auth.MinPasswordLength,
		PasswordMaxLength: auth.MaxPasswordLength,
		RefreshTokenTTL:   tokens.RefreshTTL(),
		MediaRoot:         mediaRoot,
	})
	filesService := files.NewService(files.ServiceConfig{
		MediaRoot:     mediaRoot,
		MaxUploadSize: maxUploadSize,
	})
	filesTrustedProxyIPs := "127.0.0.1/32,::1/128"
	if options.filesTrustedProxyIPs != nil {
		filesTrustedProxyIPs = *options.filesTrustedProxyIPs
	}
	router := httpapi.NewRouter(httpapi.RouterDeps{
		CORSAllowedOrigins: []string{"http://localhost:9527", "http://127.0.0.1:9527"},
		AllowedHosts:       []string{"localhost", "127.0.0.1"},
		Health:             httpapi.NewHealthHandler(pool, redisPinger{client: redisClient}),
	})
	routes := httpapi.NewRouteRegistry(router)
	oauth.NewHandler(oauthService, authenticator).WithAudit(auditMiddleware).RegisterRoutes(routes)
	system.NewHandler(systemService, authenticator).WithAudit(auditMiddleware).RegisterRoutes(routes)
	information.NewHandler(informationService, authenticator).WithAudit(auditMiddleware).RegisterRoutes(routes)
	files.NewHandler(filesService, authenticator).
		WithAudit(auditMiddleware).
		WithTrustedProxyIPs(filesTrustedProxyIPs).
		RegisterRoutes(routes)
	router.Handle("/media/*", media.NewStaticHandler(mediaRoot))
	server := newHTTPTestServer(t, router)
	adminID := queryScalarInt32(t, pool, `SELECT id FROM system_users WHERE username = 'admin'`)
	adminToken := issueToken(t, tokens, adminID, "admin", "超级管理员", time.Now().UTC())
	return &phase3aEnvironment{
		pool:        pool,
		redisClient: redisClient,
		tokens:      tokens,
		server:      server,
		client:      newIntegrationHTTPClient(),
		mediaRoot:   mediaRoot,
		adminID:     adminID,
		adminToken:  adminToken,
	}
}

func (e *phase3aEnvironment) request(
	t *testing.T,
	method, path, token string,
	payload any,
) integrationHTTPResponse {
	t.Helper()
	return requestJSON(t, e.client, method, e.server.URL+path, token, payload)
}

func (e *phase3aEnvironment) requestWithHeaders(
	t *testing.T,
	method, path, token string,
	payload any,
	headers map[string]string,
) integrationHTTPResponse {
	t.Helper()
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(context.Background(), method, e.server.URL+path, body)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	response, err := e.client.Do(request)
	if err != nil {
		t.Fatalf("%s %s error = %v", method, path, err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	var envelope integrationEnvelope
	if len(bytes.TrimSpace(raw)) > 0 {
		_ = json.Unmarshal(raw, &envelope)
	}
	return integrationHTTPResponse{
		Status:   response.StatusCode,
		Header:   response.Header.Clone(),
		Envelope: envelope,
		Raw:      raw,
	}
}

func (e *phase3aEnvironment) loginSuccess(t *testing.T, username, password string) oauth.LoginResult {
	t.Helper()
	response := e.request(t, http.MethodPost, "/api/v1/oauth/login/", "", map[string]string{
		"username": username,
		"password": password,
	})
	return decodeLoginResult(t, response)
}

func (e *phase3aEnvironment) uploadMultipart(
	t *testing.T,
	path, token, fieldName, filename, contentType string,
	content []byte,
	query string,
) integrationHTTPResponse {
	t.Helper()
	return e.uploadMultipartWithHost(
		t,
		path,
		token,
		fieldName,
		filename,
		contentType,
		content,
		query,
		"",
	)
}

func (e *phase3aEnvironment) uploadMultipartWithHost(
	t *testing.T,
	path, token, fieldName, filename, contentType string,
	content []byte,
	query, host string,
) integrationHTTPResponse {
	t.Helper()
	body, contentTypeHeader := buildMultipartUpload(t, fieldName, filename, contentType, content)
	url := e.server.URL + path
	if query != "" {
		url += "?" + query
	}
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, body)
	if err != nil {
		t.Fatalf("build multipart request: %v", err)
	}
	request.Header.Set("Content-Type", contentTypeHeader)
	if host != "" {
		request.Host = host
		request.Header.Set("Host", host)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := e.client.Do(request)
	if err != nil {
		t.Fatalf("multipart request error: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read multipart response: %v", err)
	}
	var envelope integrationEnvelope
	_ = json.Unmarshal(raw, &envelope)
	return integrationHTTPResponse{
		Status:   response.StatusCode,
		Header:   response.Header.Clone(),
		Envelope: envelope,
		Raw:      raw,
	}
}

func buildMultipartUpload(
	t *testing.T,
	fieldName, filename, contentType string,
	content []byte,
) (*bytes.Buffer, string) {
	t.Helper()
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	header := make(map[string][]string)
	header["Content-Disposition"] = []string{
		fmt.Sprintf(`form-data; name="%s"; filename="%s"`, fieldName, filename),
	}
	header["Content-Type"] = []string{contentType}
	part, err := writer.CreatePart(map[string][]string{
		"Content-Disposition": header["Content-Disposition"],
		"Content-Type":        header["Content-Type"],
	})
	if err != nil {
		t.Fatalf("create multipart part: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write multipart part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	return &buffer, writer.FormDataContentType()
}

func (e *phase3aEnvironment) uploadMultipartDirect(
	t *testing.T,
	path, token, fieldName, filename, contentType string,
	content []byte,
	query, host, forwardedProto, remoteAddr string,
) integrationHTTPResponse {
	t.Helper()
	body, contentTypeHeader := buildMultipartUpload(t, fieldName, filename, contentType, content)
	url := e.server.URL + path
	if query != "" {
		url += "?" + query
	}
	request := httptest.NewRequest(http.MethodPost, url, body)
	request.Header.Set("Content-Type", contentTypeHeader)
	if host != "" {
		request.Host = host
	}
	if forwardedProto != "" {
		request.Header.Set("X-Forwarded-Proto", forwardedProto)
	}
	if remoteAddr != "" {
		request.RemoteAddr = remoteAddr
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	e.server.Server.Handler.ServeHTTP(recorder, request)
	raw := recorder.Body.Bytes()
	var envelope integrationEnvelope
	_ = json.Unmarshal(raw, &envelope)
	return integrationHTTPResponse{
		Status:   recorder.Code,
		Header:   recorder.Header().Clone(),
		Envelope: envelope,
		Raw:      raw,
	}
}

func (e *phase3aEnvironment) rawRequest(
	t *testing.T,
	method, path string,
) (int, []byte) {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), method, e.server.URL+path, nil)
	if err != nil {
		t.Fatalf("build raw request: %v", err)
	}
	response, err := e.client.Do(request)
	if err != nil {
		t.Fatalf("raw request error: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read raw response: %v", err)
	}
	return response.StatusCode, raw
}

func (e *phase3aEnvironment) createOperator(
	t *testing.T,
	username string,
	permissions []string,
	dataScope int32,
	deptIDs []int32,
	userDeptID *int32,
) (int32, int32, string) {
	t.Helper()
	roleID := insertPhase2Role(t, e.pool, "p3_"+username, "p3_"+username, 1, dataScope)
	permissionIDs := make([]int32, 0, len(permissions))
	for _, permission := range permissions {
		permissionIDs = append(permissionIDs, insertPhase2Permission(t, e.pool, permission))
	}
	attachRolePermissions(t, e.pool, roleID, permissionIDs...)
	if len(deptIDs) > 0 {
		attachRoleDepartments(t, e.pool, roleID, deptIDs...)
	}
	displayName := "操作员_" + username
	displayRunes := []rune(displayName)
	if len(displayRunes) > 20 {
		displayName = string(displayRunes[:20])
	}
	userID := insertPhase2User(t, e.pool, username, "", displayName, userDeptID, 1, false)
	attachUserRoles(t, e.pool, userID, roleID)
	token := issueToken(t, e.tokens, userID, username, username, time.Now().UTC())
	return userID, roleID, token
}

func insertOperationLog(
	t *testing.T,
	pool *pgxpool.Pool,
	userID *int32,
	username, operation, method, path, requestID, objectType, objectID, requestBody, responseBody, ip string,
	createdAt time.Time,
	status int32,
	executionTime int32,
	requestContext map[string]any,
) int32 {
	t.Helper()
	encodedContext, err := json.Marshal(requestContext)
	if err != nil {
		t.Fatalf("marshal request context: %v", err)
	}
	return queryScalarInt32(
		t,
		pool,
		`INSERT INTO system_operation_log (
			user_id, username, name, operation, method, path, request_id, object_type, object_id,
			query_params, request_context, request_body, response_status, response_body,
			ip, browser, os, execution_time, status, error_msg, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$21)
		RETURNING id`,
		userID, username, username, operation, method, path, requestID, objectType, objectID,
		"", encodedContext, requestBody, 200, responseBody, ip, "Chrome", "MacOS",
		executionTime, status, "", createdAt,
	)
}

func buildUserImportWorkbook(t *testing.T, headers []string, rows [][]string) []byte {
	t.Helper()
	workbook := excelize.NewFile()
	defer func() { _ = workbook.Close() }()
	for index, header := range headers {
		cell, err := excelize.CoordinatesToCellName(index+1, 1)
		if err != nil {
			t.Fatalf("cell name: %v", err)
		}
		if err := workbook.SetCellValue("Sheet1", cell, header); err != nil {
			t.Fatalf("set header: %v", err)
		}
	}
	for rowIndex, row := range rows {
		for index, value := range row {
			cell, err := excelize.CoordinatesToCellName(index+1, rowIndex+2)
			if err != nil {
				t.Fatalf("cell name: %v", err)
			}
			if err := workbook.SetCellValue("Sheet1", cell, value); err != nil {
				t.Fatalf("set row: %v", err)
			}
		}
	}
	buffer, err := workbook.WriteToBuffer()
	if err != nil {
		t.Fatalf("write workbook: %v", err)
	}
	return buffer.Bytes()
}

func userImportHeaders() []string {
	return []string{"用户名*", "姓名", "邮箱", "手机号", "性别", "部门ID", "角色ID(多个用逗号分隔)"}
}

func (e *phase3aEnvironment) createUser(
	t *testing.T,
	username, password, name string,
	deptID *int32,
) int32 {
	t.Helper()
	return insertPhase2User(t, e.pool, username, password, name, deptID, 1, false)
}

func (e *phase3aEnvironment) loginToken(
	t *testing.T,
	username, password string,
) string {
	t.Helper()
	return e.loginSuccess(t, username, password).AccessToken
}

func readFileBytes(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file %s: %v", path, err)
	}
	return content
}
