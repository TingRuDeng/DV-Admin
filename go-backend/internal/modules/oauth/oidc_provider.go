package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const maxOIDCProviderBodyBytes = 1 << 20

type OIDCProviderOptions struct {
	Client *http.Client
	Now    func() time.Time
	Logger *slog.Logger
}

type oidcMetadataEntry struct {
	fetchedAt time.Time
	value     any
}

type OIDCProvider struct {
	cfg          OIDCConfig
	client       *http.Client
	now          func() time.Time
	logger       *slog.Logger
	mu           sync.Mutex
	metadata     map[string]oidcMetadataEntry
	configWarned bool
}

func NewOIDCProvider(cfg OIDCConfig, options OIDCProviderOptions) *OIDCProvider {
	client := &http.Client{}
	if options.Client != nil {
		copied := *options.Client
		client = &copied
	}
	client.Timeout = time.Duration(HTTPTimeoutSeconds) * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	nowFunc := options.Now
	if nowFunc == nil {
		nowFunc = time.Now
	}
	logger := options.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &OIDCProvider{
		cfg:      cfg,
		client:   client,
		now:      nowFunc,
		logger:   logger,
		metadata: make(map[string]oidcMetadataEntry),
	}
}

func (p *OIDCProvider) ResetMetadataCache() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.metadata = make(map[string]oidcMetadataEntry)
	p.configWarned = false
}

func (p *OIDCProvider) ensureProviderConfigured() error {
	errorsList := oidcSettingsErrors(p.cfg.Issuer, p.cfg.ClientID, p.cfg.RedirectURI, p.cfg.Production)
	if len(errorsList) == 0 {
		return nil
	}
	p.mu.Lock()
	warned := p.configWarned
	if !warned {
		p.configWarned = true
	}
	p.mu.Unlock()
	if !warned && p.logger != nil {
		p.logger.Warn("OIDC 单点登录配置无效：" + strings.Join(errorsList, "；"))
	}
	return newOidcError()
}

func (p *OIDCProvider) cached(key string) (any, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, exists := p.metadata[key]
	if !exists {
		return nil, false
	}
	if p.now().Sub(entry.fetchedAt) >= time.Duration(MetadataCacheSeconds)*time.Second {
		return nil, false
	}
	return entry.value, true
}

func (p *OIDCProvider) cache(key string, value any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.metadata[key] = oidcMetadataEntry{fetchedAt: p.now(), value: value}
}

func (p *OIDCProvider) logFailure(message string, attributes ...any) {
	if p.logger != nil {
		p.logger.Warn(message, attributes...)
	}
}

func (p *OIDCProvider) getJSON(ctx context.Context, requestURL string) (any, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		p.logFailure("OIDC 身份提供方请求失败", "errorType", fmt.Sprintf("%T", err))
		return nil, newOidcError()
	}
	request.Header.Set("Accept", "application/json")
	return p.doJSON(request)
}

func (p *OIDCProvider) postForm(
	ctx context.Context,
	requestURL string,
	form map[string]string,
	headers map[string]string,
) (any, error) {
	values := url.Values{}
	for key, value := range form {
		values.Set(key, value)
	}
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		requestURL,
		strings.NewReader(values.Encode()),
	)
	if err != nil {
		p.logFailure("OIDC 令牌端点请求失败", "errorType", fmt.Sprintf("%T", err))
		return nil, newOidcError()
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	return p.doJSON(request)
}

func (p *OIDCProvider) doJSON(request *http.Request) (any, error) {
	response, err := p.client.Do(request)
	if err != nil {
		p.logFailure("OIDC 身份提供方请求失败", "errorType", fmt.Sprintf("%T", err))
		return nil, newOidcError()
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		p.logFailure("OIDC 身份提供方返回非成功状态", "status", response.StatusCode)
		return nil, newOidcError()
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxOIDCProviderBodyBytes+1))
	if err != nil {
		p.logFailure("OIDC 身份提供方响应读取失败", "errorType", fmt.Sprintf("%T", err))
		return nil, newOidcError()
	}
	if len(body) > maxOIDCProviderBodyBytes {
		p.logFailure("OIDC 身份提供方响应超出大小限制")
		return nil, newOidcError()
	}
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	decoder.UseNumber()
	var payload any
	if err := decoder.Decode(&payload); err != nil {
		p.logFailure("OIDC 身份提供方返回了非 JSON 响应")
		return nil, newOidcError()
	}
	return payload, nil
}

func (p *OIDCProvider) Discovery(ctx context.Context) (map[string]any, error) {
	if p == nil {
		return nil, newOidcError()
	}
	if err := p.ensureProviderConfigured(); err != nil {
		return nil, err
	}
	issuer := p.cfg.Issuer
	cacheKey := "discovery|" + issuer
	if cached, ok := p.cached(cacheKey); ok {
		if discovery, valid := cached.(map[string]any); valid {
			return discovery, nil
		}
	}
	document, err := p.getJSON(ctx, discoveryURL(issuer))
	if err != nil {
		return nil, err
	}
	discovery, err := validateDiscovery(document, issuer)
	if err != nil {
		return nil, err
	}
	p.cache(cacheKey, discovery)
	return discovery, nil
}

func (p *OIDCProvider) GetJWKS(ctx context.Context, discovery map[string]any, force bool) (any, error) {
	if p == nil {
		return nil, newOidcError()
	}
	issuer, _ := discovery["issuer"].(string)
	jwksURI, _ := discovery["jwks_uri"].(string)
	cacheKey := "jwks|" + issuer + "|" + jwksURI
	if !force {
		if cached, ok := p.cached(cacheKey); ok {
			return cached, nil
		}
	}
	jwks, err := p.getJSON(ctx, jwksURI)
	if err != nil {
		return nil, err
	}
	if !validJWKSStructure(jwks) {
		p.logFailure("OIDC JWKS 响应结构非法")
		return nil, newOidcError()
	}
	p.cache(cacheKey, jwks)
	return jwks, nil
}

func validJWKSStructure(jwks any) bool {
	typed, ok := jwks.(map[string]any)
	if !ok {
		return false
	}
	keys, ok := typed["keys"].([]any)
	if !ok || len(keys) == 0 {
		return false
	}
	for _, rawKey := range keys {
		if _, isObject := rawKey.(map[string]any); !isObject {
			return false
		}
	}
	return true
}

func (p *OIDCProvider) RedeemAuthorizationCode(
	ctx context.Context,
	discovery map[string]any,
	code string,
	record OIDCFlowRecord,
) (map[string]any, error) {
	if p == nil {
		return nil, newOidcError()
	}
	requestURL, form, headers, err := tokenRequest(
		discovery,
		p.cfg.ClientID,
		p.cfg.ClientSecret,
		p.cfg.RedirectURI,
		code,
		record.CodeVerifier,
	)
	if err != nil {
		return nil, err
	}
	payload, err := p.postForm(ctx, requestURL, form, headers)
	if err != nil {
		return nil, err
	}
	idToken, err := idTokenFromResponse(payload)
	if err != nil {
		return nil, err
	}
	jwks, err := p.GetJWKS(ctx, discovery, false)
	if err != nil {
		return nil, err
	}
	claims, err := verifyIDToken(idToken, jwks, discovery, p.cfg.ClientID, record.Nonce)
	if err == nil {
		return claims, nil
	}
	var unknown *UnknownSigningKey
	if !errors.As(err, &unknown) {
		return nil, err
	}
	jwks, err = p.GetJWKS(ctx, discovery, true)
	if err != nil {
		return nil, err
	}
	claims, retryErr := verifyIDToken(idToken, jwks, discovery, p.cfg.ClientID, record.Nonce)
	if retryErr == nil {
		return claims, nil
	}
	if errors.As(retryErr, &unknown) {
		return nil, newOidcError()
	}
	return nil, retryErr
}
