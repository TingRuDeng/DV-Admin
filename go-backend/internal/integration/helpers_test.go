//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/files"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/information"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/oauth"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/system"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/media"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const (
	integrationSecret   = "go-integration-secret-key-0123456789-ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	integrationDefault  = "Go integration default passphrase 2026"
	integrationUsername = "admin"
	integrationPassword = "123456"
)

type integrationEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type integrationHTTPResponse struct {
	Status   int
	Header   http.Header
	Envelope integrationEnvelope
	Raw      []byte
}

type redisPinger struct {
	client *redis.Client
}

func (p redisPinger) Ping(ctx context.Context) error {
	if p.client == nil {
		return fmt.Errorf("redis client not configured")
	}
	return p.client.Ping(ctx).Err()
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func requireIntegrationEnvironment(t *testing.T) (string, string) {
	t.Helper()
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	redisURL := strings.TrimSpace(os.Getenv("REDIS_URL"))
	if databaseURL == "" || redisURL == "" {
		t.Skip("DATABASE_URL and REDIS_URL are required for integration tests")
	}
	return databaseURL, redisURL
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("resolve repository root: %v", err)
	}
	return root
}

func goBackendRoot(t *testing.T) string {
	t.Helper()
	return filepath.Join(repositoryRoot(t), "go-backend")
}

func resetSchema(t *testing.T, databaseURL string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect PostgreSQL for schema reset: %v", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, "DROP SCHEMA IF EXISTS public CASCADE"); err != nil {
		t.Fatalf("drop public schema: %v", err)
	}
	if _, err := conn.Exec(ctx, "CREATE SCHEMA public"); err != nil {
		t.Fatalf("create public schema: %v", err)
	}
}

func openIntegrationPool(t *testing.T, databaseURL string) *pgxpool.Pool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("parse DATABASE_URL: %v", err)
	}
	poolConfig.MaxConns = 10
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		t.Fatalf("create PostgreSQL pool: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Fatalf("ping PostgreSQL: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func newIntegrationRedisClient(t *testing.T, redisURL string) *redis.Client {
	t.Helper()
	options, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatalf("parse REDIS_URL: %v", err)
	}
	if password := os.Getenv("REDIS_PASSWORD"); password != "" {
		options.Password = password
	}
	options.DialTimeout = 2 * time.Second
	options.ReadTimeout = 2 * time.Second
	options.WriteTimeout = 2 * time.Second
	client := redis.NewClient(options)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		t.Fatalf("ping Redis: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func prepareSeededIntegration(t *testing.T) (*pgxpool.Pool, *redis.Client) {
	t.Helper()
	databaseURL, redisURL := requireIntegrationEnvironment(t)
	resetSchema(t, databaseURL)
	if err := db.RunMigrations(context.Background(), databaseURL); err != nil {
		t.Fatalf("RunMigrations() error = %v", err)
	}
	pool := openIntegrationPool(t, databaseURL)
	if err := db.RunSeed(context.Background(), pool, "test"); err != nil {
		t.Fatalf("RunSeed() error = %v", err)
	}
	redisClient := newIntegrationRedisClient(t, redisURL)
	if err := redisClient.FlushDB(context.Background()).Err(); err != nil {
		t.Fatalf("FlushDB: %v", err)
	}
	return pool, redisClient
}

func integrationTokenManager() *auth.TokenManager {
	return auth.NewTokenManager(
		integrationSecret,
		"dvadmin",
		30*time.Minute,
		7*24*time.Hour,
	)
}

func newIntegrationHTTPServer(
	t *testing.T,
	pool *pgxpool.Pool,
	redisClient *redis.Client,
	tokens *auth.TokenManager,
) *httptestServer {
	t.Helper()
	store := auth.NewRedisStore(redisClient)
	limiter := auth.NewLoginThrottle(redisClient)
	accessCache := auth.NewAccessCache(redisClient)
	repository := oauth.NewSQLRepository(pool)
	service := oauth.NewService(repository, tokens, store, limiter, oauth.Options{
		TrustedProxyIPs: "127.0.0.1/32,::1/128",
		AccessCache:     accessCache,
	})
	authenticator := oauth.NewAuthenticator(service)
	systemService := system.NewService(pool, store, accessCache, system.ServiceConfig{
		DefaultPassword:   integrationDefault,
		PasswordMinLength: auth.MinPasswordLength,
		PasswordMaxLength: auth.MaxPasswordLength,
		RefreshTokenTTL:   tokens.RefreshTTL(),
		MaxUploadSize:     10 * 1024 * 1024,
	})
	mediaRoot := filepath.Join(t.TempDir(), "media")
	auditSink := system.NewOperationLogSink(pool)
	auditMiddleware := audit.Middleware(auditSink, audit.Options{
		TrustedProxyIPs: "127.0.0.1/32,::1/128",
	})
	informationService := information.NewService(pool, store, information.ServiceConfig{
		PasswordMinLength: auth.MinPasswordLength,
		PasswordMaxLength: auth.MaxPasswordLength,
		RefreshTokenTTL:   tokens.RefreshTTL(),
		MediaRoot:         mediaRoot,
	})
	filesService := files.NewService(files.ServiceConfig{
		MediaRoot:     mediaRoot,
		MaxUploadSize: 10 * 1024 * 1024,
	})
	router := httpapi.NewRouter(httpapi.RouterDeps{
		CORSAllowedOrigins: []string{"http://localhost:9527", "http://127.0.0.1:9527", "http://localhost:9532"},
		Health:             httpapi.NewHealthHandler(pool, redisPinger{client: redisClient}),
	})
	routes := httpapi.NewRouteRegistry(router)
	oauth.NewHandler(service, authenticator).WithAudit(auditMiddleware).RegisterRoutes(routes)
	system.NewHandler(systemService, authenticator).WithAudit(auditMiddleware).RegisterRoutes(routes)
	information.NewHandler(informationService, authenticator).WithAudit(auditMiddleware).RegisterRoutes(routes)
	files.NewHandler(filesService, authenticator).WithAudit(auditMiddleware).RegisterRoutes(routes)
	router.Handle("/media/*", media.NewStaticHandler(mediaRoot))
	return newHTTPTestServer(t, router)
}

type httptestServer struct {
	URL    string
	Server *http.Server
}

func newHTTPTestServer(t *testing.T, handler http.Handler) *httptestServer {
	t.Helper()
	server := &http.Server{Handler: handler}
	listener := newLocalListener(t)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.Serve(listener)
	}()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
		<-done
	})
	return &httptestServer{URL: "http://" + listener.Addr().String(), Server: server}
}

func newLocalListener(t *testing.T) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen local port: %v", err)
	}
	return listener
}

func newIntegrationHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			Proxy: nil,
		},
	}
}

func requestJSON(
	t *testing.T,
	client *http.Client,
	method, url, accessToken string,
	payload any,
) integrationHTTPResponse {
	t.Helper()
	response, err := doJSONRequest(client, method, url, accessToken, payload)
	if err != nil {
		t.Fatalf("%s %s error = %v", method, url, err)
	}
	return response
}

func doJSONRequest(
	client *http.Client,
	method, url, accessToken string,
	payload any,
) (integrationHTTPResponse, error) {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return integrationHTTPResponse{}, err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(context.Background(), method, url, body)
	if err != nil {
		return integrationHTTPResponse{}, err
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if accessToken != "" {
		request.Header.Set("Authorization", "Bearer "+accessToken)
	}
	response, err := client.Do(request)
	if err != nil {
		return integrationHTTPResponse{}, err
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return integrationHTTPResponse{}, err
	}
	var envelope integrationEnvelope
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return integrationHTTPResponse{}, fmt.Errorf("decode response %q: %w", string(raw), err)
		}
	}
	return integrationHTTPResponse{
		Status:   response.StatusCode,
		Header:   response.Header.Clone(),
		Envelope: envelope,
		Raw:      raw,
	}, nil
}

func decodeLoginResult(t *testing.T, response integrationHTTPResponse) oauth.LoginResult {
	t.Helper()
	requireSuccessEnvelope(t, response)
	var result oauth.LoginResult
	if err := json.Unmarshal(response.Envelope.Data, &result); err != nil {
		t.Fatalf("decode login result: %v", err)
	}
	return result
}

func requireSuccessEnvelope(t *testing.T, response integrationHTTPResponse) {
	t.Helper()
	if response.Status != http.StatusOK || response.Envelope.Code != httpapi.CodeSuccess {
		t.Fatalf("unexpected success response: status=%d body=%s", response.Status, string(response.Raw))
	}
}

func requireErrorEnvelope(t *testing.T, response integrationHTTPResponse, status, code int) {
	t.Helper()
	if response.Status != status || response.Envelope.Code != code {
		t.Fatalf("unexpected error response: status=%d code=%d body=%s", response.Status, response.Envelope.Code, string(response.Raw))
	}
	if strings.TrimSpace(string(response.Envelope.Data)) != "null" {
		t.Fatalf("error data should be null: %s", string(response.Envelope.Data))
	}
}

func mergeEnvironment(overrides map[string]string) []string {
	result := make([]string, 0, len(os.Environ())+len(overrides))
	for _, item := range os.Environ() {
		key := item
		if index := strings.Index(item, "="); index >= 0 {
			key = item[:index]
		}
		if _, exists := overrides[key]; exists {
			continue
		}
		result = append(result, item)
	}
	for key, value := range overrides {
		result = append(result, key+"="+value)
	}
	return result
}
