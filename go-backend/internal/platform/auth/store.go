package auth

import (
	"context"
	"errors"
	"time"
)

var ErrStoreUnavailable = errors.New("auth state store unavailable")

// StateStore 封装认证相关的 Redis 原子状态操作。生产路径只使用 Redis 实现。
type StateStore interface {
	IsAccessRevoked(ctx context.Context, jti string) (bool, error)
	RevokeAccess(ctx context.Context, jti string, expiresAt int64) error
	ConsumeRefresh(ctx context.Context, jti string, expiresAt int64) (bool, error)
	RevokeAllUserTokens(ctx context.Context, userID int32, revokedAt time.Time, ttl time.Duration) error
	IsUserRevoked(ctx context.Context, userID int32, sessionIAT time.Time) (bool, error)
}
