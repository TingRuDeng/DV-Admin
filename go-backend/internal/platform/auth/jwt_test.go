package auth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestTokenManagerIssueAndParseClaims(t *testing.T) {
	secret := "go-test-secret-key-0123456789-ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	manager := NewTokenManager(secret, "dvadmin", 30*time.Minute, 7*24*time.Hour)
	sessionStart := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	pair, err := manager.IssuePair(42, "admin", "超级管理员", sessionStart)
	if err != nil {
		t.Fatalf("IssuePair() error = %v", err)
	}
	if pair.ExpiresIn != 1800 || pair.RefreshExpiresIn != 604800 {
		t.Fatalf("unexpected TTLs: %#v", pair)
	}
	accessClaims := decodeMapClaims(t, pair.AccessToken)
	assertCommonClaims(t, accessClaims, "42", "access", "dvadmin", sessionStart.Unix())
	if accessClaims["username"] != "admin" || accessClaims["name"] != "超级管理员" {
		t.Fatalf("access claims missing user fields: %#v", accessClaims)
	}
	refreshClaims := decodeMapClaims(t, pair.RefreshToken)
	assertCommonClaims(t, refreshClaims, "42", "refresh", "dvadmin", sessionStart.Unix())
	if _, exists := refreshClaims["username"]; exists {
		t.Fatal("refresh token should not include username")
	}
	if accessClaims["jti"] == refreshClaims["jti"] || accessClaims["jti"] == "" {
		t.Fatalf("jti must be unique and non-empty: %#v %#v", accessClaims["jti"], refreshClaims["jti"])
	}

	parsedAccess, err := manager.ParseAccess(pair.AccessToken)
	if err != nil {
		t.Fatalf("ParseAccess() error = %v", err)
	}
	if parsedAccess.Subject != 42 || parsedAccess.Username != "admin" || parsedAccess.Name != "超级管理员" {
		t.Fatalf("unexpected parsed access: %#v", parsedAccess)
	}
	if parsedAccess.SessionStart.Unix() != sessionStart.Unix() {
		t.Fatalf("session start = %v, want %v", parsedAccess.SessionStart, sessionStart)
	}
	parsedRefresh, err := manager.ParseRefresh(pair.RefreshToken)
	if err != nil {
		t.Fatalf("ParseRefresh() error = %v", err)
	}
	if parsedRefresh.Subject != 42 || parsedRefresh.Type != TokenTypeRefresh {
		t.Fatalf("unexpected parsed refresh: %#v", parsedRefresh)
	}
	if _, err := manager.ParseRefresh(pair.AccessToken); !errors.Is(err, ErrWrongTokenType) {
		t.Fatalf("access token as refresh error = %v", err)
	}
	if _, err := manager.ParseAccess(pair.RefreshToken); !errors.Is(err, ErrWrongTokenType) {
		t.Fatalf("refresh token as access error = %v", err)
	}
}

func TestTokenManagerRejectsInvalidTokens(t *testing.T) {
	secret := "go-test-secret-key-0123456789-ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	manager := NewTokenManager(secret, "dvadmin", 30*time.Minute, time.Hour)
	pair, err := manager.IssuePair(1, "admin", "管理员", time.Now())
	if err != nil {
		t.Fatalf("IssuePair() error = %v", err)
	}
	if _, err := manager.ParseAccess(pair.AccessToken + "x"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("tampered token error = %v", err)
	}
	other := NewTokenManager("other-secret-key-0123456789-ABCDEFGHIJKLMNOPQRSTUVWXYZ", "dvadmin", time.Hour, time.Hour)
	if _, err := other.ParseAccess(pair.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("wrong secret error = %v", err)
	}
	wrongIssuer := NewTokenManager(secret, "other-issuer", time.Hour, time.Hour)
	if _, err := wrongIssuer.ParseAccess(pair.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("wrong issuer error = %v", err)
	}
	expired := NewTokenManager(secret, "dvadmin", -time.Minute, -time.Minute)
	expiredPair, err := expired.IssuePair(1, "admin", "", time.Now())
	if err != nil {
		t.Fatalf("expired IssuePair() error = %v", err)
	}
	if _, err := manager.ParseAccess(expiredPair.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expired token error = %v", err)
	}

	unsigned := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"iss":  "dvadmin",
		"sub":  "1",
		"type": "access",
		"iat":  time.Now().Unix(),
		"exp":  time.Now().Add(time.Hour).Unix(),
		"jti":  "x",
	})
	unsignedText, err := unsigned.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("sign none token error = %v", err)
	}
	if _, err := manager.ParseAccess(unsignedText); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("alg none token error = %v", err)
	}
	for _, missing := range []string{"jti", "sub", "iat", "exp", "type"} {
		claims := jwt.MapClaims{
			"iss":         "dvadmin",
			"sub":         "1",
			"type":        "access",
			"iat":         time.Now().Unix(),
			"exp":         time.Now().Add(time.Hour).Unix(),
			"jti":         "x",
			"session_iat": time.Now().Unix(),
		}
		delete(claims, missing)
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
		if err != nil {
			t.Fatalf("sign missing %s token error = %v", missing, err)
		}
		if _, err := manager.ParseAccess(token); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("token missing %s error = %v", missing, err)
		}
	}
	fallbackClaims := jwt.MapClaims{
		"iss":  "dvadmin",
		"sub":  "1",
		"type": "access",
		"iat":  time.Now().Unix(),
		"exp":  time.Now().Add(time.Hour).Unix(),
		"jti":  "fallback",
	}
	fallbackToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, fallbackClaims).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign fallback token error = %v", err)
	}
	fallbackParsed, err := manager.ParseAccess(fallbackToken)
	if err != nil || fallbackParsed.SessionStart.IsZero() {
		t.Fatalf("iat fallback for session_iat failed: %#v, %v", fallbackParsed, err)
	}
	if _, err := manager.ParseAccess(""); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("empty token error = %v", err)
	}
}

func TestTokenManagerRefreshUniqueWithinSameSecond(t *testing.T) {
	manager := NewTokenManager("go-test-secret-key-0123456789-ABCDEFGHIJKLMNOPQRSTUVWXYZ", "dvadmin", time.Hour, time.Hour)
	fixed := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	manager.now = func() time.Time { return fixed }
	first, err := manager.IssuePair(1, "admin", "", fixed)
	if err != nil {
		t.Fatalf("first IssuePair error = %v", err)
	}
	second, err := manager.IssuePair(1, "admin", "", fixed)
	if err != nil {
		t.Fatalf("second IssuePair error = %v", err)
	}
	if first.AccessToken == second.AccessToken || first.RefreshToken == second.RefreshToken {
		t.Fatal("tokens issued in same second must remain unique via jti")
	}
}

func decodeMapClaims(t *testing.T, token string) map[string]any {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("malformed JWT: %s", token)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	claims := map[string]any{}
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	return claims
}

func assertCommonClaims(t *testing.T, claims map[string]any, subject, tokenType, issuer string, sessionUnix int64) {
	t.Helper()
	if claims["iss"] != issuer || claims["sub"] != subject || claims["type"] != tokenType {
		t.Fatalf("unexpected base claims: %#v", claims)
	}
	for _, key := range []string{"iat", "exp", "jti", "session_iat"} {
		if _, exists := claims[key]; !exists {
			t.Fatalf("missing claim %s: %#v", key, claims)
		}
	}
	if int64(claims["session_iat"].(float64)) != sessionUnix {
		t.Fatalf("session_iat = %v, want %d", claims["session_iat"], sessionUnix)
	}
}
