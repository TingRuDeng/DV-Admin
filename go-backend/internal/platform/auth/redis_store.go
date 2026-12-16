package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	AccessRevokedKeyPrefix   = "dvadmin:access:revoked:"
	RefreshConsumedKeyPrefix = "dvadmin:refresh:consumed:"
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
