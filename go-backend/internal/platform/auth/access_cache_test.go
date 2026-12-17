package auth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

type accessCacheHook struct {
	mu         sync.Mutex
	values     map[string]string
	commandLog []string
	failEval   bool
	failGet    bool
	failSet    bool
	failIncr   bool
	beforeIncr func()
}

func newAccessCacheHook() *accessCacheHook {
	return &accessCacheHook{values: map[string]string{}}
}

func (h *accessCacheHook) DialHook(next redis.DialHook) redis.DialHook {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		return next(ctx, network, addr)
	}
}

func (h *accessCacheHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

func (h *accessCacheHook) setFailEval(value bool) {
	h.mu.Lock()
	h.failEval = value
	h.mu.Unlock()
}

func (h *accessCacheHook) setFailIncr(value bool) {
	h.mu.Lock()
	h.failIncr = value
	h.mu.Unlock()
}

func (h *accessCacheHook) setBeforeIncr(callback func()) {
	h.mu.Lock()
	h.beforeIncr = callback
	h.mu.Unlock()
}

func (h *accessCacheHook) resetCommandLog() {
	h.mu.Lock()
	h.commandLog = nil
	h.mu.Unlock()
}

func (h *accessCacheHook) loggedCommands() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.commandLog...)
}

func (h *accessCacheHook) value(key string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.values[key]
}

func (h *accessCacheHook) ProcessHook(_ redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		name := strings.ToLower(cmd.Name())
		args := cmd.Args()
		if name == "incr" {
			h.mu.Lock()
			callback := h.beforeIncr
			h.mu.Unlock()
			if callback != nil {
				callback()
			}
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		h.commandLog = append(h.commandLog, formatCommand(args))
		switch name {
		case "get":
			if h.failGet {
				return errors.New("injected get failure")
			}
			key := fmt.Sprint(args[1])
			value, exists := h.values[key]
			if !exists {
				return redis.Nil
			}
			cmd.(*redis.StringCmd).SetVal(value)
			return nil
		case "set":
			if h.failSet {
				return errors.New("injected set failure")
			}
			key := fmt.Sprint(args[1])
			var value string
			switch typed := args[2].(type) {
			case []byte:
				value = string(typed)
			case string:
				value = typed
			default:
				value = fmt.Sprint(typed)
			}
			h.values[key] = value
			return nil
		case "incr":
			if h.failIncr {
				return errors.New("injected incr failure")
			}
			key := fmt.Sprint(args[1])
			current, _ := strconv.ParseInt(h.values[key], 10, 64)
			current++
			h.values[key] = strconv.FormatInt(current, 10)
			return nil
		case "eval", "evalsha":
			if h.failEval {
				return errors.New("injected eval failure")
			}
			keys, err := scriptKeys(args)
			if err != nil {
				return err
			}
			for _, key := range keys {
				current, _ := strconv.ParseInt(h.values[key], 10, 64)
				current++
				h.values[key] = strconv.FormatInt(current, 10)
			}
			if generic, ok := cmd.(*redis.Cmd); ok {
				generic.SetVal(int64(len(keys)))
			}
			return nil
		default:
			return fmt.Errorf("unexpected command: %s", formatCommand(args))
		}
	}
}

func scriptKeys(args []any) ([]string, error) {
	if len(args) < 3 {
		return nil, fmt.Errorf("malformed script command: %s", formatCommand(args))
	}
	count, err := strconv.Atoi(fmt.Sprint(args[2]))
	if err != nil || count < 0 {
		return nil, fmt.Errorf("malformed script key count: %s", formatCommand(args))
	}
	if len(args) < 3+count {
		return nil, fmt.Errorf("malformed script keys: %s", formatCommand(args))
	}
	keys := make([]string, 0, count)
	for index := 0; index < count; index++ {
		keys = append(keys, fmt.Sprint(args[3+index]))
	}
	return keys, nil
}

func newAccessCacheClient(hook *accessCacheHook) *redis.Client {
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	client.AddHook(hook)
	return client
}

func TestAccessCacheKeysAndVersionedInvalidation(t *testing.T) {
	if AccessUserVersionKey(7) != "dvadmin:access:version:user:7" ||
		AccessGlobalVersionKey() != "dvadmin:access:version:global" ||
		AccessPermissionsKey(7, "2", "3") != "dvadmin:access:permissions:7:g:2:u:3" ||
		AccessMenusKey(7, "2", "3") != "dvadmin:access:menus:7:g:2:u:3" {
		t.Fatal("access cache key format mismatch")
	}
	hook := newAccessCacheHook()
	client := newAccessCacheClient(hook)
	defer func() { _ = client.Close() }()
	cache := NewAccessCache(client)
	ctx := context.Background()
	loads := 0
	loader := func(context.Context) ([]string, error) {
		loads++
		return []string{"system:users:query"}, nil
	}
	permissions, err := cache.CachedPermissions(ctx, 7, loader)
	if err != nil || len(permissions) != 1 || loads != 1 {
		t.Fatalf("first CachedPermissions() = %#v, %v loads=%d", permissions, err, loads)
	}
	permissions, err = cache.CachedPermissions(ctx, 7, loader)
	if err != nil || len(permissions) != 1 || loads != 1 {
		t.Fatalf("second CachedPermissions() = %#v, %v loads=%d", permissions, err, loads)
	}
	if _, ok := hook.values["dvadmin:access:permissions:7:g:0:u:0"]; !ok {
		t.Fatalf("missing permissions cache key: %#v", hook.values)
	}
	if err := cache.BumpUserVersions(ctx, []int32{7, 7}); err != nil {
		t.Fatalf("BumpUserVersions() error = %v", err)
	}
	if hook.value("dvadmin:access:version:user:7") != "1" {
		t.Fatalf("user version = %q", hook.value("dvadmin:access:version:user:7"))
	}
	if _, err := cache.CachedPermissions(ctx, 7, loader); err != nil || loads != 2 {
		t.Fatalf("after bump loads=%d err=%v", loads, err)
	}
	if err := cache.BumpGlobalVersion(ctx); err != nil {
		t.Fatalf("BumpGlobalVersion() error = %v", err)
	}
	if hook.value("dvadmin:access:version:global") != "1" {
		t.Fatalf("global version = %q", hook.value("dvadmin:access:version:global"))
	}
	if _, err := cache.CachedJSON(ctx, "menus", 7, func(context.Context) ([]byte, error) {
		return []byte(`[{"id":1}]`), nil
	}); err != nil {
		t.Fatalf("CachedJSON() error = %v", err)
	}
	if _, ok := hook.values["dvadmin:access:menus:7:g:1:u:1"]; !ok {
		t.Fatalf("missing menus cache key: %#v", hook.values)
	}
}

func TestAccessCacheBumpUserVersionsUsesSingleAtomicScript(t *testing.T) {
	hook := newAccessCacheHook()
	client := newAccessCacheClient(hook)
	defer func() { _ = client.Close() }()
	cache := NewAccessCache(client)
	ctx := context.Background()
	hook.resetCommandLog()
	if err := cache.BumpUserVersions(ctx, []int32{5, 3, 5}); err != nil {
		t.Fatalf("BumpUserVersions() error = %v", err)
	}
	if hook.value(AccessUserVersionKey(3)) != "1" || hook.value(AccessUserVersionKey(5)) != "1" {
		t.Fatalf("user versions not atomically incremented: %#v", hook.values)
	}
	scriptCalls := 0
	for _, command := range hook.loggedCommands() {
		if strings.HasPrefix(command, "eval ") || strings.HasPrefix(command, "evalsha ") {
			scriptCalls++
		}
		if strings.HasPrefix(command, "incr ") {
			t.Fatalf("unexpected per-key INCR command: %s", command)
		}
	}
	if scriptCalls != 1 {
		t.Fatalf("script calls = %d, want 1", scriptCalls)
	}

	hook.setFailIncr(true)
	if err := cache.BumpGlobalVersion(ctx); !errors.Is(err, ErrStoreUnavailable) {
		t.Fatalf("BumpGlobalVersion() error = %v", err)
	}
	hook.setFailIncr(false)
	if cache.snapshotDirtyGen() == 0 {
		t.Fatal("failed invalidation should mark cache dirty")
	}
	hook.resetCommandLog()
	if err := cache.BumpUserVersions(ctx, []int32{3}); err != nil {
		t.Fatalf("dirty BumpUserVersions() error = %v", err)
	}
	if hook.value(AccessUserVersionKey(3)) != "2" || hook.value(AccessGlobalVersionKey()) != "1" {
		t.Fatalf("dirty bump should include global key: %#v", hook.values)
	}
	if cache.snapshotDirtyGen() != 0 {
		t.Fatal("successful dirty bump should clear dirty generation")
	}
	scriptCalls = 0
	for _, command := range hook.loggedCommands() {
		if strings.HasPrefix(command, "eval ") || strings.HasPrefix(command, "evalsha ") {
			scriptCalls++
		}
	}
	if scriptCalls != 1 {
		t.Fatalf("dirty bump script calls = %d, want 1", scriptCalls)
	}
}

func TestAccessCacheRecoveryAfterFailedInvalidation(t *testing.T) {
	hook := newAccessCacheHook()
	client := newAccessCacheClient(hook)
	defer func() { _ = client.Close() }()
	cache := NewAccessCache(client)
	ctx := context.Background()

	// 权限缓存失效失败后恢复：首次读取递增 global 并回源 loader，不命中旧缓存
	permissionValue := []string{"permission:old"}
	permissionLoads := 0
	permissionLoader := func(context.Context) ([]string, error) {
		permissionLoads++
		return append([]string(nil), permissionValue...), nil
	}
	if permissions, err := cache.CachedPermissions(ctx, 7, permissionLoader); err != nil || len(permissions) != 1 {
		t.Fatalf("warm permissions = %#v, %v", permissions, err)
	}
	if _, err := cache.CachedPermissions(ctx, 7, permissionLoader); err != nil || permissionLoads != 1 {
		t.Fatalf("second warm permissions loads = %d, err=%v", permissionLoads, err)
	}
	hook.setFailEval(true)
	if err := cache.BumpUserVersions(ctx, []int32{7}); !errors.Is(err, ErrStoreUnavailable) {
		t.Fatalf("BumpUserVersions() error = %v", err)
	}
	hook.setFailEval(false)
	permissionValue = []string{"permission:new"}
	hook.resetCommandLog()
	permissions, err := cache.CachedPermissions(ctx, 7, permissionLoader)
	if err != nil || len(permissions) != 1 || permissions[0] != "permission:new" || permissionLoads != 2 {
		t.Fatalf("recovered permissions = %#v, %v loads=%d", permissions, err, permissionLoads)
	}
	if hook.value(AccessGlobalVersionKey()) != "1" {
		t.Fatalf("global version = %q, want 1", hook.value(AccessGlobalVersionKey()))
	}
	sawGlobalIncr := false
	for _, command := range hook.loggedCommands() {
		if command == "incr "+AccessGlobalVersionKey() {
			sawGlobalIncr = true
		}
	}
	if !sawGlobalIncr {
		t.Fatalf("recovery did not increment global version: %#v", hook.loggedCommands())
	}
	if _, err := cache.CachedPermissions(ctx, 7, permissionLoader); err != nil || permissionLoads != 2 {
		t.Fatalf("recovered cache should hit, loads=%d err=%v", permissionLoads, err)
	}

	// 菜单缓存失效失败后恢复：CachedJSON 同样回源并写入新版本缓存
	menuValue := []byte(`[{"id":"old"}]`)
	menuLoads := 0
	menuLoader := func(context.Context) ([]byte, error) {
		menuLoads++
		return append([]byte(nil), menuValue...), nil
	}
	if _, err := cache.CachedJSON(ctx, "menus", 7, menuLoader); err != nil || menuLoads != 1 {
		t.Fatalf("warm menus loads=%d err=%v", menuLoads, err)
	}
	if _, err := cache.CachedJSON(ctx, "menus", 7, menuLoader); err != nil || menuLoads != 1 {
		t.Fatalf("second warm menus loads=%d err=%v", menuLoads, err)
	}
	hook.setFailIncr(true)
	if err := cache.BumpGlobalVersion(ctx); !errors.Is(err, ErrStoreUnavailable) {
		t.Fatalf("BumpGlobalVersion() error = %v", err)
	}
	hook.setFailIncr(false)
	menuValue = []byte(`[{"id":"new"}]`)
	hook.resetCommandLog()
	menus, err := cache.CachedJSON(ctx, "menus", 7, menuLoader)
	if err != nil || string(menus) != `[{"id":"new"}]` || menuLoads != 2 {
		t.Fatalf("recovered menus = %s, %v loads=%d", string(menus), err, menuLoads)
	}
	if hook.value(AccessGlobalVersionKey()) != "2" {
		t.Fatalf("global version = %q, want 2", hook.value(AccessGlobalVersionKey()))
	}
	sawGlobalIncr = false
	for _, command := range hook.loggedCommands() {
		if command == "incr "+AccessGlobalVersionKey() {
			sawGlobalIncr = true
		}
	}
	if !sawGlobalIncr {
		t.Fatalf("menu recovery did not increment global version: %#v", hook.loggedCommands())
	}
	if _, err := cache.CachedJSON(ctx, "menus", 7, menuLoader); err != nil || menuLoads != 2 {
		t.Fatalf("recovered menu cache should hit, loads=%d err=%v", menuLoads, err)
	}
}

func TestAccessCacheRecoveryDirtyGenerationChangeFallsBackToLoader(t *testing.T) {
	hook := newAccessCacheHook()
	client := newAccessCacheClient(hook)
	defer func() { _ = client.Close() }()
	cache := NewAccessCache(client)
	ctx := context.Background()
	value := []string{"v1"}
	loads := 0
	loader := func(context.Context) ([]string, error) {
		loads++
		return append([]string(nil), value...), nil
	}
	if _, err := cache.CachedPermissions(ctx, 7, loader); err != nil || loads != 1 {
		t.Fatalf("warm permissions loads=%d err=%v", loads, err)
	}
	hook.setFailEval(true)
	if err := cache.BumpUserVersions(ctx, []int32{7}); !errors.Is(err, ErrStoreUnavailable) {
		t.Fatalf("BumpUserVersions() error = %v", err)
	}
	hook.setFailEval(false)
	value = []string{"v2"}

	incrStarted := make(chan struct{})
	releaseIncr := make(chan struct{})
	var blockedFirstIncr atomic.Bool
	hook.setBeforeIncr(func() {
		if blockedFirstIncr.CompareAndSwap(false, true) {
			close(incrStarted)
			<-releaseIncr
		}
	})
	resultCh := make(chan struct {
		permissions []string
		err         error
	}, 1)
	go func() {
		permissions, err := cache.CachedPermissions(ctx, 7, loader)
		resultCh <- struct {
			permissions []string
			err         error
		}{permissions: permissions, err: err}
	}()
	<-incrStarted
	hook.setFailIncr(true)
	if err := cache.BumpGlobalVersion(ctx); !errors.Is(err, ErrStoreUnavailable) {
		t.Fatalf("concurrent BumpGlobalVersion() error = %v", err)
	}
	hook.setFailIncr(false)
	close(releaseIncr)
	outcome := <-resultCh
	if outcome.err != nil || len(outcome.permissions) != 1 || outcome.permissions[0] != "v2" || loads != 2 {
		t.Fatalf("dirty generation changed read = %#v, %v loads=%d", outcome.permissions, outcome.err, loads)
	}
	if cache.snapshotDirtyGen() == 0 {
		t.Fatal("dirty generation should remain set after concurrent failure")
	}
	next, err := cache.CachedPermissions(ctx, 7, loader)
	if err != nil || len(next) != 1 || next[0] != "v2" || loads != 3 {
		t.Fatalf("next recovery read = %#v, %v loads=%d", next, err, loads)
	}
	if cache.snapshotDirtyGen() != 0 {
		t.Fatal("subsequent successful recovery should clear dirty generation")
	}
	if _, err := cache.CachedPermissions(ctx, 7, loader); err != nil || loads != 3 {
		t.Fatalf("post-recovery cache hit loads=%d err=%v", loads, err)
	}
	if hook.value(AccessGlobalVersionKey()) != "2" {
		t.Fatalf("global version = %q, want 2", hook.value(AccessGlobalVersionKey()))
	}
}

func TestAccessCacheFallsBackToLoaderWhenRedisUnavailable(t *testing.T) {
	client := redis.NewClient(&redis.Options{
		Addr:         "127.0.0.1:1",
		DialTimeout:  50 * time.Millisecond,
		ReadTimeout:  50 * time.Millisecond,
		WriteTimeout: 50 * time.Millisecond,
		MaxRetries:   0,
	})
	defer func() { _ = client.Close() }()
	cache := NewAccessCache(client)
	loads := 0
	loader := func(context.Context) ([]string, error) {
		loads++
		return []string{"system:roles:query"}, nil
	}
	permissions, err := cache.CachedPermissions(context.Background(), 9, loader)
	if err != nil || len(permissions) != 1 || loads != 1 {
		t.Fatalf("fallback CachedPermissions() = %#v, %v loads=%d", permissions, err, loads)
	}
	if err := cache.BumpGlobalVersion(context.Background()); !errors.Is(err, ErrStoreUnavailable) {
		t.Fatalf("BumpGlobalVersion() error = %v", err)
	}
	if err := cache.BumpUserVersions(context.Background(), []int32{9}); !errors.Is(err, ErrStoreUnavailable) {
		t.Fatalf("BumpUserVersions() error = %v", err)
	}
	permissions, err = cache.CachedPermissions(context.Background(), 9, loader)
	if err != nil || len(permissions) != 1 || loads != 2 {
		t.Fatalf("dirty unavailable CachedPermissions() = %#v, %v loads=%d", permissions, err, loads)
	}
	if cache.snapshotDirtyGen() == 0 {
		t.Fatal("unavailable invalidation should keep dirty generation")
	}
	menuLoads := 0
	if _, err := cache.CachedJSON(context.Background(), "menus", 9, func(context.Context) ([]byte, error) {
		menuLoads++
		return []byte("[]"), nil
	}); err != nil || menuLoads != 1 {
		t.Fatalf("dirty unavailable CachedJSON() loads=%d err=%v", menuLoads, err)
	}
}
