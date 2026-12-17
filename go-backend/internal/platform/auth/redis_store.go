package auth

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	AccessRevokedKeyPrefix      = "dvadmin:access:revoked:"
	RefreshConsumedKeyPrefix    = "dvadmin:refresh:consumed:"
	UserRevokedBeforeKeyPrefix  = "dvadmin:user:revoked_before:"
	minUserRevocationTTLSeconds = 1
)

type RedisStore struct {
	client *redis.Client
	now    func() time.Time
}

func NewRedisStore(client *redis.Client) *RedisStore {
	return &RedisStore{client: client, now: time.Now}
}

func AccessRevokedKey(jti string) string {
	return AccessRevokedKeyPrefix + jti
}

func RefreshConsumedKey(jti string) string {
	return RefreshConsumedKeyPrefix + jti
}

func UserRevokedBeforeKey(userID int32) string {
	return UserRevokedBeforeKeyPrefix + strconv.FormatInt(int64(userID), 10)
}

func (s *RedisStore) IsAccessRevoked(ctx context.Context, jti string) (bool, error) {
	if s == nil || s.client == nil || jti == "" {
		return false, ErrStoreUnavailable
	}
	exists, err := s.client.Exists(ctx, AccessRevokedKey(jti)).Result()
	if err != nil {
		return false, fmt.Errorf("%w: %v", ErrStoreUnavailable, err)
	}
	return exists > 0, nil
}

func (s *RedisStore) RevokeAccess(ctx context.Context, jti string, expiresAt int64) error {
	if s == nil || s.client == nil || jti == "" {
		return ErrStoreUnavailable
	}
	now := s.now().Unix()
	if expiresAt <= now {
		return nil
	}
	if err := s.client.Do(ctx, "SET", AccessRevokedKey(jti), 1, "EXAT", expiresAt).Err(); err != nil {
		return fmt.Errorf("%w: %v", ErrStoreUnavailable, err)
	}
	return nil
}

func (s *RedisStore) ConsumeRefresh(ctx context.Context, jti string, expiresAt int64) (bool, error) {
	if s == nil || s.client == nil || jti == "" {
		return false, ErrStoreUnavailable
	}
	if expiresAt <= s.now().Unix() {
		return false, nil
	}
	result, err := s.client.Do(
		ctx,
		"SET",
		RefreshConsumedKey(jti),
		1,
		"NX",
		"EXAT",
		expiresAt,
	).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return false, nil
		}
		return false, fmt.Errorf("%w: %v", ErrStoreUnavailable, err)
	}
	if result == nil {
		return false, nil
	}
	value, ok := result.(string)
	return ok && value == "OK", nil
}

// RevokeAllUserTokens 记录用户级撤销时间点，使该时间之前签发的会话全部失效。
func (s *RedisStore) RevokeAllUserTokens(
	ctx context.Context,
	userID int32,
	revokedAt time.Time,
	ttl time.Duration,
) error {
	if s == nil || s.client == nil || userID <= 0 {
		return ErrStoreUnavailable
	}
	ttlSeconds := int64(ttl / time.Second)
	if ttlSeconds < minUserRevocationTTLSeconds {
		ttlSeconds = minUserRevocationTTLSeconds
	}
	timestamp := revokedAt.UTC().Unix()
	if err := s.client.Set(ctx, UserRevokedBeforeKey(userID), timestamp, time.Duration(ttlSeconds)*time.Second).Err(); err != nil {
		return fmt.Errorf("%w: %v", ErrStoreUnavailable, err)
	}
	return nil
}

// IsUserRevoked 判断令牌会话签发时间是否不晚于用户级撤销时间点。
func (s *RedisStore) IsUserRevoked(
	ctx context.Context,
	userID int32,
	sessionIAT time.Time,
) (bool, error) {
	if s == nil || s.client == nil || userID <= 0 {
		return false, ErrStoreUnavailable
	}
	value, err := s.client.Get(ctx, UserRevokedBeforeKey(userID)).Int64()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%w: %v", ErrStoreUnavailable, err)
	}
	return sessionIAT.UTC().Unix() <= value, nil
}
