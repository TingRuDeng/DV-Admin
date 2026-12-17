package oauth

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
)

type OIDCConfig struct {
	Enabled              bool
	Production           bool
	Issuer               string
	ClientID             string
	ClientSecret         string
	RedirectURI          string
	Scopes               string
	AutoProvision        bool
	MatchExistingByEmail bool
	AllowedEmailDomains  []string
}

type OIDCAuthorizationResult struct {
	AuthorizationURL string `json:"authorizationUrl"`
	State            string `json:"state"`
	FlowSecret       string `json:"flowSecret"`
}

type OIDCLoginCallback struct {
	AuthorizationCode string
	State             string
	FlowSecret        string
	Iss               string
}

type OIDCServiceOptions struct {
	Config          OIDCConfig
	Provider        *OIDCProvider
	StateStore      OIDCStateStore
	Accounts        OIDCAccountRepository
	Tokens          *auth.TokenManager
	AuthStore       auth.StateStore
	Limiter         auth.LoginLimiter
	TrustedProxyIPs string
	Now             func() time.Time
	Logger          *slog.Logger
}

type OIDCService struct {
	cfg             OIDCConfig
	provider        *OIDCProvider
	stateStore      OIDCStateStore
	accounts        *OIDCAccountService
	tokens          *auth.TokenManager
	authStore       auth.StateStore
	limiter         auth.LoginLimiter
	trustedProxyIPs string
	now             func() time.Time
}

func NewOIDCService(options OIDCServiceOptions) *OIDCService {
	nowFunc := options.Now
	if nowFunc == nil {
		nowFunc = time.Now
	}
	provider := options.Provider
	if provider == nil {
		provider = NewOIDCProvider(options.Config, OIDCProviderOptions{
			Now:    nowFunc,
			Logger: options.Logger,
		})
	}
	accounts := NewOIDCAccountService(options.Accounts, options.Config)
	if options.Now != nil {
		accounts.now = options.Now
	}
	return &OIDCService{
		cfg:             options.Config,
		provider:        provider,
		stateStore:      options.StateStore,
		accounts:        accounts,
		tokens:          options.Tokens,
		authStore:       options.AuthStore,
		limiter:         options.Limiter,
		trustedProxyIPs: options.TrustedProxyIPs,
		now:             nowFunc,
	}
}

func (s *OIDCService) Enabled() bool {
	return s != nil && s.cfg.Enabled
}

// Begin 检查单点登录开关与共享 IP 限速桶；关闭时不计入限速桶。
func (s *OIDCService) Begin(ctx context.Context, input CaptchaInput) error {
	if s == nil || !s.cfg.Enabled {
		return httpapi.NewAPIError(401, httpapi.CodeError, MessageDisabled)
	}
	if s.limiter == nil {
		return httpapi.NewAPIError(503, httpapi.CodeServiceUnavailable, messageLoginThrottleUnavailable)
	}
	clientIP := auth.TrustedClientIP(input.PeerIP, input.ForwardedFor, s.trustedProxyIPs)
	retry, err := s.limiter.EnforceIPLimit(ctx, clientIP)
	if err != nil {
		return httpapi.NewAPIError(503, httpapi.CodeServiceUnavailable, messageLoginThrottleUnavailable)
	}
	if retry > 0 {
		return rateLimitError(retry)
	}
	return nil
}

func (s *OIDCService) Authorize(ctx context.Context, input CaptchaInput) (OIDCAuthorizationResult, error) {
	if err := s.Begin(ctx, input); err != nil {
		return OIDCAuthorizationResult{}, err
	}
	discovery, err := s.provider.Discovery(ctx)
	if err != nil {
		return OIDCAuthorizationResult{}, mapOIDCError(err)
	}
	flow, err := startFlow()
	if err != nil {
		return OIDCAuthorizationResult{}, internalError(err)
	}
	if s.stateStore == nil {
		return OIDCAuthorizationResult{}, oidcStateUnavailableError()
	}
	if err := s.stateStore.Save(ctx, flow.State, flow.Record); err != nil {
		return OIDCAuthorizationResult{}, oidcStateUnavailableError()
	}
	authorizationURLValue, err := authorizationURL(
		discovery,
		s.cfg.ClientID,
		s.cfg.RedirectURI,
		s.cfg.Scopes,
		flow.State,
		flow.Nonce,
		flow.CodeVerifier,
	)
	if err != nil {
		return OIDCAuthorizationResult{}, mapOIDCError(err)
	}
	return OIDCAuthorizationResult{
		AuthorizationURL: authorizationURLValue,
		State:            flow.State,
		FlowSecret:       flow.FlowSecret,
	}, nil
}

func (s *OIDCService) CompleteLogin(
	ctx context.Context,
	callback OIDCLoginCallback,
) (LoginResult, error) {
	if s == nil || !s.cfg.Enabled {
		return LoginResult{}, httpapi.NewAPIError(401, httpapi.CodeError, MessageDisabled)
	}
	sessionStartedAt := s.now().UTC()
	if s.stateStore == nil {
		return LoginResult{}, oidcStateUnavailableError()
	}
	raw, exists, err := s.stateStore.Pop(ctx, callback.State)
	if err != nil {
		return LoginResult{}, oidcStateUnavailableError()
	}
	if !exists {
		raw = ""
	}
	record, err := readFlowRecord(raw, callback.FlowSecret)
	if err != nil {
		return LoginResult{}, mapOIDCError(err)
	}
	discovery, err := s.provider.Discovery(ctx)
	if err != nil {
		return LoginResult{}, mapOIDCError(err)
	}
	if err := checkResponseIssuer(discovery, callback.Iss); err != nil {
		return LoginResult{}, mapOIDCError(err)
	}
	claims, err := s.provider.RedeemAuthorizationCode(ctx, discovery, callback.AuthorizationCode, record)
	if err != nil {
		return LoginResult{}, mapOIDCError(err)
	}
	if s.accounts == nil || s.accounts.repo == nil {
		return LoginResult{}, internalError(errors.New("oidc account repository missing"))
	}
	profile := profileFromClaims(claims)
	issuer, _ := discovery["issuer"].(string)
	user, err := s.accounts.Resolve(ctx, profile, issuer)
	if err != nil {
		return LoginResult{}, mapOIDCError(err)
	}
	if err := s.accounts.RecordLogin(ctx, user, issuer, profile.Subject); err != nil {
		return LoginResult{}, internalError(err)
	}
	sessionStartedAt, err = ensureSessionAfterRevocation(ctx, s.authStore, int64(user.ID), sessionStartedAt)
	if err != nil {
		return LoginResult{}, err
	}
	if s.tokens == nil {
		return LoginResult{}, internalError(errors.New("token manager missing"))
	}
	pair, err := s.tokens.IssuePair(int64(user.ID), user.Username, user.Name, sessionStartedAt)
	if err != nil {
		return LoginResult{}, internalError(err)
	}
	return loginResultFromPair(pair), nil
}

// EndSessionURL 返回 IdP 退出地址；未启用、无 end_session_endpoint 或 discovery 异常均返回 nil。
func (s *OIDCService) EndSessionURL(ctx context.Context) *string {
	if s == nil || !s.cfg.Enabled || s.provider == nil {
		return nil
	}
	discovery, err := s.provider.Discovery(ctx)
	if err != nil {
		return nil
	}
	base := s.cfg.RedirectURI
	if index := strings.LastIndex(base, "/oidc/"); index >= 0 {
		base = base[:index]
	}
	postLogoutRedirectURI := base + "/dashboard"
	return endSessionURL(discovery, postLogoutRedirectURI)
}

func mapOIDCError(err error) error {
	if err == nil {
		return nil
	}
	var apiError *httpapi.APIError
	if errors.As(err, &apiError) {
		return apiError
	}
	var unknown *UnknownSigningKey
	if errors.As(err, &unknown) {
		return httpapi.NewAPIError(401, httpapi.CodeError, unknown.Message)
	}
	var policyError *OidcError
	if errors.As(err, &policyError) {
		return httpapi.NewAPIError(401, httpapi.CodeError, policyError.Message)
	}
	return internalError(err)
}

func oidcStateUnavailableError() error {
	return httpapi.NewAPIError(503, httpapi.CodeServiceUnavailable, MessageStateUnavailable)
}
