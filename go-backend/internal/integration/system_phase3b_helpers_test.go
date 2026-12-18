//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/oauth"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/system"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type phase3bOptions struct {
	CaptchaEnabled     bool
	CaptchaStore       oauth.CaptchaStore
	Limiter            auth.LoginLimiter
	OIDC               oauth.OIDCConfig
	OIDCProviderClient *http.Client
	OIDCStateStore     oauth.OIDCStateStore
	Now                func() time.Time
}

type phase3bEnvironment struct {
	pool        *pgxpool.Pool
	redisClient *redis.Client
	tokens      *auth.TokenManager
	server      *httptestServer
	client      *http.Client
	repository  *oauth.SQLRepository
	service     *oauth.Service
	oidcService *oauth.OIDCService
	provider    *oauth.OIDCProvider
}

func phase3bDiscardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func prepareEmptyMigratedIntegration(t *testing.T) (*pgxpool.Pool, *redis.Client) {
	t.Helper()
	databaseURL, redisURL := requireIntegrationEnvironment(t)
	resetSchema(t, databaseURL)
	if err := db.RunMigrations(context.Background(), databaseURL); err != nil {
		t.Fatalf("RunMigrations() error = %v", err)
	}
	pool := openIntegrationPool(t, databaseURL)
	redisClient := newIntegrationRedisClient(t, redisURL)
	if err := redisClient.FlushDB(context.Background()).Err(); err != nil {
		t.Fatalf("FlushDB: %v", err)
	}
	return pool, redisClient
}

func newPhase3bEnvironment(t *testing.T, options phase3bOptions) *phase3bEnvironment {
	t.Helper()
	pool, redisClient := prepareSeededIntegration(t)
	return newPhase3bEnvironmentOnPool(t, pool, redisClient, options)
}

func newPhase3bEnvironmentOnPool(
	t *testing.T,
	pool *pgxpool.Pool,
	redisClient *redis.Client,
	options phase3bOptions,
) *phase3bEnvironment {
	t.Helper()
	tokens := integrationTokenManager()
	store := auth.NewRedisStore(redisClient)
	limiter := options.Limiter
	if limiter == nil {
		limiter = auth.NewLoginThrottle(redisClient)
	}
	accessCache := auth.NewAccessCache(redisClient)
	repository := oauth.NewSQLRepository(pool)
	captchaStore := options.CaptchaStore
	if captchaStore == nil {
		captchaStore = oauth.NewRedisCaptchaStore(redisClient)
	}
	service := oauth.NewService(repository, tokens, store, limiter, oauth.Options{
		TrustedProxyIPs: "127.0.0.1/32,::1/128",
		AccessCache:     accessCache,
		CaptchaEnabled:  options.CaptchaEnabled,
		CaptchaStore:    captchaStore,
	})
	logger := phase3bDiscardLogger()
	provider := oauth.NewOIDCProvider(options.OIDC, oauth.OIDCProviderOptions{
		Client: options.OIDCProviderClient,
		Now:    options.Now,
		Logger: logger,
	})
	stateStore := options.OIDCStateStore
	if stateStore == nil {
		stateStore = oauth.NewRedisOIDCStateStore(redisClient)
	}
	oidcService := oauth.NewOIDCService(oauth.OIDCServiceOptions{
		Config:          options.OIDC,
		Provider:        provider,
		StateStore:      stateStore,
		Accounts:        repository,
		Tokens:          tokens,
		AuthStore:       store,
		Limiter:         limiter,
		TrustedProxyIPs: "127.0.0.1/32,::1/128",
		Now:             options.Now,
		Logger:          logger,
	})
	authenticator := oauth.NewAuthenticator(service)
	auditMiddleware := audit.Middleware(system.NewOperationLogSink(pool), audit.Options{
		Logger:          logger,
		TrustedProxyIPs: "127.0.0.1/32,::1/128",
	})
	router := httpapi.NewRouter(httpapi.RouterDeps{
		Logger:             logger,
		CORSAllowedOrigins: []string{"http://localhost:9527", "http://127.0.0.1:9527"},
		Health:             httpapi.NewHealthHandler(pool, redisPinger{client: redisClient}),
	})
	routes := httpapi.NewRouteRegistry(router)
	oauth.NewHandler(service, authenticator).
		WithAudit(auditMiddleware).
		WithOIDC(oidcService).
		RegisterRoutes(routes)
	server := newHTTPTestServer(t, router)
	return &phase3bEnvironment{
		pool:        pool,
		redisClient: redisClient,
		tokens:      tokens,
		server:      server,
		client:      newIntegrationHTTPClient(),
		repository:  repository,
		service:     service,
		oidcService: oidcService,
		provider:    provider,
	}
}

func (e *phase3bEnvironment) request(
	t *testing.T,
	method, path, token string,
	payload any,
) integrationHTTPResponse {
	t.Helper()
	return requestJSON(t, e.client, method, e.server.URL+path, token, payload)
}

func (e *phase3bEnvironment) rawRequest(
	t *testing.T,
	method, path, token string,
	body []byte,
	contentType string,
) integrationHTTPResponse {
	t.Helper()
	request, err := http.NewRequestWithContext(
		context.Background(),
		method,
		e.server.URL+path,
		bytes.NewReader(body),
	)
	if err != nil {
		t.Fatalf("build raw request: %v", err)
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := e.client.Do(request)
	if err != nil {
		t.Fatalf("%s %s error = %v", method, path, err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	var envelope integrationEnvelope
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("decode envelope %q: %v", string(raw), err)
		}
	}
	return integrationHTTPResponse{
		Status:   response.StatusCode,
		Header:   response.Header.Clone(),
		Envelope: envelope,
		Raw:      raw,
	}
}

func (e *phase3bEnvironment) passwordLogin(
	t *testing.T,
	username, password string,
	extra map[string]any,
) integrationHTTPResponse {
	t.Helper()
	payload := map[string]any{"username": username, "password": password}
	for key, value := range extra {
		payload[key] = value
	}
	return e.request(t, http.MethodPost, "/api/v1/oauth/login/", "", payload)
}

func requireErrorCode(t *testing.T, response integrationHTTPResponse, status, code int, message string) {
	t.Helper()
	if response.Status != status || response.Envelope.Code != code {
		t.Fatalf(
			"unexpected error response: status=%d code=%d body=%s",
			response.Status,
			response.Envelope.Code,
			string(response.Raw),
		)
	}
	if message != "" && response.Envelope.Message != message {
		t.Fatalf("unexpected error message: %q body=%s", response.Envelope.Message, string(response.Raw))
	}
}

func sendRawJSONRequest(
	t *testing.T,
	client *http.Client,
	method, url string,
) integrationHTTPResponse {
	t.Helper()
	response, err := client.Do(mustRequest(t, method, url, nil, ""))
	if err != nil {
		t.Fatalf("raw request error = %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(response.Body)
	var envelope integrationEnvelope
	_ = json.Unmarshal(raw, &envelope)
	return integrationHTTPResponse{
		Status:   response.StatusCode,
		Header:   response.Header.Clone(),
		Envelope: envelope,
		Raw:      raw,
	}
}

func mustRequest(t *testing.T, method, url string, body io.Reader, contentType string) *http.Request {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), method, url, body)
	if err != nil {
		t.Fatalf("NewRequest error = %v", err)
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	return request
}
