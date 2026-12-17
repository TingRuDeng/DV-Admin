package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	AccessCacheTTLSeconds = 600
	AccessVersionUserRoot = "dvadmin:access:version:user:"
	AccessVersionGlobal   = "dvadmin:access:version:global"
	AccessPermissionsRoot = "dvadmin:access:permissions:"
	AccessMenusRoot       = "dvadmin:access:menus:"
)

var bumpUserVersionsScript = redis.NewScript(`for i = 1, #KEYS do
  redis.call("INCR", KEYS[i])
end
return #KEYS`)

// AccessCache 管理用户权限与菜单的版本化 Redis 缓存。
// 版本键只有用户版本与全局版本两个；缓存读写异常时调用方直接回查 PostgreSQL。
type AccessCache struct {
	client   *redis.Client
	ttl      time.Duration
	mu       sync.Mutex
	dirtyGen uint64
}

func NewAccessCache(client *redis.Client) *AccessCache {
	return &AccessCache{
		client: client,
		ttl:    time.Duration(AccessCacheTTLSeconds) * time.Second,
	}
}

func (c *AccessCache) snapshotDirtyGen() uint64 {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.dirtyGen
}

func (c *AccessCache) markDirty() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.dirtyGen++
	c.mu.Unlock()
}

func (c *AccessCache) clearDirtyIfUnchanged(gen uint64) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dirtyGen != gen {
		return false
	}
	c.dirtyGen = 0
	return true
}

func AccessUserVersionKey(userID int32) string {
	return AccessVersionUserRoot + strconv.FormatInt(int64(userID), 10)
}

func AccessGlobalVersionKey() string {
	return AccessVersionGlobal
}

func AccessPermissionsKey(userID int32, globalVersion, userVersion string) string {
	return AccessPermissionsRoot + strconv.FormatInt(int64(userID), 10) +
		":g:" + globalVersion + ":u:" + userVersion
}

func AccessMenusKey(userID int32, globalVersion, userVersion string) string {
	return AccessMenusRoot + strconv.FormatInt(int64(userID), 10) +
		":g:" + globalVersion + ":u:" + userVersion
}

// BumpUserVersions 在授权写事务提交后递增受影响用户的权限版本。
func (c *AccessCache) BumpUserVersions(ctx context.Context, userIDs []int32) error {
	if len(userIDs) == 0 {
		return nil
	}
	if c == nil {
		return ErrStoreUnavailable
	}
	if c.client == nil {
		c.markDirty()
		return ErrStoreUnavailable
	}
	unique := make([]int32, 0, len(userIDs))
	seen := make(map[int32]struct{}, len(userIDs))
	for _, userID := range userIDs {
		if userID <= 0 {
			continue
		}
		if _, exists := seen[userID]; exists {
			continue
		}
		seen[userID] = struct{}{}
		unique = append(unique, userID)
	}
	if len(unique) == 0 {
		return nil
	}
	sort.Slice(unique, func(left, right int) bool { return unique[left] < unique[right] })
	generation := c.snapshotDirtyGen()
	keys := make([]string, 0, len(unique)+1)
	for _, userID := range unique {
		keys = append(keys, AccessUserVersionKey(userID))
	}
	if generation > 0 {
		keys = append(keys, AccessGlobalVersionKey())
	}
	if err := bumpUserVersionsScript.Run(ctx, c.client, keys).Err(); err != nil {
		c.markDirty()
		return fmt.Errorf("%w: %v", ErrStoreUnavailable, err)
	}
	c.clearDirtyIfUnchanged(generation)
	return nil
}

// BumpGlobalVersion 在菜单/权限写事务提交后递增全局权限版本。
func (c *AccessCache) BumpGlobalVersion(ctx context.Context) error {
	if c == nil {
		return ErrStoreUnavailable
	}
	if c.client == nil {
		c.markDirty()
		return ErrStoreUnavailable
	}
	generation := c.snapshotDirtyGen()
	if err := c.client.Incr(ctx, AccessGlobalVersionKey()).Err(); err != nil {
		c.markDirty()
		return fmt.Errorf("%w: %v", ErrStoreUnavailable, err)
	}
	c.clearDirtyIfUnchanged(generation)
	return nil
}

// CachedPermissions 读取或加载用户权限码列表；Redis 不可用时直接回查数据库。
func (c *AccessCache) CachedPermissions(
	ctx context.Context,
	userID int32,
	loader func(context.Context) ([]string, error),
) ([]string, error) {
	raw, cached, err := c.getOrLoadBytes(ctx, "permissions", userID, func(ctx context.Context) ([]byte, error) {
		permissions, loadErr := loader(ctx)
		if loadErr != nil {
			return nil, loadErr
		}
		if permissions == nil {
			permissions = []string{}
		}
		return json.Marshal(permissions)
	})
	if err != nil {
		return nil, err
	}
	var permissions []string
	if err := json.Unmarshal(raw, &permissions); err != nil {
		if !cached {
			return nil, err
		}
		permissions, err = loader(ctx)
		if err != nil {
			return nil, err
		}
	}
	if permissions == nil {
		permissions = []string{}
	}
	return permissions, nil
}

// CachedJSON 读取或加载原始 JSON 缓存；用于菜单权限等业务结构。
func (c *AccessCache) CachedJSON(
	ctx context.Context,
	kind string,
	userID int32,
	loader func(context.Context) ([]byte, error),
) ([]byte, error) {
	if kind != "menus" {
		return nil, fmt.Errorf("unsupported access cache kind: %s", kind)
	}
	raw, _, err := c.getOrLoadBytes(ctx, kind, userID, loader)
	return raw, err
}

func (c *AccessCache) getOrLoadBytes(
	ctx context.Context,
	kind string,
	userID int32,
	loader func(context.Context) ([]byte, error),
) ([]byte, bool, error) {
	if c == nil || c.client == nil {
		raw, err := loader(ctx)
		return raw, false, err
	}
	if generation := c.snapshotDirtyGen(); generation > 0 {
		if err := c.client.Incr(ctx, AccessGlobalVersionKey()).Err(); err != nil {
			raw, loadErr := loader(ctx)
			return raw, false, loadErr
		}
		if !c.clearDirtyIfUnchanged(generation) {
			raw, loadErr := loader(ctx)
			return raw, false, loadErr
		}
	}
	globalVersion, ok := c.readVersion(ctx, AccessGlobalVersionKey())
	if !ok {
		raw, err := loader(ctx)
		return raw, false, err
	}
	userVersion, ok := c.readVersion(ctx, AccessUserVersionKey(userID))
	if !ok {
		raw, err := loader(ctx)
		return raw, false, err
	}
	cacheKey := AccessPermissionsKey(userID, globalVersion, userVersion)
	if kind == "menus" {
		cacheKey = AccessMenusKey(userID, globalVersion, userVersion)
	}
	cached, err := c.client.Get(ctx, cacheKey).Bytes()
	if err == nil {
		return cached, true, nil
	}
	if !errors.Is(err, redis.Nil) {
		raw, loadErr := loader(ctx)
		return raw, false, loadErr
	}
	raw, err := loader(ctx)
	if err != nil {
		return nil, false, err
	}
	if raw == nil {
		raw = []byte("null")
	}
	if setErr := c.client.Set(ctx, cacheKey, raw, c.ttl).Err(); setErr != nil {
		// 缓存写入失败不阻断业务读取；下次请求仍会回查 PostgreSQL。
		return raw, false, nil
	}
	return raw, false, nil
}

func (c *AccessCache) readVersion(ctx context.Context, key string) (string, bool) {
	value, err := c.client.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "0", true
	}
	if err != nil {
		return "", false
	}
	if value == "" {
		return "0", true
	}
	return value, true
}
