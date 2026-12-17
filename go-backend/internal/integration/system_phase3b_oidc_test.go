//go:build integration

package integration

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/oauth"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	jose "github.com/go-jose/go-jose/v4"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

const oidcTestClientSecret = "oidc-client-secret-for-tests-0123456789abcdef"

type mockGrant struct {
	nonce         string
	codeChallenge string
}

type mockOIDCIdP struct {
	server *httptest.Server
	issuer string

	mu                 sync.Mutex
	discovery          map[string]any
	jwks               map[string]any
	primaryJWK         map[string]any
	rotatedJWK         map[string]any
	signingKey         *rsa.PrivateKey
	rotatedKey         *rsa.PrivateKey
	kid                string
	claims             map[string]any
	grants             map[string]mockGrant
	tokenRequests      []map[string]any
	discoveryFetches   int
	jwksFetches        int
	idTokenFactory     func(grant mockGrant) string
	codeSequence       int
	skipTokenPKCECheck bool
}

func newMockOIDCIdP(t *testing.T) *mockOIDCIdP {
	t.Helper()
	primary, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate primary RSA key: %v", err)
	}
	rotated, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rotated RSA key: %v", err)
	}
	idp := &mockOIDCIdP{
		signingKey: primary,
		rotatedKey: rotated,
		kid:        "primary",
		primaryJWK: rsaPublicJWK(&primary.PublicKey, "primary", "RS256"),
		rotatedJWK: rsaPublicJWK(&rotated.PublicKey, "rotated", "RS256"),
		grants:     map[string]mockGrant{},
		claims: map[string]any{
			"sub":                "idp-user-1",
			"email":              "alice@example.com",
			"email_verified":     true,
			"name":               "Alice",
			"preferred_username": "alice",
		},
	}
	idp.server = httptest.NewServer(http.HandlerFunc(idp.serveHTTP))
	idp.issuer = idp.server.URL
	idp.jwks = map[string]any{"keys": []any{idp.primaryJWK}}
	idp.discovery = map[string]any{
		"issuer":                                idp.issuer,
		"authorization_endpoint":                idp.issuer + "/authorize",
		"token_endpoint":                        idp.issuer + "/token",
		"jwks_uri":                              idp.issuer + "/jwks",
		"end_session_endpoint":                  idp.issuer + "/logout",
		"response_types_supported":              []any{"code"},
		"code_challenge_methods_supported":      []any{"S256"},
		"id_token_signing_alg_values_supported": []any{"RS256"},
		"token_endpoint_auth_methods_supported": []any{"client_secret_basic", "client_secret_post"},
	}
	t.Cleanup(idp.server.Close)
	return idp
}

func rsaPublicJWK(publicKey *rsa.PublicKey, kid, algorithm string) map[string]any {
	return map[string]any{
		"kty": "RSA",
		"use": "sig",
		"kid": kid,
		"alg": algorithm,
		"n":   base64.RawURLEncoding.EncodeToString(publicKey.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(publicKey.E)).Bytes()),
	}
}

func (idp *mockOIDCIdP) serveHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/.well-known/openid-configuration":
		idp.mu.Lock()
		idp.discoveryFetches++
		payload := cloneMap(idp.discovery)
		idp.mu.Unlock()
		_ = json.NewEncoder(w).Encode(payload)
	case r.Method == http.MethodGet && r.URL.Path == "/jwks":
		idp.mu.Lock()
		idp.jwksFetches++
		payload := cloneMap(idp.jwks)
		idp.mu.Unlock()
		_ = json.NewEncoder(w).Encode(payload)
	case r.Method == http.MethodPost && r.URL.Path == "/token":
		idp.handleToken(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (idp *mockOIDCIdP) handleToken(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_request"})
		return
	}
	form := map[string]any{}
	for key, values := range r.PostForm {
		if len(values) > 0 {
			form[key] = values[0]
		}
	}
	idp.mu.Lock()
	idp.tokenRequests = append(idp.tokenRequests, form)
	code, _ := form["code"].(string)
	grant, grantExists := idp.grants[code]
	if grantExists {
		delete(idp.grants, code)
	}
	factory := idp.idTokenFactory
	claims := cloneMap(idp.claims)
	signingKey := idp.signingKey
	kid := idp.kid
	issuer := idp.issuer
	skipPKCE := idp.skipTokenPKCECheck
	idp.mu.Unlock()
	verifier, _ := form["code_verifier"].(string)
	if !grantExists || (!skipPKCE && oidcPKCEChallenge(verifier) != grant.codeChallenge) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_grant"})
		return
	}
	var idToken string
	if factory != nil {
		idToken = factory(grant)
	} else {
		now := time.Now().Unix()
		claims["iss"] = issuer
		claims["aud"] = "dv-admin"
		claims["iat"] = now
		claims["exp"] = now + 300
		claims["nonce"] = grant.nonce
		idToken = signRS256Token(claims, signingKey, kid)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token": "idp-access-token",
		"token_type":   "Bearer",
		"id_token":     idToken,
	})
}

func cloneMap(value map[string]any) map[string]any {
	raw, _ := json.Marshal(value)
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	var decoded map[string]any
	_ = decoder.Decode(&decoded)
	return decoded
}

func oidcPKCEChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func sha256Text(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func signRS256Token(claims map[string]any, key *rsa.PrivateKey, kid string) string {
	options := (&jose.SignerOptions{}).WithType("JWT")
	if kid != "" {
		_ = options.WithHeader("kid", kid)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, options)
	if err != nil {
		panic(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		panic(err)
	}
	signature, err := signer.Sign(payload)
	if err != nil {
		panic(err)
	}
	compact, err := signature.CompactSerialize()
	if err != nil {
		panic(err)
	}
	return compact
}

func signHS256Token(claims map[string]any, secret string) string {
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.HS256, Key: []byte(secret)},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "primary"),
	)
	if err != nil {
		panic(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		panic(err)
	}
	signature, err := signer.Sign(payload)
	if err != nil {
		panic(err)
	}
	compact, err := signature.CompactSerialize()
	if err != nil {
		panic(err)
	}
	return compact
}

func unsignedNoneToken(claims map[string]any) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	payload, _ := json.Marshal(claims)
	return header + "." + base64.RawURLEncoding.EncodeToString(payload) + "."
}

func (idp *mockOIDCIdP) grantFromAuthorizationURL(t *testing.T, raw string) string {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse authorization URL: %v", err)
	}
	query := parsed.Query()
	if query.Get("response_type") != "code" ||
		query.Get("client_id") != "dv-admin" ||
		query.Get("code_challenge_method") != "S256" ||
		query.Get("nonce") == "" ||
		query.Get("state") == "" ||
		len(query.Get("code_challenge")) != 43 {
		t.Fatalf("unexpected authorization URL query: %s", raw)
	}
	idp.mu.Lock()
	defer idp.mu.Unlock()
	idp.codeSequence++
	code := fmt.Sprintf("code-%d", idp.codeSequence)
	idp.grants[code] = mockGrant{
		nonce:         query.Get("nonce"),
		codeChallenge: query.Get("code_challenge"),
	}
	return code
}

func (idp *mockOIDCIdP) setTokenFactory(factory func(grant mockGrant) string) {
	idp.mu.Lock()
	defer idp.mu.Unlock()
	idp.idTokenFactory = factory
}

func (idp *mockOIDCIdP) setClaims(overrides map[string]any) {
	idp.mu.Lock()
	defer idp.mu.Unlock()
	for key, value := range overrides {
		if value == nil {
			delete(idp.claims, key)
			continue
		}
		idp.claims[key] = value
	}
}

func (idp *mockOIDCIdP) rotateSigningKey() {
	idp.mu.Lock()
	defer idp.mu.Unlock()
	idp.signingKey = idp.rotatedKey
	idp.kid = "rotated"
	idp.jwks = map[string]any{"keys": []any{idp.primaryJWK, idp.rotatedJWK}}
}

func (idp *mockOIDCIdP) setSigningKey(key *rsa.PrivateKey, kid string) {
	idp.mu.Lock()
	defer idp.mu.Unlock()
	idp.signingKey = key
	idp.kid = kid
}

func (idp *mockOIDCIdP) setDiscoveryValue(key string, value any) {
	idp.mu.Lock()
	defer idp.mu.Unlock()
	if value == nil {
		delete(idp.discovery, key)
		return
	}
	idp.discovery[key] = value
}

func (idp *mockOIDCIdP) tokenRequestCount() int {
	idp.mu.Lock()
	defer idp.mu.Unlock()
	return len(idp.tokenRequests)
}

func (idp *mockOIDCIdP) jwksFetchCount() int {
	idp.mu.Lock()
	defer idp.mu.Unlock()
	return idp.jwksFetches
}

func (idp *mockOIDCIdP) discoveryFetchCount() int {
	idp.mu.Lock()
	defer idp.mu.Unlock()
	return idp.discoveryFetches
}

func (idp *mockOIDCIdP) tokenRequestSnapshot() []map[string]any {
	idp.mu.Lock()
	defer idp.mu.Unlock()
	result := make([]map[string]any, 0, len(idp.tokenRequests))
	for _, request := range idp.tokenRequests {
		result = append(result, cloneMap(request))
	}
	return result
}

func oidcTestConfig(idp *mockOIDCIdP, mutate func(*oauth.OIDCConfig)) oauth.OIDCConfig {
	config := oauth.OIDCConfig{
		Enabled:              true,
		Production:           false,
		Issuer:               idp.issuer,
		ClientID:             "dv-admin",
		ClientSecret:         oidcTestClientSecret,
		RedirectURI:          "https://admin.example.test/oidc/callback",
		Scopes:               "openid profile email",
		AutoProvision:        true,
		MatchExistingByEmail: false,
		AllowedEmailDomains:  []string{},
	}
	if mutate != nil {
		mutate(&config)
	}
	return config
}

func newOIDCIntegrationEnvironment(
	t *testing.T,
	idp *mockOIDCIdP,
	mutate func(*oauth.OIDCConfig),
) *phase3bEnvironment {
	t.Helper()
	return newPhase3bEnvironment(t, phase3bOptions{
		OIDC: oidcTestConfig(idp, mutate),
	})
}

func startOIDCFlow(t *testing.T, env *phase3bEnvironment) oauth.OIDCAuthorizationResult {
	t.Helper()
	response := env.request(t, http.MethodPost, "/api/v1/oauth/oidc/authorize/", "", nil)
	requireSuccessEnvelope(t, response)
	var result oauth.OIDCAuthorizationResult
	if err := json.Unmarshal(response.Envelope.Data, &result); err != nil {
		t.Fatalf("decode authorize result: %v", err)
	}
	if result.AuthorizationURL == "" || result.State == "" || result.FlowSecret == "" {
		t.Fatalf("unexpected authorize result: %#v", result)
	}
	return result
}

func callbackPayloadFor(auth oauth.OIDCAuthorizationResult, code string) map[string]any {
	return map[string]any{
		"authorizationCode": code,
		"state":             auth.State,
		"flowSecret":        auth.FlowSecret,
	}
}

func ssoLogin(
	t *testing.T,
	env *phase3bEnvironment,
	idp *mockOIDCIdP,
	mutate func(map[string]any),
) integrationHTTPResponse {
	t.Helper()
	authResult := startOIDCFlow(t, env)
	code := idp.grantFromAuthorizationURL(t, authResult.AuthorizationURL)
	payload := callbackPayloadFor(authResult, code)
	if mutate != nil {
		mutate(payload)
	}
	return env.request(t, http.MethodPost, "/api/v1/oauth/oidc/login/", "", payload)
}

func decodeOIDCLoginSuccess(t *testing.T, response integrationHTTPResponse) oauth.LoginResult {
	t.Helper()
	requireSuccessEnvelope(t, response)
	var result oauth.LoginResult
	if err := json.Unmarshal(response.Envelope.Data, &result); err != nil {
		t.Fatalf("decode oidc login result: %v", err)
	}
	if result.AccessToken == "" || result.RefreshToken == "" || result.TokenType != "bearer" {
		t.Fatalf("unexpected oidc login result: %#v", result)
	}
	return result
}

func currentUserIDFromToken(t *testing.T, env *phase3bEnvironment, accessToken string) int32 {
	t.Helper()
	response := env.request(t, http.MethodGet, "/api/v1/oauth/info/", accessToken, nil)
	requireSuccessEnvelope(t, response)
	var data struct {
		ID int32 `json:"id"`
	}
	if err := json.Unmarshal(response.Envelope.Data, &data); err != nil {
		t.Fatalf("decode oauth info: %v", err)
	}
	return data.ID
}

func queryInt64(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int64 {
	t.Helper()
	var value int64
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&value); err != nil {
		t.Fatalf("query int64 %q: %v", query, err)
	}
	return value
}

func TestPhase3BOIDCFullFlowStateTTLAndEndSession(t *testing.T) {
	idp := newMockOIDCIdP(t)
	env := newOIDCIntegrationEnvironment(t, idp, nil)
	authResult := startOIDCFlow(t, env)
	parsed, err := url.Parse(authResult.AuthorizationURL)
	if err != nil {
		t.Fatalf("parse authorization URL: %v", err)
	}
	query := parsed.Query()
	if query.Get("scope") != "openid profile email" || query.Get("redirect_uri") != "https://admin.example.test/oidc/callback" {
		t.Fatalf("unexpected authorization query: %s", authResult.AuthorizationURL)
	}
	stateRedisKey := "oidc:state:" + sha256Text(authResult.State)
	ttl, err := env.redisClient.TTL(context.Background(), stateRedisKey).Result()
	if err != nil || ttl <= 0 || ttl > 600*time.Second {
		t.Fatalf("state TTL = %v err=%v, want (0, 600s]", ttl, err)
	}
	record, err := env.redisClient.Get(context.Background(), stateRedisKey).Result()
	if err != nil {
		t.Fatalf("read state record: %v", err)
	}
	if strings.Contains(record, authResult.FlowSecret) || strings.Contains(record, authResult.State) {
		t.Fatalf("state record leaked raw secret or state: %s", record)
	}
	if !strings.Contains(record, sha256Text(authResult.FlowSecret)) {
		t.Fatalf("state record missing flowSecret hash: %s", record)
	}
	if exists, _ := env.redisClient.Exists(context.Background(), "oidc:state:"+authResult.State).Result(); exists != 0 {
		t.Fatal("state must be stored by hash key, not raw state")
	}

	code := idp.grantFromAuthorizationURL(t, authResult.AuthorizationURL)
	loginResponse := env.request(
		t,
		http.MethodPost,
		"/api/v1/oauth/oidc/login/",
		"",
		callbackPayloadFor(authResult, code),
	)
	tokens := decodeOIDCLoginSuccess(t, loginResponse)
	if tokens.ExpiresIn != 1800 || tokens.RefreshExpiresIn != 7*86400 {
		t.Fatalf("unexpected token expiry values: %#v", tokens)
	}
	userID := currentUserIDFromToken(t, env, tokens.AccessToken)
	refreshResponse := env.request(t, http.MethodPost, "/api/v1/oauth/refresh-token/", "", map[string]any{
		"refreshToken": tokens.RefreshToken,
	})
	requireSuccessEnvelope(t, refreshResponse)
	if count := queryInt64(t, env.pool, `SELECT count(*) FROM system_users`); count != 3 {
		t.Fatalf("seeded 2 users + 1 provisioned user expected, got %d", count)
	}
	if count := queryInt64(t, env.pool, `SELECT count(*) FROM oauth_oidc_identities`); count != 1 {
		t.Fatalf("identity count = %d, want 1", count)
	}
	identityUserID := int32(queryInt64(t, env.pool, `
		SELECT user_id FROM oauth_oidc_identities WHERE issuer = $1 AND subject = 'idp-user-1'
	`, idp.issuer))
	if identityUserID != userID {
		t.Fatalf("identity user = %d, token user = %d", identityUserID, userID)
	}
	if lastLogin := queryInt64(t, env.pool, `
		SELECT count(*) FROM oauth_oidc_identities
		WHERE issuer = $1 AND subject = 'idp-user-1' AND last_login_at IS NOT NULL
	`, idp.issuer); lastLogin != 1 {
		t.Fatal("identity last_login_at must be recorded")
	}
	if lastUserLogin := queryInt64(t, env.pool, `
		SELECT count(*) FROM system_users WHERE id = $1 AND last_login IS NOT NULL
	`, userID); lastUserLogin != 1 {
		t.Fatal("user last_login must be recorded")
	}
	requestsBeforeReplay := idp.tokenRequestCount()
	replayResponse := env.request(
		t,
		http.MethodPost,
		"/api/v1/oauth/oidc/login/",
		"",
		callbackPayloadFor(authResult, code),
	)
	requireErrorCode(t, replayResponse, http.StatusUnauthorized, httpapi.CodeError, oauth.MessageFlowInvalid)
	if idp.tokenRequestCount() != requestsBeforeReplay {
		t.Fatal("replayed state must not trigger token exchange")
	}

	secondAuth := startOIDCFlow(t, env)
	secondCode := idp.grantFromAuthorizationURL(t, secondAuth.AuthorizationURL)
	secondTokens := decodeOIDCLoginSuccess(t, env.request(
		t,
		http.MethodPost,
		"/api/v1/oauth/oidc/login/",
		"",
		callbackPayloadFor(secondAuth, secondCode),
	))
	if secondUserID := currentUserIDFromToken(t, env, secondTokens.AccessToken); secondUserID != userID {
		t.Fatalf("second login reused user = %d, want %d", secondUserID, userID)
	}

	forged := startOIDCFlow(t, env)
	forgedPayload := callbackPayloadFor(
		forged,
		idp.grantFromAuthorizationURL(t, forged.AuthorizationURL),
	)
	forgedPayload["state"] = "never-issued"
	forgedResponse := env.request(
		t,
		http.MethodPost,
		"/api/v1/oauth/oidc/login/",
		"",
		forgedPayload,
	)
	requireErrorCode(t, forgedResponse, http.StatusUnauthorized, httpapi.CodeError, oauth.MessageFlowInvalid)

	wrongSecretAuth := startOIDCFlow(t, env)
	wrongSecretCode := idp.grantFromAuthorizationURL(t, wrongSecretAuth.AuthorizationURL)
	requestCount := idp.tokenRequestCount()
	wrongSecretPayload := callbackPayloadFor(wrongSecretAuth, wrongSecretCode)
	wrongSecretPayload["flowSecret"] = "attacker-guess"
	wrongSecretResponse := env.request(
		t,
		http.MethodPost,
		"/api/v1/oauth/oidc/login/",
		"",
		wrongSecretPayload,
	)
	requireErrorCode(t, wrongSecretResponse, http.StatusUnauthorized, httpapi.CodeError, oauth.MessageFlowInvalid)
	consumedResponse := env.request(
		t,
		http.MethodPost,
		"/api/v1/oauth/oidc/login/",
		"",
		callbackPayloadFor(wrongSecretAuth, wrongSecretCode),
	)
	requireErrorCode(t, consumedResponse, http.StatusUnauthorized, httpapi.CodeError, oauth.MessageFlowInvalid)
	if idp.tokenRequestCount() != requestCount {
		t.Fatal("invalid flow secret must consume state before token exchange")
	}

	for _, body := range [][]byte{
		[]byte(""),
		[]byte("{}"),
		[]byte(`{"unexpected":"field"}`),
		[]byte("[]"),
		[]byte(`"{not json"`),
		[]byte(`{"authorizationCode":"c","state":"s","flowSecret":12345}`),
		[]byte(`{"authorizationCode":"c","state":"` + strings.Repeat("s", 2049) + `","flowSecret":"f"}`),
	} {
		rawResponse := env.rawRequest(
			t,
			http.MethodPost,
			"/api/v1/oauth/oidc/login/",
			"",
			body,
			"application/json",
		)
		requireErrorCode(t, rawResponse, http.StatusUnauthorized, httpapi.CodeError, oauth.MessageFlowInvalid)
	}
	assertOIDCLoginAuditRedacted(t, env, []string{
		authResult.State,
		authResult.FlowSecret,
		code,
		secondAuth.State,
		secondAuth.FlowSecret,
		secondCode,
		forged.State,
		forged.FlowSecret,
		forgedPayload["authorizationCode"].(string),
		wrongSecretAuth.State,
		wrongSecretAuth.FlowSecret,
		wrongSecretCode,
		"attacker-guess",
	})

	adminResponse := env.passwordLogin(t, "admin", "123456", nil)
	adminTokens := decodeLoginResult(t, adminResponse)
	endSession := env.request(
		t,
		http.MethodGet,
		"/api/v1/oauth/oidc/end-session/",
		adminTokens.AccessToken,
		nil,
	)
	requireSuccessEnvelope(t, endSession)
	var endData struct {
		EndSessionURL *string `json:"endSessionUrl"`
	}
	if err := json.Unmarshal(endSession.Envelope.Data, &endData); err != nil {
		t.Fatalf("decode end session: %v", err)
	}
	if endData.EndSessionURL == nil {
		t.Fatal("endSessionUrl must be present when IdP supports end_session_endpoint")
	}
	logoutParsed, err := url.Parse(*endData.EndSessionURL)
	if err != nil {
		t.Fatalf("parse end session URL: %v", err)
	}
	if logoutParsed.Query().Get("post_logout_redirect_uri") != "https://admin.example.test/dashboard" {
		t.Fatalf("unexpected post logout redirect: %s", *endData.EndSessionURL)
	}
	idp.setDiscoveryValue("end_session_endpoint", nil)
	env.provider.ResetMetadataCache()
	noEndpoint := env.request(
		t,
		http.MethodGet,
		"/api/v1/oauth/oidc/end-session/",
		adminTokens.AccessToken,
		nil,
	)
	requireSuccessEnvelope(t, noEndpoint)
	if !strings.Contains(string(noEndpoint.Envelope.Data), `"endSessionUrl":null`) {
		t.Fatalf("missing end_session_endpoint must return null: %s", string(noEndpoint.Envelope.Data))
	}
	env.provider.ResetMetadataCache()
	idp.server.Close()
	brokenDiscovery := env.request(
		t,
		http.MethodGet,
		"/api/v1/oauth/oidc/end-session/",
		adminTokens.AccessToken,
		nil,
	)
	requireSuccessEnvelope(t, brokenDiscovery)
	if !strings.Contains(string(brokenDiscovery.Envelope.Data), `"endSessionUrl":null`) {
		t.Fatalf("discovery failure must return null: %s", string(brokenDiscovery.Envelope.Data))
	}
}

func assertOIDCLoginAuditRedacted(
	t *testing.T,
	env *phase3bEnvironment,
	secrets []string,
) {
	t.Helper()
	rows, err := env.pool.Query(context.Background(), `
		SELECT request_body, request_context::text
		FROM system_operation_log
		WHERE path = '/api/v1/oauth/oidc/login/' AND method = 'POST'
	`)
	if err != nil {
		t.Fatalf("query OIDC login audit rows: %v", err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		count++
		var requestBody, requestContext string
		if err := rows.Scan(&requestBody, &requestContext); err != nil {
			t.Fatalf("scan OIDC login audit row: %v", err)
		}
		if requestBody != "" {
			t.Fatalf("OIDC login audit request_body must be empty: %q", requestBody)
		}
		combined := requestBody + "\n" + requestContext
		for _, secret := range secrets {
			if secret == "" {
				continue
			}
			if strings.Contains(combined, secret) {
				t.Fatalf("OIDC login audit leaked %q: %s", secret, combined)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate OIDC login audit rows: %v", err)
	}
	if count < 2 {
		t.Fatalf("expected successful and failed OIDC login audit rows, got %d", count)
	}
}

func TestPhase3BOIDCRejectsClaimsAlgorithmsAndIssuer(t *testing.T) {
	idp := newMockOIDCIdP(t)
	env := newOIDCIntegrationEnvironment(t, idp, nil)
	now := time.Now().Unix()
	baseClaims := func(grant mockGrant) map[string]any {
		return map[string]any{
			"iss":   idp.issuer,
			"sub":   "idp-user-1",
			"aud":   "dv-admin",
			"exp":   now + 300,
			"iat":   now,
			"nonce": grant.nonce,
		}
	}
	cases := []struct {
		name    string
		factory func() func(mockGrant) string
	}{
		{
			"wrong nonce",
			func() func(mockGrant) string {
				return func(grant mockGrant) string {
					claims := baseClaims(grant)
					claims["nonce"] = "wrong-nonce"
					return signRS256Token(claims, idp.signingKey, idp.kid)
				}
			},
		},
		{
			"wrong issuer",
			func() func(mockGrant) string {
				return func(grant mockGrant) string {
					claims := baseClaims(grant)
					claims["iss"] = "https://evil.example.test"
					return signRS256Token(claims, idp.signingKey, idp.kid)
				}
			},
		},
		{
			"wrong audience",
			func() func(mockGrant) string {
				return func(grant mockGrant) string {
					claims := baseClaims(grant)
					claims["aud"] = "other-client"
					return signRS256Token(claims, idp.signingKey, idp.kid)
				}
			},
		},
		{
			"HS256 weak algorithm",
			func() func(mockGrant) string {
				return func(grant mockGrant) string {
					return signHS256Token(baseClaims(grant), oidcTestClientSecret)
				}
			},
		},
		{
			"alg none",
			func() func(mockGrant) string {
				return func(grant mockGrant) string {
					return unsignedNoneToken(baseClaims(grant))
				}
			},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			idp.setTokenFactory(testCase.factory())
			response := ssoLogin(t, env, idp, nil)
			requireErrorCode(t, response, http.StatusUnauthorized, httpapi.CodeError, oauth.MessageProviderFailed)
		})
	}
	idp.setTokenFactory(nil)
	if count := queryInt64(t, env.pool, `SELECT count(*) FROM oauth_oidc_identities`); count != 0 {
		t.Fatalf("invalid ID tokens must not link identities: count=%d", count)
	}
	requestsBeforeIss := idp.tokenRequestCount()
	issResponse := ssoLogin(t, env, idp, func(payload map[string]any) {
		payload["iss"] = "https://evil.example.test"
	})
	requireErrorCode(t, issResponse, http.StatusUnauthorized, httpapi.CodeError, oauth.MessageProviderFailed)
	if idp.tokenRequestCount() != requestsBeforeIss {
		t.Fatal("callback iss mismatch must fail before token exchange")
	}
	idp.setDiscoveryValue("authorization_response_iss_parameter_supported", true)
	env.provider.ResetMetadataCache()
	missingIss := ssoLogin(t, env, idp, nil)
	requireErrorCode(t, missingIss, http.StatusUnauthorized, httpapi.CodeError, oauth.MessageProviderFailed)
	withIss := ssoLogin(t, env, idp, func(payload map[string]any) {
		payload["iss"] = idp.issuer
	})
	decodeOIDCLoginSuccess(t, withIss)
}

func TestPhase3BOIDCUnknownKidRefreshesJWKSOnce(t *testing.T) {
	idp := newMockOIDCIdP(t)
	env := newOIDCIntegrationEnvironment(t, idp, nil)
	decodeOIDCLoginSuccess(t, ssoLogin(t, env, idp, nil))
	if idp.jwksFetchCount() != 1 || idp.discoveryFetchCount() != 1 {
		t.Fatalf("expected initial caches: jwks=%d discovery=%d", idp.jwksFetchCount(), idp.discoveryFetchCount())
	}
	idp.rotateSigningKey()
	decodeOIDCLoginSuccess(t, ssoLogin(t, env, idp, nil))
	if idp.jwksFetchCount() != 2 {
		t.Fatalf("unknown kid should force refresh once: jwks=%d", idp.jwksFetchCount())
	}
	decodeOIDCLoginSuccess(t, ssoLogin(t, env, idp, nil))
	if idp.jwksFetchCount() != 2 {
		t.Fatalf("refreshed JWKS should be cached: jwks=%d", idp.jwksFetchCount())
	}
	idp.setSigningKey(idp.rotatedKey, "never-published")
	rejected := ssoLogin(t, env, idp, nil)
	requireErrorCode(t, rejected, http.StatusUnauthorized, httpapi.CodeError, oauth.MessageProviderFailed)
	if idp.jwksFetchCount() != 3 {
		t.Fatalf("still-unknown kid should refresh only once: jwks=%d", idp.jwksFetchCount())
	}
}

func TestPhase3BOIDCAccountBindingProvisioningAndEmailMatch(t *testing.T) {
	idp := newMockOIDCIdP(t)
	env := newOIDCIntegrationEnvironment(t, idp, nil)
	localHash, err := bcrypt.GenerateFromPassword([]byte("Local-passphrase-2026"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash local password: %v", err)
	}
	if _, err := env.pool.Exec(context.Background(), `
		INSERT INTO system_users (username, password, name, email, is_active)
		VALUES ('alice', $1, 'LocalAlice', 'local@example.com', 1)
	`, string(localHash)); err != nil {
		t.Fatalf("insert local alice: %v", err)
	}
	tokens := decodeOIDCLoginSuccess(t, ssoLogin(t, env, idp, nil))
	userID := currentUserIDFromToken(t, env, tokens.AccessToken)
	var username, name, email, password string
	if err := env.pool.QueryRow(context.Background(), `
		SELECT username, name, email, password FROM system_users WHERE id = $1
	`, userID).Scan(&username, &name, &email, &password); err != nil {
		t.Fatalf("query provisioned user: %v", err)
	}
	if username == "alice" || !strings.HasPrefix(username, "alice_") || len(username) != len("alice_")+6 {
		t.Fatalf("username collision should use suffixed candidate: %q", username)
	}
	if name != "Alice" || email != "alice@example.com" || !strings.HasPrefix(password, "!") || len(password) <= 32 {
		t.Fatalf("unexpected provisioned profile: name=%q email=%q password=%q", name, email, password)
	}
	defaultRoleID := queryScalarInt32(t, env.pool, `
		SELECT id FROM system_roles WHERE is_default = 1 AND status = 1 ORDER BY id LIMIT 1
	`)
	if roleCount := queryInt64(t, env.pool, `
		SELECT count(*) FROM system_users_to_system_roles WHERE users_id = $1 AND roles_id = $2
	`, userID, defaultRoleID); roleCount != 1 {
		t.Fatalf("provisioned user missing default role: count=%d", roleCount)
	}
	for _, attempt := range []string{"", "!", password, "Local-passphrase-2026"} {
		response := env.passwordLogin(t, username, attempt, nil)
		requireErrorCode(t, response, http.StatusUnauthorized, httpapi.CodeError, "用户名或密码错误")
	}

	legacyHash, _ := bcrypt.GenerateFromPassword([]byte("Legacy-passphrase-2026"), bcrypt.MinCost)
	var legacyID int32
	if err := env.pool.QueryRow(context.Background(), `
		INSERT INTO system_users (username, password, name, email, is_active)
		VALUES ('legacy', $1, '原姓名', 'old@example.com', 1)
		RETURNING id
	`, string(legacyHash)).Scan(&legacyID); err != nil {
		t.Fatalf("insert legacy user: %v", err)
	}
	if _, err := env.pool.Exec(context.Background(), `
		INSERT INTO oauth_oidc_identities (issuer, subject, user_id, email)
		VALUES ($1, 'legacy-sub', $2, 'old@example.com')
	`, idp.issuer, legacyID); err != nil {
		t.Fatalf("insert legacy identity: %v", err)
	}
	idp.setClaims(map[string]any{
		"sub":                "legacy-sub",
		"name":               "新姓名",
		"email":              "new@example.com",
		"preferred_username": "legacy-new",
	})
	legacyTokens := decodeOIDCLoginSuccess(t, ssoLogin(t, env, idp, nil))
	if id := currentUserIDFromToken(t, env, legacyTokens.AccessToken); id != legacyID {
		t.Fatalf("bound identity resolved to user %d, want %d", id, legacyID)
	}
	var legacyName, legacyEmail string
	if err := env.pool.QueryRow(context.Background(), `
		SELECT name, email FROM system_users WHERE id = $1
	`, legacyID).Scan(&legacyName, &legacyEmail); err != nil {
		t.Fatalf("query legacy user: %v", err)
	}
	if legacyName != "原姓名" || legacyEmail != "old@example.com" {
		t.Fatalf("bound user profile must not be overwritten: name=%q email=%q", legacyName, legacyEmail)
	}

	var disabledID int32
	if err := env.pool.QueryRow(context.Background(), `
		INSERT INTO system_users (username, password, name, is_active)
		VALUES ('disabled-oidc', '!disabled', '禁用用户', 0)
		RETURNING id
	`).Scan(&disabledID); err != nil {
		t.Fatalf("insert disabled user: %v", err)
	}
	if _, err := env.pool.Exec(context.Background(), `
		INSERT INTO oauth_oidc_identities (issuer, subject, user_id, email)
		VALUES ($1, 'disabled-sub', $2, 'disabled@example.com')
	`, idp.issuer, disabledID); err != nil {
		t.Fatalf("insert disabled identity: %v", err)
	}
	idp.setClaims(map[string]any{"sub": "disabled-sub", "email": "disabled@example.com"})
	disabledResponse := ssoLogin(t, env, idp, nil)
	requireErrorCode(t, disabledResponse, http.StatusUnauthorized, httpapi.CodeError, oauth.MessageUserDisabled)

	matchIdp := newMockOIDCIdP(t)
	matchEnv := newOIDCIntegrationEnvironment(t, matchIdp, func(config *oauth.OIDCConfig) {
		config.MatchExistingByEmail = true
	})
	for _, username := range []string{"email-one", "email-two"} {
		if _, err := matchEnv.pool.Exec(context.Background(), `
			INSERT INTO system_users (username, password, name, email, is_active)
			VALUES ($1, '!x', '本地用户', 'Alice@Example.com', 1)
		`, username); err != nil {
			t.Fatalf("insert email duplicate %s: %v", username, err)
		}
	}
	ambiguousResponse := ssoLogin(t, matchEnv, matchIdp, nil)
	requireErrorCode(t, ambiguousResponse, http.StatusUnauthorized, httpapi.CodeError, oauth.MessageEmailAmbiguous)
	if count := queryInt64(t, matchEnv.pool, `SELECT count(*) FROM oauth_oidc_identities`); count != 0 {
		t.Fatalf("ambiguous email must not link identity: count=%d", count)
	}
	if _, err := matchEnv.pool.Exec(context.Background(), `
		DELETE FROM system_users WHERE username = 'email-two'
	`); err != nil {
		t.Fatalf("delete duplicate user: %v", err)
	}
	idp2 := matchIdp
	idp2.setClaims(map[string]any{
		"sub":            "email-match-sub",
		"email":          "alice@example.com",
		"email_verified": true,
		"name":           "IDP Name",
	})
	existingID := queryScalarInt32(t, matchEnv.pool, `SELECT id FROM system_users WHERE username = 'email-one'`)
	matchedTokens := decodeOIDCLoginSuccess(t, ssoLogin(t, matchEnv, matchIdp, nil))
	if id := currentUserIDFromToken(t, matchEnv, matchedTokens.AccessToken); id != existingID {
		t.Fatalf("email match resolved user %d, want %d", id, existingID)
	}
	if identityCount := queryInt64(t, matchEnv.pool, `
		SELECT count(*) FROM oauth_oidc_identities WHERE issuer = $1 AND subject = 'email-match-sub'
	`, matchIdp.issuer); identityCount != 1 {
		t.Fatalf("email match identity count = %d, want 1", identityCount)
	}
}

func TestPhase3BOIDCConcurrentFirstLoginAndIPLimit(t *testing.T) {
	idp := newMockOIDCIdP(t)
	env := newOIDCIntegrationEnvironment(t, idp, nil)
	const concurrency = 3
	payloads := make([]map[string]any, 0, concurrency)
	for index := 0; index < concurrency; index++ {
		authResult := startOIDCFlow(t, env)
		code := idp.grantFromAuthorizationURL(t, authResult.AuthorizationURL)
		payloads = append(payloads, callbackPayloadFor(authResult, code))
	}
	start := make(chan struct{})
	responses := make(chan integrationHTTPResponse, concurrency)
	var waitGroup sync.WaitGroup
	for _, payload := range payloads {
		waitGroup.Add(1)
		go func(body map[string]any) {
			defer waitGroup.Done()
			<-start
			responses <- env.request(t, http.MethodPost, "/api/v1/oauth/oidc/login/", "", body)
		}(payload)
	}
	close(start)
	waitGroup.Wait()
	close(responses)
	successCount := 0
	for response := range responses {
		if response.Status == http.StatusOK && response.Envelope.Code == httpapi.CodeSuccess {
			successCount++
			continue
		}
		t.Fatalf("concurrent first login failed: status=%d body=%s", response.Status, string(response.Raw))
	}
	if successCount != concurrency {
		t.Fatalf("concurrent first login success count = %d, want %d", successCount, concurrency)
	}
	if count := queryInt64(t, env.pool, `SELECT count(*) FROM oauth_oidc_identities`); count != 1 {
		t.Fatalf("concurrent first login must create one identity: count=%d", count)
	}
	if count := queryInt64(t, env.pool, `
		SELECT count(*) FROM system_users WHERE username LIKE 'alice%'
	`); count != 1 {
		t.Fatalf("concurrent first login must create one user: count=%d", count)
	}

	limitIdp := newMockOIDCIdP(t)
	limitEnv := newOIDCIntegrationEnvironment(t, limitIdp, nil)
	for index := 0; index < auth.IPAttemptLimit; index++ {
		requireSuccessEnvelope(t, limitEnv.request(t, http.MethodPost, "/api/v1/oauth/oidc/authorize/", "", nil))
	}
	limitedAuthorize := limitEnv.request(t, http.MethodPost, "/api/v1/oauth/oidc/authorize/", "", nil)
	requireErrorCode(t, limitedAuthorize, http.StatusTooManyRequests, httpapi.CodeRateLimit, "")
	if limitedAuthorize.Header.Get("Retry-After") == "" {
		t.Fatal("429 response must include Retry-After")
	}
	limitedLogin := limitEnv.request(t, http.MethodPost, "/api/v1/oauth/oidc/login/", "", map[string]any{})
	requireErrorCode(t, limitedLogin, http.StatusTooManyRequests, httpapi.CodeRateLimit, "")
	_, _, ipKey := auth.RateLimitKeys("", "127.0.0.1")
	if count, _ := limitEnv.redisClient.ZCard(context.Background(), ipKey).Result(); count != auth.IPAttemptLimit {
		t.Fatalf("OIDC IP bucket zcard = %d, want %d", count, auth.IPAttemptLimit)
	}
}

func TestPhase3BOIDCDomainAndAutoProvisionPolicy(t *testing.T) {
	idp := newMockOIDCIdP(t)
	deniedEnv := newOIDCIntegrationEnvironment(t, idp, func(config *oauth.OIDCConfig) {
		config.AllowedEmailDomains = []string{"corp.example"}
	})
	deniedResponse := ssoLogin(t, deniedEnv, idp, nil)
	requireErrorCode(t, deniedResponse, http.StatusUnauthorized, httpapi.CodeError, oauth.MessageNotProvisioned)
	if count := queryInt64(t, deniedEnv.pool, `SELECT count(*) FROM oauth_oidc_identities`); count != 0 {
		t.Fatalf("domain-denied login must not create identity: count=%d", count)
	}

	allowedEnv := newOIDCIntegrationEnvironment(t, idp, func(config *oauth.OIDCConfig) {
		config.AllowedEmailDomains = []string{"EXAMPLE.COM"}
	})
	allowedTokens := decodeOIDCLoginSuccess(t, ssoLogin(t, allowedEnv, idp, nil))
	if allowedTokens.AccessToken == "" {
		t.Fatal("allowed email domain login should succeed")
	}

	disabledProvisionEnv := newOIDCIntegrationEnvironment(t, idp, func(config *oauth.OIDCConfig) {
		config.AutoProvision = false
	})
	notProvisioned := ssoLogin(t, disabledProvisionEnv, idp, nil)
	requireErrorCode(t, notProvisioned, http.StatusUnauthorized, httpapi.CodeError, oauth.MessageNotProvisioned)
	if count := queryInt64(t, disabledProvisionEnv.pool, `SELECT count(*) FROM oauth_oidc_identities`); count != 0 {
		t.Fatalf("auto provision disabled must not create identity: count=%d", count)
	}
}

func TestPhase3BOIDCRedisOutageAndDisabled(t *testing.T) {
	idp := newMockOIDCIdP(t)
	brokenClient := redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:1",
		DialTimeout:  100 * time.Millisecond,
		ReadTimeout:  100 * time.Millisecond,
		WriteTimeout: 100 * time.Millisecond,
		MaxRetries:   -1,
	})
	t.Cleanup(func() { _ = brokenClient.Close() })
	stateOutageEnv := newPhase3bEnvironment(t, phase3bOptions{
		OIDC:           oidcTestConfig(idp, nil),
		OIDCStateStore: oauth.NewRedisOIDCStateStore(brokenClient),
	})
	requireErrorCode(
		t,
		stateOutageEnv.request(t, http.MethodPost, "/api/v1/oauth/oidc/authorize/", "", nil),
		http.StatusServiceUnavailable,
		httpapi.CodeServiceUnavailable,
		oauth.MessageStateUnavailable,
	)
	loginOutage := stateOutageEnv.request(
		t,
		http.MethodPost,
		"/api/v1/oauth/oidc/login/",
		"",
		map[string]any{"authorizationCode": "c", "state": "s", "flowSecret": "f"},
	)
	requireErrorCode(t, loginOutage, http.StatusServiceUnavailable, httpapi.CodeServiceUnavailable, oauth.MessageStateUnavailable)

	throttleOutageEnv := newPhase3bEnvironment(t, phase3bOptions{
		OIDC:    oidcTestConfig(idp, nil),
		Limiter: auth.NewLoginThrottle(brokenClient),
	})
	requireErrorCode(
		t,
		throttleOutageEnv.request(t, http.MethodPost, "/api/v1/oauth/oidc/authorize/", "", nil),
		http.StatusServiceUnavailable,
		httpapi.CodeServiceUnavailable,
		"",
	)
	requireErrorCode(
		t,
		throttleOutageEnv.request(t, http.MethodPost, "/api/v1/oauth/oidc/login/", "", map[string]any{}),
		http.StatusServiceUnavailable,
		httpapi.CodeServiceUnavailable,
		"",
	)

	disabledEnv := newPhase3bEnvironment(t, phase3bOptions{})
	requireErrorCode(
		t,
		disabledEnv.request(t, http.MethodPost, "/api/v1/oauth/oidc/authorize/", "", nil),
		http.StatusUnauthorized,
		httpapi.CodeError,
		oauth.MessageDisabled,
	)
	requireErrorCode(
		t,
		disabledEnv.request(t, http.MethodPost, "/api/v1/oauth/oidc/login/", "", map[string]any{
			"authorizationCode": "c",
			"state":             "s",
			"flowSecret":        "f",
		}),
		http.StatusUnauthorized,
		httpapi.CodeError,
		oauth.MessageDisabled,
	)
	adminToken := decodeLoginResult(t, disabledEnv.passwordLogin(t, "admin", "123456", nil)).AccessToken
	endSession := disabledEnv.request(
		t,
		http.MethodGet,
		"/api/v1/oauth/oidc/end-session/",
		adminToken,
		nil,
	)
	requireSuccessEnvelope(t, endSession)
	if !strings.Contains(string(endSession.Envelope.Data), `"endSessionUrl":null`) {
		t.Fatalf("disabled end session must return null: %s", string(endSession.Envelope.Data))
	}
}
