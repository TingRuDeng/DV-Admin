package auth

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	TokenTypeAccess  = "access"
	TokenTypeRefresh = "refresh"
)

var (
	ErrInvalidToken       = errors.New("invalid token")
	ErrWrongTokenType     = errors.New("invalid token type")
	ErrMissingSessionTime = errors.New("missing session start time")
)

type TokenPair struct {
	AccessToken      string
	RefreshToken     string
	ExpiresIn        int64
	RefreshExpiresIn int64
}

type ParsedToken struct {
	Subject       int64
	JTI           string
	Type          string
	IssuedAt      time.Time
	ExpiresAt     time.Time
	SessionStart  time.Time
	Username      string
	Name          string
	HasSessionIAT bool
}

type TokenManager struct {
	secret     []byte
	issuer     string
	accessTTL  time.Duration
	refreshTTL time.Duration
	now        func() time.Time
}

func NewTokenManager(secret, issuer string, accessTTL, refreshTTL time.Duration) *TokenManager {
	return &TokenManager{
		secret:     []byte(secret),
		issuer:     issuer,
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		now:        time.Now,
	}
}

func (m *TokenManager) AccessTTL() time.Duration {
	return m.accessTTL
}

func (m *TokenManager) RefreshTTL() time.Duration {
	return m.refreshTTL
}

func (m *TokenManager) IssuePair(userID int64, username, name string, sessionStartedAt time.Time) (TokenPair, error) {
	now := m.now().UTC()
	if sessionStartedAt.IsZero() {
		sessionStartedAt = now
	}
	sessionSeconds := sessionStartedAt.UTC().Unix()
	accessJTI, err := newJTI()
	if err != nil {
		return TokenPair{}, err
	}
	refreshJTI, err := newJTI()
	if err != nil {
		return TokenPair{}, err
	}
	accessClaims := jwt.MapClaims{
		"iss":         m.issuer,
		"sub":         strconv.FormatInt(userID, 10),
		"type":        TokenTypeAccess,
		"iat":         now.Unix(),
		"exp":         now.Add(m.accessTTL).Unix(),
		"jti":         accessJTI,
		"session_iat": sessionSeconds,
		"username":    username,
		"name":        name,
	}
	refreshClaims := jwt.MapClaims{
		"iss":         m.issuer,
		"sub":         strconv.FormatInt(userID, 10),
		"type":        TokenTypeRefresh,
		"iat":         now.Unix(),
		"exp":         now.Add(m.refreshTTL).Unix(),
		"jti":         refreshJTI,
		"session_iat": sessionSeconds,
	}
	accessToken, err := m.sign(accessClaims)
	if err != nil {
		return TokenPair{}, err
	}
	refreshToken, err := m.sign(refreshClaims)
	if err != nil {
		return TokenPair{}, err
	}
	return TokenPair{
		AccessToken:      accessToken,
		RefreshToken:     refreshToken,
		ExpiresIn:        int64(m.accessTTL / time.Second),
		RefreshExpiresIn: int64(m.refreshTTL / time.Second),
	}, nil
}

func (m *TokenManager) ParseAccess(token string) (ParsedToken, error) {
	return m.parse(token, TokenTypeAccess)
}

func (m *TokenManager) ParseRefresh(token string) (ParsedToken, error) {
	return m.parse(token, TokenTypeRefresh)
}

func (m *TokenManager) sign(claims jwt.MapClaims) (string, error) {
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
	if err != nil {
		return "", fmt.Errorf("sign token: %w", err)
	}
	return signed, nil
}

func (m *TokenManager) parse(token, expectedType string) (ParsedToken, error) {
	if strings.TrimSpace(token) == "" || len(m.secret) == 0 {
		return ParsedToken{}, ErrInvalidToken
	}
	claims := jwt.MapClaims{}
	parsed, err := jwt.ParseWithClaims(
		token,
		claims,
		func(parsedToken *jwt.Token) (any, error) {
			if parsedToken.Method == nil || parsedToken.Method.Alg() != jwt.SigningMethodHS256.Alg() {
				return nil, ErrInvalidToken
			}
			return m.secret, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(m.issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !parsed.Valid {
		return ParsedToken{}, ErrInvalidToken
	}
	tokenType, ok := claims["type"].(string)
	if !ok || tokenType == "" {
		return ParsedToken{}, ErrInvalidToken
	}
	if tokenType != expectedType {
		return ParsedToken{}, ErrWrongTokenType
	}
	subjectText, ok := claims["sub"].(string)
	if !ok || subjectText == "" {
		return ParsedToken{}, ErrInvalidToken
	}
	subject, err := strconv.ParseInt(subjectText, 10, 64)
	if err != nil || subject <= 0 {
		return ParsedToken{}, ErrInvalidToken
	}
	jti, ok := claims["jti"].(string)
	if !ok || jti == "" {
		return ParsedToken{}, ErrInvalidToken
	}
	issuedAt, ok := numericDate(claims["iat"])
	if !ok {
		return ParsedToken{}, ErrInvalidToken
	}
	expiresAt, ok := numericDate(claims["exp"])
	if !ok {
		return ParsedToken{}, ErrInvalidToken
	}
	result := ParsedToken{
		Subject:   subject,
		JTI:       jti,
		Type:      tokenType,
		IssuedAt:  issuedAt,
		ExpiresAt: expiresAt,
		Username:  stringClaim(claims["username"]),
		Name:      stringClaim(claims["name"]),
	}
	if rawSession, exists := claims["session_iat"]; exists && rawSession != nil {
		sessionStart, valid := numericDate(rawSession)
		if !valid {
			return ParsedToken{}, ErrInvalidToken
		}
		result.SessionStart = sessionStart
		result.HasSessionIAT = true
		return result, nil
	}
	if fallback, ok := numericDate(claims["iat"]); ok {
		result.SessionStart = fallback
		return result, nil
	}
	return ParsedToken{}, ErrMissingSessionTime
}

func newJTI() (string, error) {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("generate token id: %w", err)
	}
	return hex.EncodeToString(buffer), nil
}

func numericDate(value any) (time.Time, bool) {
	switch typed := value.(type) {
	case json.Number:
		number, err := typed.Float64()
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) || number <= 0 {
			return time.Time{}, false
		}
		return timeFromUnixFloat(number), true
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) || typed <= 0 {
			return time.Time{}, false
		}
		return timeFromUnixFloat(typed), true
	case int64:
		if typed <= 0 {
			return time.Time{}, false
		}
		return time.Unix(typed, 0).UTC(), true
	case int:
		if typed <= 0 {
			return time.Time{}, false
		}
		return time.Unix(int64(typed), 0).UTC(), true
	default:
		return time.Time{}, false
	}
}

func timeFromUnixFloat(value float64) time.Time {
	seconds := math.Floor(value)
	nanoseconds := math.Round((value - seconds) * float64(time.Second))
	return time.Unix(int64(seconds), int64(nanoseconds)).UTC()
}

func stringClaim(value any) string {
	text, _ := value.(string)
	return text
}
