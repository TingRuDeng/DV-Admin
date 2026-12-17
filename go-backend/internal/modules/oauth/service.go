package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
)

const (
	messageLoginFailed              = "用户名或密码错误"
	messageUserDisabled             = "用户已被禁用"
	messageAccessTokenMissing       = "未提供认证令牌"
	messageAccessTokenInvalid       = "无效的访问令牌"
	messageAccessTokenRevoked       = "令牌已被撤销"
	messageRefreshTokenInvalid      = "无效的刷新令牌"
	messageRefreshTokenTypeInvalid  = "无效的令牌类型"
	messageRefreshTokenUsed         = "刷新令牌已失效"
	messageUserNotFound             = "用户不存在"
	messageStateStoreUnavailable    = "认证状态存储暂不可用，请稍后重试"
	messageLoginThrottleUnavailable = "登录保护暂不可用，请稍后重试"
	messageLogoutRevokeIncomplete   = "退出的服务端令牌撤销尚未完成，请稍后重试"
	messageRateLimited              = "请求过于频繁，请稍后重试"
)

var mobileLoginPattern = regexp.MustCompile(`^1[3-9][0-9]{9}$`)

type Options struct {
	TrustedProxyIPs string
	AccessCache     *auth.AccessCache
	CaptchaEnabled  bool
	CaptchaStore    CaptchaStore
}

type Service struct {
	repository      Repository
	tokens          *auth.TokenManager
	store           auth.StateStore
	limiter         auth.LoginLimiter
	accessCache     *auth.AccessCache
	trustedProxyIPs string
	captchaEnabled  bool
	captchaStore    CaptchaStore
	now             func() time.Time
}

func NewService(
	repository Repository,
	tokens *auth.TokenManager,
	store auth.StateStore,
	limiter auth.LoginLimiter,
	options Options,
) *Service {
	return &Service{
		repository:      repository,
		tokens:          tokens,
		store:           store,
		limiter:         limiter,
		accessCache:     options.AccessCache,
		trustedProxyIPs: options.TrustedProxyIPs,
		captchaEnabled:  options.CaptchaEnabled,
		captchaStore:    options.CaptchaStore,
		now:             time.Now,
	}
}

type LoginInput struct {
	Username     string
	Password     string
	CaptchaKey   string
	CaptchaCode  string
	PeerIP       string
	ForwardedFor string
}

func (s *Service) Login(ctx context.Context, input LoginInput) (LoginResult, error) {
	sessionStartedAt := s.now().UTC()
	clientIP := auth.TrustedClientIP(input.PeerIP, input.ForwardedFor, s.trustedProxyIPs)
	if retry, err := s.enforceLimit(ctx, "check", input.Username, clientIP); err != nil {
		return LoginResult{}, err
	} else if retry > 0 {
		return LoginResult{}, rateLimitError(retry)
	}
	if err := s.checkLoginCaptcha(ctx, input, clientIP); err != nil {
		return LoginResult{}, err
	}
	user, err := s.findLoginUser(ctx, input.Username)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return LoginResult{}, internalError(err)
	}
	if errors.Is(err, ErrNotFound) || !auth.VerifyPassword(input.Password, user.Password) {
		if retry, limitErr := s.enforceLimit(ctx, "failure", input.Username, clientIP); limitErr != nil {
			return LoginResult{}, limitErr
		} else if retry > 0 {
			return LoginResult{}, rateLimitError(retry)
		}
		return LoginResult{}, httpapi.NewAPIError(401, httpapi.CodeError, messageLoginFailed)
	}
	if user.IsActive == 0 {
		if retry, limitErr := s.enforceLimit(ctx, "failure", input.Username, clientIP); limitErr != nil {
			return LoginResult{}, limitErr
		} else if retry > 0 {
			return LoginResult{}, rateLimitError(retry)
		}
		return LoginResult{}, httpapi.NewAPIError(401, httpapi.CodeError, messageUserDisabled)
	}
	if retry, limitErr := s.enforceLimit(ctx, "success", input.Username, clientIP); limitErr != nil {
		return LoginResult{}, limitErr
	} else if retry > 0 {
		return LoginResult{}, rateLimitError(retry)
	}
	if err := s.repository.UpdateLastLogin(ctx, user.ID, s.now().UTC()); err != nil {
		return LoginResult{}, internalError(err)
	}
	sessionStartedAt, err = s.ensureSessionAfterRevocation(ctx, int64(user.ID), sessionStartedAt)
	if err != nil {
		return LoginResult{}, err
	}
	pair, err := s.tokens.IssuePair(int64(user.ID), user.Username, user.Name, sessionStartedAt)
	if err != nil {
		return LoginResult{}, internalError(err)
	}
	return loginResultFromPair(pair), nil
}

func (s *Service) checkLoginCaptcha(
	ctx context.Context,
	input LoginInput,
	clientIP string,
) error {
	keyProvided := input.CaptchaKey != ""
	codeProvided := input.CaptchaCode != ""
	if !s.captchaEnabled {
		if !keyProvided && !codeProvided {
			return nil
		}
		if !keyProvided || !codeProvided {
			return s.rejectInvalidCaptcha(ctx, input.Username, clientIP)
		}
		valid, err := s.verifyCaptcha(ctx, input.CaptchaKey, input.CaptchaCode)
		if err != nil {
			return err
		}
		if !valid {
			return s.rejectInvalidCaptcha(ctx, input.Username, clientIP)
		}
		return nil
	}
	if !keyProvided || !codeProvided {
		return s.rejectInvalidCaptcha(ctx, input.Username, clientIP)
	}
	valid, err := s.verifyCaptcha(ctx, input.CaptchaKey, input.CaptchaCode)
	if err != nil {
		return err
	}
	if !valid {
		return s.rejectInvalidCaptcha(ctx, input.Username, clientIP)
	}
	return nil
}

// ensureSessionAfterRevocation 保证重置密码后同一秒内重新登录的新会话晚于撤销时间点。
func (s *Service) ensureSessionAfterRevocation(
	ctx context.Context,
	userID int64,
	sessionStartedAt time.Time,
) (time.Time, error) {
	return ensureSessionAfterRevocation(ctx, s.store, userID, sessionStartedAt)
}

func ensureSessionAfterRevocation(
	ctx context.Context,
	store auth.StateStore,
	userID int64,
	sessionStartedAt time.Time,
) (time.Time, error) {
	if store == nil || userID <= 0 || userID > math.MaxInt32 {
		return sessionStartedAt, nil
	}
	candidate := sessionStartedAt
	for attempts := 0; attempts < 5; attempts++ {
		revoked, err := store.IsUserRevoked(ctx, int32(userID), candidate)
		if err != nil {
			return time.Time{}, storeUnavailableError()
		}
		if !revoked {
			return candidate, nil
		}
		candidate = candidate.UTC().Truncate(time.Second).Add(time.Second)
	}
	return candidate, nil
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (LoginResult, error) {
	if strings.TrimSpace(refreshToken) == "" {
		return LoginResult{}, refreshError(messageRefreshTokenInvalid)
	}
	parsed, err := s.tokens.ParseRefresh(refreshToken)
	if err != nil {
		if errors.Is(err, auth.ErrWrongTokenType) {
			return LoginResult{}, refreshError(messageRefreshTokenTypeInvalid)
		}
		if errors.Is(err, auth.ErrMissingSessionTime) {
			return LoginResult{}, refreshError("刷新令牌缺少签发时间")
		}
		return LoginResult{}, refreshError(messageRefreshTokenInvalid)
	}
	if parsed.Subject > math.MaxInt32 {
		return LoginResult{}, refreshError("无法获取用户信息")
	}
	user, err := s.repository.GetUserByID(ctx, int32(parsed.Subject))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return LoginResult{}, refreshError(messageUserNotFound)
		}
		return LoginResult{}, internalError(err)
	}
	if user.IsActive == 0 {
		return LoginResult{}, refreshError(messageUserDisabled)
	}
	revoked, err := s.store.IsUserRevoked(ctx, int32(parsed.Subject), parsed.SessionStart)
	if err != nil {
		return LoginResult{}, storeUnavailableError()
	}
	if revoked {
		return LoginResult{}, refreshError(messageAccessTokenRevoked)
	}
	consumed, err := s.store.ConsumeRefresh(ctx, parsed.JTI, parsed.ExpiresAt.Unix())
	if err != nil {
		return LoginResult{}, storeUnavailableError()
	}
	if !consumed {
		return LoginResult{}, refreshError(messageRefreshTokenUsed)
	}
	pair, err := s.tokens.IssuePair(int64(user.ID), user.Username, user.Name, parsed.SessionStart)
	if err != nil {
		return LoginResult{}, internalError(err)
	}
	return loginResultFromPair(pair), nil
}

func (s *Service) Logout(
	ctx context.Context,
	user User,
	accessToken auth.ParsedToken,
	refreshToken string,
) error {
	if err := s.store.RevokeAccess(ctx, accessToken.JTI, accessToken.ExpiresAt.Unix()); err != nil {
		return httpapi.NewAPIError(503, httpapi.CodeServiceUnavailable, messageLogoutRevokeIncomplete)
	}
	if strings.TrimSpace(refreshToken) == "" {
		return nil
	}
	parsed, err := s.tokens.ParseRefresh(refreshToken)
	if err != nil || parsed.Subject != int64(user.ID) {
		return nil
	}
	if _, err := s.store.ConsumeRefresh(ctx, parsed.JTI, parsed.ExpiresAt.Unix()); err != nil {
		return storeUnavailableError()
	}
	return nil
}

func (s *Service) Authenticate(
	ctx context.Context,
	authorizationHeader string,
) (User, auth.ParsedToken, error) {
	token, ok := extractBearerToken(authorizationHeader)
	if !ok {
		return User{}, auth.ParsedToken{}, httpapi.NewAPIError(
			401, httpapi.CodeAccessTokenInvalid, messageAccessTokenMissing,
		)
	}
	parsed, err := s.tokens.ParseAccess(token)
	if err != nil {
		if errors.Is(err, auth.ErrWrongTokenType) {
			return User{}, auth.ParsedToken{}, httpapi.NewAPIError(
				401, httpapi.CodeAccessTokenInvalid, "无效的令牌类型",
			)
		}
		return User{}, auth.ParsedToken{}, httpapi.NewAPIError(
			401, httpapi.CodeAccessTokenInvalid, messageAccessTokenInvalid,
		)
	}
	revoked, err := s.store.IsAccessRevoked(ctx, parsed.JTI)
	if err != nil {
		return User{}, auth.ParsedToken{}, storeUnavailableError()
	}
	if revoked {
		return User{}, auth.ParsedToken{}, httpapi.NewAPIError(
			401, httpapi.CodeAccessTokenInvalid, messageAccessTokenRevoked,
		)
	}
	if parsed.Subject > math.MaxInt32 {
		return User{}, auth.ParsedToken{}, httpapi.NewAPIError(
			401, httpapi.CodeAccessTokenInvalid, messageUserNotFound,
		)
	}
	userRevoked, err := s.store.IsUserRevoked(ctx, int32(parsed.Subject), parsed.SessionStart)
	if err != nil {
		return User{}, auth.ParsedToken{}, storeUnavailableError()
	}
	if userRevoked {
		return User{}, auth.ParsedToken{}, httpapi.NewAPIError(
			401, httpapi.CodeAccessTokenInvalid, messageAccessTokenRevoked,
		)
	}
	user, err := s.repository.GetUserByID(ctx, int32(parsed.Subject))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return User{}, auth.ParsedToken{}, httpapi.NewAPIError(
				401, httpapi.CodeAccessTokenInvalid, messageUserNotFound,
			)
		}
		return User{}, auth.ParsedToken{}, internalError(err)
	}
	if user.IsActive == 0 {
		return User{}, auth.ParsedToken{}, httpapi.NewAPIError(
			401, httpapi.CodeAccessTokenInvalid, messageUserDisabled,
		)
	}
	return user, parsed, nil
}

func (s *Service) UserInfo(ctx context.Context, user User) (UserInfo, error) {
	deptName := ""
	if user.DeptID != nil && *user.DeptID != 0 {
		name, err := s.repository.GetDepartmentName(ctx, *user.DeptID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return UserInfo{}, internalError(err)
		}
		if err == nil {
			deptName = name
		}
	}
	rolesList, err := s.repository.ListUserRoles(ctx, user.ID)
	if err != nil {
		return UserInfo{}, internalError(err)
	}
	activeRoleNames := make([]string, 0, len(rolesList))
	roleCodes := make([]string, 0, len(rolesList))
	for _, role := range rolesList {
		if role.Status != 1 {
			continue
		}
		activeRoleNames = append(activeRoleNames, role.Name)
		rawCode := role.Name
		if role.Code != nil && *role.Code != "" {
			rawCode = *role.Code
		}
		code := strings.TrimSpace(rawCode)
		if code == "" || strings.EqualFold(code, "ROOT") || containsString(roleCodes, code) {
			continue
		}
		roleCodes = append(roleCodes, code)
	}
	if user.IsSuperuser && !containsString(roleCodes, "ROOT") {
		roleCodes = append(roleCodes, "ROOT")
	}
	permissions := make([]string, 0)
	if !user.IsSuperuser {
		permissions, err = s.userPermissionCodes(ctx, user.ID)
		if err != nil {
			return UserInfo{}, internalError(err)
		}
		if permissions == nil {
			permissions = make([]string, 0)
		}
	}
	email := ""
	if user.Email != nil {
		email = *user.Email
	}
	mobile := ""
	if user.Mobile != nil {
		mobile = *user.Mobile
	}
	avatar := user.Avatar
	if avatar != "" && !strings.HasPrefix(avatar, "http") && !strings.HasPrefix(avatar, "/media") {
		if strings.Contains(avatar, "/") {
			avatar = "/media/" + avatar
		} else {
			avatar = "/media/avatar/" + avatar
		}
	}
	return UserInfo{
		ID:        user.ID,
		Username:  user.Username,
		Name:      user.Name,
		Email:     email,
		Mobile:    mobile,
		Avatar:    avatar,
		Gender:    user.Gender,
		IsActive:  user.IsActive,
		DeptID:    user.DeptID,
		DeptName:  deptName,
		RoleNames: strings.Join(activeRoleNames, "、"),
		Roles:     roleCodes,
		Perms:     permissions,
		CreatedAt: user.CreatedAt,
		UpdatedAt: user.UpdatedAt,
	}, nil
}

func (s *Service) UserRoutes(ctx context.Context, user User) ([]RouteVO, error) {
	records, err := s.userMenuPermissions(ctx, user.ID)
	if err != nil {
		return nil, internalError(err)
	}
	return AdaptRoutes(BuildRouteTree(records)), nil
}

func (s *Service) userPermissionCodes(ctx context.Context, userID int32) ([]string, error) {
	loader := func(ctx context.Context) ([]string, error) {
		return s.repository.ListUserPermissionCodes(ctx, userID)
	}
	if s.accessCache == nil {
		return loader(ctx)
	}
	return s.accessCache.CachedPermissions(ctx, userID, loader)
}

func (s *Service) userMenuPermissions(ctx context.Context, userID int32) ([]PermissionRecord, error) {
	loader := func(ctx context.Context) ([]PermissionRecord, error) {
		return s.repository.ListUserMenuPermissions(ctx, userID)
	}
	if s.accessCache == nil {
		return loader(ctx)
	}
	raw, err := s.accessCache.CachedJSON(ctx, "menus", userID, func(ctx context.Context) ([]byte, error) {
		records, loadErr := loader(ctx)
		if loadErr != nil {
			return nil, loadErr
		}
		return json.Marshal(records)
	})
	if err != nil {
		return nil, err
	}
	records := make([]PermissionRecord, 0)
	if len(raw) == 0 || string(raw) == "null" {
		return records, nil
	}
	if err := json.Unmarshal(raw, &records); err != nil {
		return nil, err
	}
	return records, nil
}

func (s *Service) findLoginUser(ctx context.Context, username string) (User, error) {
	user, err := s.repository.GetUserByUsername(ctx, username)
	if err == nil {
		return user, nil
	}
	if !errors.Is(err, ErrNotFound) || !mobileLoginPattern.MatchString(username) {
		return User{}, err
	}
	return s.repository.GetUserByMobile(ctx, username)
}

func (s *Service) enforceLimit(ctx context.Context, action, username, clientIP string) (int, error) {
	if s.limiter == nil {
		return 0, httpapi.NewAPIError(503, httpapi.CodeServiceUnavailable, messageLoginThrottleUnavailable)
	}
	retry, err := s.limiter.Enforce(ctx, action, username, clientIP)
	if err != nil {
		return 0, httpapi.NewAPIError(503, httpapi.CodeServiceUnavailable, messageLoginThrottleUnavailable)
	}
	return retry, nil
}

func extractBearerToken(header string) (string, bool) {
	trimmed := strings.TrimSpace(header)
	if trimmed == "" {
		return "", false
	}
	fields := strings.Fields(trimmed)
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") || fields[1] == "" {
		return "", false
	}
	return fields[1], true
}

func loginResultFromPair(pair auth.TokenPair) LoginResult {
	return LoginResult{
		AccessToken:      pair.AccessToken,
		RefreshToken:     pair.RefreshToken,
		TokenType:        "bearer",
		ExpiresIn:        pair.ExpiresIn,
		RefreshExpiresIn: pair.RefreshExpiresIn,
	}
}

func rateLimitError(retryAfter int) error {
	if retryAfter < 1 {
		retryAfter = 1
	}
	return &httpapi.APIError{
		StatusCode: 429,
		Code:       httpapi.CodeRateLimit,
		Message:    messageRateLimited,
		RetryAfter: retryAfter,
	}
}

func refreshError(message string) error {
	return httpapi.NewAPIError(401, httpapi.CodeRefreshInvalid, message)
}

func storeUnavailableError() error {
	return httpapi.NewAPIError(503, httpapi.CodeServiceUnavailable, messageStateStoreUnavailable)
}

func internalError(err error) error {
	return fmt.Errorf("internal error: %w", err)
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
