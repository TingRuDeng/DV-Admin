package oauth

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"golang.org/x/crypto/bcrypt"
)

const testOAuthSecret = "go-test-oauth-secret-key-0123456789-ABCDEFGHIJKLMNOPQRSTUVWXYZ"

type fakeRepository struct {
	mu          sync.RWMutex
	users       map[int32]User
	usernames   map[string]int32
	mobiles     map[string]int32
	deptNames   map[int32]string
	rolesByUser map[int32][]Role
	permsByUser map[int32][]string
	menusByUser map[int32][]PermissionRecord
	lastLogin   map[int32]time.Time
	err         error
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		users:       map[int32]User{},
		usernames:   map[string]int32{},
		mobiles:     map[string]int32{},
		deptNames:   map[int32]string{},
		rolesByUser: map[int32][]Role{},
		permsByUser: map[int32][]string{},
		menusByUser: map[int32][]PermissionRecord{},
		lastLogin:   map[int32]time.Time{},
	}
}

func (r *fakeRepository) addUser(user User) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.users[user.ID] = user
	r.usernames[user.Username] = user.ID
	if user.Mobile != nil && *user.Mobile != "" {
		r.mobiles[*user.Mobile] = user.ID
	}
}

func (r *fakeRepository) GetUserByUsername(_ context.Context, username string) (User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.err != nil {
		return User{}, r.err
	}
	id, ok := r.usernames[username]
	if !ok {
		return User{}, ErrNotFound
	}
	return r.users[id], nil
}

func (r *fakeRepository) GetUserByMobile(_ context.Context, mobile string) (User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.err != nil {
		return User{}, r.err
	}
	id, ok := r.mobiles[mobile]
	if !ok {
		return User{}, ErrNotFound
	}
	return r.users[id], nil
}

func (r *fakeRepository) GetUserByID(_ context.Context, id int32) (User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.err != nil {
		return User{}, r.err
	}
	user, ok := r.users[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return user, nil
}

func (r *fakeRepository) UpdateLastLogin(_ context.Context, id int32, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	r.lastLogin[id] = at
	return nil
}

func (r *fakeRepository) GetDepartmentName(_ context.Context, id int32) (string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.err != nil {
		return "", r.err
	}
	name, ok := r.deptNames[id]
	if !ok {
		return "", ErrNotFound
	}
	return name, nil
}

func (r *fakeRepository) ListUserRoles(_ context.Context, userID int32) ([]Role, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.err != nil {
		return nil, r.err
	}
	return append([]Role(nil), r.rolesByUser[userID]...), nil
}

func (r *fakeRepository) ListUserPermissionCodes(_ context.Context, userID int32) ([]string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.err != nil {
		return nil, r.err
	}
	return append([]string(nil), r.permsByUser[userID]...), nil
}

func (r *fakeRepository) ListUserMenuPermissions(_ context.Context, userID int32) ([]PermissionRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.err != nil {
		return nil, r.err
	}
	return append([]PermissionRecord(nil), r.menusByUser[userID]...), nil
}

type fakeStateStore struct {
	mu              sync.Mutex
	accessRevoked   map[string]bool
	refreshConsumed map[string]bool
	userRevokedAt   map[int32]time.Time
	err             error
	consumeErr      error
	revokeExpiries  map[string]int64
}

func newFakeStateStore() *fakeStateStore {
	return &fakeStateStore{
		accessRevoked:   map[string]bool{},
		refreshConsumed: map[string]bool{},
		userRevokedAt:   map[int32]time.Time{},
		revokeExpiries:  map[string]int64{},
	}
}

func (s *fakeStateStore) RevokeAllUserTokens(_ context.Context, userID int32, revokedAt time.Time, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	s.userRevokedAt[userID] = revokedAt.UTC()
	return nil
}

func (s *fakeStateStore) IsUserRevoked(_ context.Context, userID int32, sessionIAT time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return false, s.err
	}
	revokedAt, ok := s.userRevokedAt[userID]
	if !ok {
		return false, nil
	}
	return !sessionIAT.UTC().After(revokedAt), nil
}

func (s *fakeStateStore) IsAccessRevoked(_ context.Context, jti string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return false, s.err
	}
	return s.accessRevoked[jti], nil
}

func (s *fakeStateStore) RevokeAccess(_ context.Context, jti string, expiresAt int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	s.accessRevoked[jti] = true
	s.revokeExpiries[jti] = expiresAt
	return nil
}

func (s *fakeStateStore) ConsumeRefresh(_ context.Context, jti string, expiresAt int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.consumeErr != nil {
		return false, s.consumeErr
	}
	if s.err != nil {
		return false, s.err
	}
	if s.refreshConsumed[jti] {
		return false, nil
	}
	s.refreshConsumed[jti] = true
	return true, nil
}

type limitCall struct {
	action   string
	username string
	clientIP string
}

type fakeLimiter struct {
	mu            sync.Mutex
	calls         []limitCall
	retry         int
	err           error
	errByAction   map[string]error
	retryByAction map[string]int
}

func newFakeLimiter() *fakeLimiter {
	return &fakeLimiter{
		errByAction:   map[string]error{},
		retryByAction: map[string]int{},
	}
}

func (l *fakeLimiter) Enforce(_ context.Context, action, username, clientIP string) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, limitCall{action: action, username: username, clientIP: clientIP})
	if err := l.errByAction[action]; err != nil {
		return 0, err
	}
	if l.err != nil {
		return 0, l.err
	}
	if retry := l.retryByAction[action]; retry > 0 {
		return retry, nil
	}
	return l.retry, nil
}

func (l *fakeLimiter) EnforceIPLimit(_ context.Context, clientIP string) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, limitCall{action: "ip-check", clientIP: clientIP})
	if err := l.errByAction["ip-check"]; err != nil {
		return 0, err
	}
	if l.err != nil {
		return 0, l.err
	}
	if retry := l.retryByAction["ip-check"]; retry > 0 {
		return retry, nil
	}
	return l.retry, nil
}

func (l *fakeLimiter) lastCall() limitCall {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.calls) == 0 {
		return limitCall{}
	}
	return l.calls[len(l.calls)-1]
}

func testPasswordHash(t *testing.T, password string) string {
	t.Helper()
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt.GenerateFromPassword() error = %v", err)
	}
	return string(hashed)
}

func activeUser(t *testing.T, id int32, username string) User {
	t.Helper()
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return User{
		ID:          id,
		Username:    username,
		Password:    testPasswordHash(t, "123456"),
		Name:        "超级管理员",
		Avatar:      "avatar/default.png",
		Gender:      0,
		IsActive:    1,
		IsSuperuser: true,
		IsStaff:     true,
		CreatedAt:   created,
		UpdatedAt:   created.Add(time.Hour),
	}
}

func newTestService(repo Repository, store auth.StateStore, limiter auth.LoginLimiter) (*Service, *auth.TokenManager) {
	tokens := auth.NewTokenManager(testOAuthSecret, "dvadmin", 30*time.Minute, 7*24*time.Hour)
	service := NewService(repo, tokens, store, limiter, Options{TrustedProxyIPs: "10.0.0.0/8"})
	return service, tokens
}

func asAPIError(t *testing.T, err error) *httpapi.APIError {
	t.Helper()
	var apiError *httpapi.APIError
	if !errors.As(err, &apiError) {
		t.Fatalf("error %v is not *httpapi.APIError", err)
	}
	return apiError
}

func TestServiceLoginSuccessAndClientIP(t *testing.T) {
	repo := newFakeRepository()
	mobile := "13900139000"
	user := activeUser(t, 7, "admin")
	user.Mobile = &mobile
	user.DeptID = int32Ptr(1)
	repo.addUser(user)
	store := newFakeStateStore()
	limiter := newFakeLimiter()
	service, tokens := newTestService(repo, store, limiter)
	result, err := service.Login(context.Background(), LoginInput{
		Username:     "admin",
		Password:     "123456",
		PeerIP:       "10.0.0.3:5000",
		ForwardedFor: "203.0.113.9",
	})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if result.TokenType != "bearer" || result.ExpiresIn != 1800 || result.RefreshExpiresIn != 604800 {
		t.Fatalf("unexpected login result: %#v", result)
	}
	parsed, err := tokens.ParseAccess(result.AccessToken)
	if err != nil {
		t.Fatalf("ParseAccess() error = %v", err)
	}
	if parsed.Subject != 7 || parsed.Username != "admin" || parsed.Name != "超级管理员" {
		t.Fatalf("unexpected access claims: %#v", parsed)
	}
	if _, ok := repo.lastLogin[7]; !ok {
		t.Fatal("last_login was not updated")
	}
	if limiter.calls[0].action != "check" || limiter.calls[0].clientIP != "203.0.113.9" {
		t.Fatalf("unexpected limiter call: %#v", limiter.calls)
	}
	if limiter.lastCall().action != "success" {
		t.Fatalf("last limiter action = %#v", limiter.lastCall())
	}

	byMobile, err := service.Login(context.Background(), LoginInput{
		Username: "13900139000",
		Password: "123456",
		PeerIP:   "198.51.100.5",
	})
	if err != nil {
		t.Fatalf("mobile Login() error = %v", err)
	}
	if byMobile.AccessToken == "" {
		t.Fatal("mobile login should issue token")
	}
}

func TestServiceLoginFailuresRateLimitAndStorageFailure(t *testing.T) {
	repo := newFakeRepository()
	repo.addUser(activeUser(t, 1, "admin"))
	disabled := activeUser(t, 2, "disabled")
	disabled.IsActive = 0
	repo.addUser(disabled)
	store := newFakeStateStore()
	limiter := newFakeLimiter()
	service, _ := newTestService(repo, store, limiter)

	_, err := service.Login(context.Background(), LoginInput{Username: "admin", Password: "bad", PeerIP: "127.0.0.1"})
	apiErr := asAPIError(t, err)
	if apiErr.StatusCode != 401 || apiErr.Code != httpapi.CodeError {
		t.Fatalf("wrong password error = %#v", apiErr)
	}
	if apiErr.Code == httpapi.CodeAccessTokenInvalid {
		t.Fatal("login failure must not use access token invalid code")
	}
	if limiter.lastCall().action != "failure" {
		t.Fatalf("wrong password should record failure: %#v", limiter.calls)
	}
	_, err = service.Login(context.Background(), LoginInput{Username: "missing", Password: "bad", PeerIP: "127.0.0.1"})
	if apiErr := asAPIError(t, err); apiErr.StatusCode != 401 || apiErr.Code != httpapi.CodeError {
		t.Fatalf("missing user error = %#v", apiErr)
	}
	_, err = service.Login(context.Background(), LoginInput{Username: "disabled", Password: "123456", PeerIP: "127.0.0.1"})
	apiErr = asAPIError(t, err)
	if apiErr.StatusCode != 401 || apiErr.Code != httpapi.CodeError || apiErr.Message != messageUserDisabled {
		t.Fatalf("disabled user error = %#v", apiErr)
	}
	if limiter.lastCall().action != "failure" {
		t.Fatalf("disabled user should record failure: %#v", limiter.lastCall())
	}

	limitedLimiter := newFakeLimiter()
	limitedLimiter.retryByAction["check"] = 8
	limitedService, _ := newTestService(repo, newFakeStateStore(), limitedLimiter)
	_, err = limitedService.Login(context.Background(), LoginInput{Username: "admin", Password: "123456", PeerIP: "127.0.0.1"})
	apiErr = asAPIError(t, err)
	if apiErr.StatusCode != 429 || apiErr.Code != httpapi.CodeRateLimit || apiErr.RetryAfter != 8 {
		t.Fatalf("rate limit error = %#v", apiErr)
	}

	failureLimitedLimiter := newFakeLimiter()
	failureLimitedLimiter.retryByAction["failure"] = 3
	failureLimitedService, _ := newTestService(repo, newFakeStateStore(), failureLimitedLimiter)
	_, err = failureLimitedService.Login(context.Background(), LoginInput{Username: "admin", Password: "bad", PeerIP: "127.0.0.1"})
	apiErr = asAPIError(t, err)
	if apiErr.StatusCode != 429 || apiErr.Code != httpapi.CodeRateLimit || apiErr.RetryAfter != 3 {
		t.Fatalf("failure throttle error = %#v", apiErr)
	}

	storageLimiter := newFakeLimiter()
	storageLimiter.err = errors.New("redis down")
	storageService, _ := newTestService(repo, newFakeStateStore(), storageLimiter)
	_, err = storageService.Login(context.Background(), LoginInput{Username: "admin", Password: "123456", PeerIP: "127.0.0.1"})
	apiErr = asAPIError(t, err)
	if apiErr.StatusCode != 503 || apiErr.Code != httpapi.CodeServiceUnavailable {
		t.Fatalf("throttle storage failure = %#v", apiErr)
	}
}

func TestServiceRefreshRotationReplayAndConcurrency(t *testing.T) {
	repo := newFakeRepository()
	repo.addUser(activeUser(t, 1, "admin"))
	store := newFakeStateStore()
	service, tokens := newTestService(repo, store, newFakeLimiter())
	sessionStart := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	pair, err := tokens.IssuePair(1, "admin", "超级管理员", sessionStart)
	if err != nil {
		t.Fatalf("IssuePair() error = %v", err)
	}
	rotated, err := service.Refresh(context.Background(), pair.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if rotated.AccessToken == pair.AccessToken || rotated.RefreshToken == pair.RefreshToken {
		t.Fatal("refresh must rotate both tokens")
	}
	parsedRotated, err := tokens.ParseRefresh(rotated.RefreshToken)
	if err != nil {
		t.Fatalf("ParseRefresh(rotated) error = %v", err)
	}
	if parsedRotated.SessionStart.Unix() != sessionStart.Unix() {
		t.Fatalf("rotated session_iat = %v, want %v", parsedRotated.SessionStart, sessionStart)
	}
	_, err = service.Refresh(context.Background(), pair.RefreshToken)
	if apiErr := asAPIError(t, err); apiErr.StatusCode != 401 || apiErr.Code != httpapi.CodeRefreshInvalid {
		t.Fatalf("replay error = %#v", apiErr)
	}

	concurrentRepo := newFakeRepository()
	concurrentRepo.addUser(activeUser(t, 1, "admin"))
	concurrentStore := newFakeStateStore()
	concurrentService, concurrentTokens := newTestService(concurrentRepo, concurrentStore, newFakeLimiter())
	concurrentPair, err := concurrentTokens.IssuePair(1, "admin", "超级管理员", time.Now())
	if err != nil {
		t.Fatalf("concurrent IssuePair() error = %v", err)
	}
	const workers = 12
	var waitGroup sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	invalidCount := 0
	for range workers {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			_, refreshErr := concurrentService.Refresh(context.Background(), concurrentPair.RefreshToken)
			mu.Lock()
			defer mu.Unlock()
			if refreshErr == nil {
				successes++
				return
			}
			var apiError *httpapi.APIError
			if errors.As(refreshErr, &apiError) && apiError.StatusCode == 401 && apiError.Code == httpapi.CodeRefreshInvalid {
				invalidCount++
			}
		}()
	}
	waitGroup.Wait()
	if successes != 1 || invalidCount != workers-1 {
		t.Fatalf("concurrent refresh successes=%d invalid=%d", successes, invalidCount)
	}
}

func TestServiceRefreshErrorMatrix(t *testing.T) {
	repo := newFakeRepository()
	repo.addUser(activeUser(t, 1, "admin"))
	store := newFakeStateStore()
	service, tokens := newTestService(repo, store, newFakeLimiter())
	pair, _ := tokens.IssuePair(1, "admin", "超级管理员", time.Now())

	for _, token := range []string{"", "not-a-jwt", pair.AccessToken} {
		_, err := service.Refresh(context.Background(), token)
		if apiErr := asAPIError(t, err); apiErr.StatusCode != 401 || apiErr.Code != httpapi.CodeRefreshInvalid {
			t.Fatalf("invalid refresh token %q error = %#v", token, apiErr)
		}
	}
	missingUserService, missingUserTokens := newTestService(newFakeRepository(), newFakeStateStore(), newFakeLimiter())
	missingUserPair, _ := missingUserTokens.IssuePair(99, "ghost", "", time.Now())
	_, err := missingUserService.Refresh(context.Background(), missingUserPair.RefreshToken)
	if apiErr := asAPIError(t, err); apiErr.StatusCode != 401 || apiErr.Code != httpapi.CodeRefreshInvalid {
		t.Fatalf("missing user refresh error = %#v", apiErr)
	}
	disabledRepo := newFakeRepository()
	disabled := activeUser(t, 2, "disabled")
	disabled.IsActive = 0
	disabledRepo.addUser(disabled)
	disabledService, disabledTokens := newTestService(disabledRepo, newFakeStateStore(), newFakeLimiter())
	disabledPair, _ := disabledTokens.IssuePair(2, "disabled", "", time.Now())
	_, err = disabledService.Refresh(context.Background(), disabledPair.RefreshToken)
	if apiErr := asAPIError(t, err); apiErr.StatusCode != 401 || apiErr.Code != httpapi.CodeRefreshInvalid {
		t.Fatalf("disabled user refresh error = %#v", apiErr)
	}
	store.err = errors.New("redis down")
	_, err = service.Refresh(context.Background(), pair.RefreshToken)
	if apiErr := asAPIError(t, err); apiErr.StatusCode != 503 || apiErr.Code != httpapi.CodeServiceUnavailable {
		t.Fatalf("refresh storage failure = %#v", apiErr)
	}
}

func TestServiceAuthenticateAndLogoutRevocation(t *testing.T) {
	repo := newFakeRepository()
	repo.addUser(activeUser(t, 1, "admin"))
	store := newFakeStateStore()
	service, tokens := newTestService(repo, store, newFakeLimiter())
	pair, _ := tokens.IssuePair(1, "admin", "超级管理员", time.Now())
	accessToken, err := tokens.ParseAccess(pair.AccessToken)
	if err != nil {
		t.Fatalf("ParseAccess() error = %v", err)
	}
	user, parsed, err := service.Authenticate(context.Background(), "Bearer "+pair.AccessToken)
	if err != nil || user.ID != 1 || parsed.JTI != accessToken.JTI {
		t.Fatalf("Authenticate() = %#v %#v %v", user, parsed, err)
	}
	if _, _, err := service.Authenticate(context.Background(), ""); asAPIError(t, err).Code != httpapi.CodeAccessTokenInvalid {
		t.Fatalf("missing header error = %v", err)
	}
	if _, _, err := service.Authenticate(context.Background(), "Basic abc"); asAPIError(t, err).StatusCode != 401 {
		t.Fatalf("malformed scheme error = %v", err)
	}
	if _, _, err := service.Authenticate(context.Background(), "Bearer "+pair.RefreshToken); asAPIError(t, err).Code != httpapi.CodeAccessTokenInvalid {
		t.Fatalf("refresh token as access error = %v", err)
	}
	store.err = errors.New("redis down")
	if _, _, err := service.Authenticate(context.Background(), "Bearer "+pair.AccessToken); asAPIError(t, err).StatusCode != 503 {
		t.Fatalf("access store failure = %v", err)
	}
	store.err = nil

	if err := service.Logout(context.Background(), user, accessToken, pair.RefreshToken); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	if !store.accessRevoked[accessToken.JTI] {
		t.Fatal("logout should revoke access token jti")
	}
	refreshToken, parseErr := tokens.ParseRefresh(pair.RefreshToken)
	if parseErr != nil || !store.refreshConsumed[refreshToken.JTI] {
		t.Fatal("logout should consume refresh token")
	}
	if _, _, err := service.Authenticate(context.Background(), "Bearer "+pair.AccessToken); asAPIError(t, err).Message != messageAccessTokenRevoked {
		t.Fatalf("revoked access error = %v", err)
	}
	if _, err := service.Refresh(context.Background(), pair.RefreshToken); asAPIError(t, err).Code != httpapi.CodeRefreshInvalid {
		t.Fatalf("refresh after logout error = %v", err)
	}
}

func TestServiceLogoutIgnoresMalformedOrForeignRefreshToken(t *testing.T) {
	repo := newFakeRepository()
	repo.addUser(activeUser(t, 1, "admin"))
	repo.addUser(activeUser(t, 2, "visitor"))
	store := newFakeStateStore()
	service, tokens := newTestService(repo, store, newFakeLimiter())
	ownPair, _ := tokens.IssuePair(1, "admin", "", time.Now())
	ownAccess, _ := tokens.ParseAccess(ownPair.AccessToken)
	otherPair, _ := tokens.IssuePair(2, "visitor", "", time.Now())
	otherRefresh, _ := tokens.ParseRefresh(otherPair.RefreshToken)
	user, _ := repo.GetUserByID(context.Background(), 1)
	if err := service.Logout(context.Background(), user, ownAccess, "not-a-jwt"); err != nil {
		t.Fatalf("malformed refresh should be ignored: %v", err)
	}
	if store.refreshConsumed[otherRefresh.JTI] {
		t.Fatal("malformed token should not consume another jti")
	}
	secondAccess, _ := tokens.ParseAccess(ownPair.AccessToken)
	if err := service.Logout(context.Background(), user, secondAccess, otherPair.RefreshToken); err != nil {
		t.Fatalf("foreign refresh should be ignored: %v", err)
	}
	if store.refreshConsumed[otherRefresh.JTI] {
		t.Fatal("foreign refresh token must not be consumed")
	}
	storeErr := errors.New("redis down")
	store.err = storeErr
	if err := service.Logout(context.Background(), user, secondAccess, ""); asAPIError(t, err).StatusCode != 503 {
		t.Fatalf("logout revoke storage error = %v", err)
	}
}

func TestServiceUserInfoAndRoutes(t *testing.T) {
	repo := newFakeRepository()
	user := activeUser(t, 1, "admin")
	user.DeptID = int32Ptr(1)
	repo.addUser(user)
	repo.deptNames[1] = "总部"
	codeAdmin := "ADMIN"
	codeRoot := " root "
	codeSomething := "something"
	disabledCode := "DISABLED"
	repo.rolesByUser[1] = []Role{
		{ID: 1, Name: "管理员", Code: &codeAdmin, Status: 1, Sort: 1},
		{ID: 2, Name: "伪 ROOT", Code: &codeRoot, Status: 1, Sort: 2},
		{ID: 3, Name: "禁用角色", Code: &disabledCode, Status: 0, Sort: 3},
		{ID: 4, Name: "编辑", Code: &codeSomething, Status: 1, Sort: 4},
	}
	repo.permsByUser[1] = []string{"system:users:query"}
	service, _ := newTestService(repo, newFakeStateStore(), newFakeLimiter())
	info, err := service.UserInfo(context.Background(), user)
	if err != nil {
		t.Fatalf("UserInfo() error = %v", err)
	}
	if info.Username != "admin" || info.Name != "超级管理员" || info.Email != "" || info.Mobile != "" {
		t.Fatalf("unexpected info: %#v", info)
	}
	if info.Avatar != "/media/avatar/default.png" || info.DeptName != "总部" || info.DeptID == nil || *info.DeptID != 1 {
		t.Fatalf("unexpected dept/avatar info: %#v", info)
	}
	if info.RoleNames != "管理员、伪 ROOT、编辑" {
		t.Fatalf("roleNames = %q", info.RoleNames)
	}
	if len(info.Roles) != 3 || info.Roles[0] != "ADMIN" || info.Roles[1] != "something" || info.Roles[2] != "ROOT" {
		t.Fatalf("roles = %#v", info.Roles)
	}
	if len(info.Perms) != 0 {
		t.Fatalf("superuser perms should be empty: %#v", info.Perms)
	}

	normal := activeUser(t, 2, "visitor")
	normal.IsSuperuser = false
	normal.Email = stringPtr("visitor@example.com")
	normal.Mobile = stringPtr("13800138000")
	normal.Avatar = "https://cdn.example.com/avatar.png"
	repo.addUser(normal)
	editorCode := "EDITOR"
	repo.rolesByUser[2] = []Role{{ID: 5, Name: "编辑", Code: &editorCode, Status: 1, Sort: 1}}
	repo.permsByUser[2] = []string{"system:users:query"}
	normalInfo, err := service.UserInfo(context.Background(), normal)
	if err != nil {
		t.Fatalf("normal UserInfo() error = %v", err)
	}
	if normalInfo.Email != "visitor@example.com" || normalInfo.Mobile != "13800138000" ||
		normalInfo.Avatar != "https://cdn.example.com/avatar.png" {
		t.Fatalf("unexpected normal contact fields: %#v", normalInfo)
	}
	if len(normalInfo.Roles) != 1 || normalInfo.Roles[0] != "EDITOR" ||
		len(normalInfo.Perms) != 1 || normalInfo.Perms[0] != "system:users:query" {
		t.Fatalf("unexpected normal roles/perms: %#v", normalInfo)
	}
	superNoRole := activeUser(t, 3, "rootonly")
	repo.addUser(superNoRole)
	superInfo, err := service.UserInfo(context.Background(), superNoRole)
	if err != nil {
		t.Fatalf("super no role UserInfo() error = %v", err)
	}
	if len(superInfo.Roles) != 1 || superInfo.Roles[0] != "ROOT" || len(superInfo.Perms) != 0 {
		t.Fatalf("super no role info = %#v", superInfo)
	}

	routePath := "/system"
	component := "system/user/index"
	repo.menusByUser[1] = []PermissionRecord{{ID: 1, Name: "系统管理", Type: "CATALOG", RoutePath: &routePath, Component: &component, Sort: 1, Visible: 1}}
	routes, err := service.UserRoutes(context.Background(), user)
	if err != nil || len(routes) != 1 {
		t.Fatalf("UserRoutes() = %#v, %v", routes, err)
	}
	emptyRoutes, err := service.UserRoutes(context.Background(), normal)
	if err != nil || emptyRoutes == nil || len(emptyRoutes) != 0 {
		t.Fatalf("empty UserRoutes() = %#v, %v", emptyRoutes, err)
	}
}

func int32Ptr(value int32) *int32    { return &value }
func stringPtr(value string) *string { return &value }
