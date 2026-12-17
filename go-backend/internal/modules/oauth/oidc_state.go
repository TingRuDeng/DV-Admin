package oauth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	"github.com/redis/go-redis/v9"
)

const oidcStatePopScript = `
local value = redis.call('GET', KEYS[1])
if value then
    redis.call('DEL', KEYS[1])
end
return value
`

type OIDCStateStore interface {
	Save(ctx context.Context, state, record string) error
	Pop(ctx context.Context, state string) (raw string, exists bool, err error)
}

type RedisOIDCStateStore struct {
	client *redis.Client
}

func NewRedisOIDCStateStore(client *redis.Client) *RedisOIDCStateStore {
	return &RedisOIDCStateStore{client: client}
}

func (s *RedisOIDCStateStore) Save(ctx context.Context, state, record string) error {
	if s == nil || s.client == nil || state == "" {
		return auth.ErrStoreUnavailable
	}
	if err := s.client.Set(
		ctx,
		stateKey(state),
		record,
		time.Duration(StateTTLSeconds)*time.Second,
	).Err(); err != nil {
		return fmt.Errorf("%w: %v", auth.ErrStoreUnavailable, err)
	}
	return nil
}

func (s *RedisOIDCStateStore) Pop(ctx context.Context, state string) (string, bool, error) {
	if s == nil || s.client == nil || state == "" {
		return "", false, auth.ErrStoreUnavailable
	}
	result, err := s.client.Eval(ctx, oidcStatePopScript, []string{stateKey(state)}).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("%w: %v", auth.ErrStoreUnavailable, err)
	}
	if result == nil {
		return "", false, nil
	}
	value, ok := result.(string)
	if !ok {
		return "", false, nil
	}
	return value, true, nil
}
