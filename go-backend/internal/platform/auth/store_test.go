package auth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

type authStateHook struct {
	mu       sync.Mutex
	values   map[string]string
	commands []string
	evalArgs []any
	evalVal  int64
	expiries map[string]int64
}

func newAuthStateHook() *authStateHook {
	return &authStateHook{values: map[string]string{}, expiries: map[string]int64{}}
}

func (h *authStateHook) DialHook(next redis.DialHook) redis.DialHook {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		return next(ctx, network, addr)
	}
}

func (h *authStateHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

func (h *authStateHook) ProcessHook(_ redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		name := strings.ToLower(cmd.Name())
		args := cmd.Args()
		h.mu.Lock()
		defer h.mu.Unlock()
		h.commands = append(h.commands, formatCommand(args))
		switch name {
		case "exists":
			key := fmt.Sprint(args[1])
			value := 0
			if _, ok := h.values[key]; ok {
				value = 1
			}
			cmd.(*redis.IntCmd).SetVal(int64(value))
			return nil
		case "get":
			key := fmt.Sprint(args[1])
			value, ok := h.values[key]
			if !ok {
				return redis.Nil
			}
			cmd.(*redis.StringCmd).SetVal(value)
			return nil
		case "set":
			key := fmt.Sprint(args[1])
			value := fmt.Sprint(args[2])
			hasNX := false
			for index := 3; index < len(args); index++ {
				arg := fmt.Sprint(args[index])
				if strings.EqualFold(arg, "NX") {
					hasNX = true
				}
				if strings.EqualFold(arg, "EX") && index+1 < len(args) {
					seconds, _ := strconv.ParseInt(fmt.Sprint(args[index+1]), 10, 64)
					h.expiries[key] = seconds
				}
			}
			if hasNX {
				if _, exists := h.values[key]; exists {
					cmd.(*redis.Cmd).SetErr(redis.Nil)
					return nil
				}
			}
			h.values[key] = value
			if _, ok := cmd.(*redis.StatusCmd); ok {
				cmd.(*redis.StatusCmd).SetVal("OK")
			} else if _, ok := cmd.(*redis.Cmd); ok {
				cmd.(*redis.Cmd).SetVal("OK")
			}
			return nil
		case "eval":
			h.evalArgs = append([]any(nil), args...)
			cmd.(*redis.Cmd).SetVal(h.evalVal)
			return nil
		default:
			return fmt.Errorf("unexpected command: %s", formatCommand(args))
		}
	}
}

func formatCommand(args []any) string {
	parts := make([]string, 0, len(args))
	for _, arg := range args {
		parts = append(parts, fmt.Sprint(arg))
	}
	return strings.Join(parts, " ")
}

func newHookRedisClient(hook *authStateHook) *redis.Client {
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	client.AddHook(hook)
	return client
}

func TestRedisStoreUsesExactKeysAndCommands(t *testing.T) {
	hook := newAuthStateHook()
	client := newHookRedisClient(hook)
	defer func() { _ = client.Close() }()
	store := NewRedisStore(client)
	expiresAt := time.Now().Add(5 * time.Minute).Unix()
	ctx := context.Background()

	revoked, err := store.IsAccessRevoked(ctx, "access-jti")
	if err != nil || revoked {
		t.Fatalf("IsAccessRevoked() = %v, %v", revoked, err)
	}
	if err := store.RevokeAccess(ctx, "access-jti", expiresAt); err != nil {
		t.Fatalf("RevokeAccess() error = %v", err)
	}
	revoked, err = store.IsAccessRevoked(ctx, "access-jti")
	if err != nil || !revoked {
		t.Fatalf("IsAccessRevoked() after revoke = %v, %v", revoked, err)
	}
	consumed, err := store.ConsumeRefresh(ctx, "refresh-jti", expiresAt)
	if err != nil || !consumed {
		t.Fatalf("first ConsumeRefresh() = %v, %v", consumed, err)
	}
	consumed, err = store.ConsumeRefresh(ctx, "refresh-jti", expiresAt)
	if err != nil || consumed {
		t.Fatalf("second ConsumeRefresh() = %v, %v", consumed, err)
	}
	if err := store.RevokeAccess(ctx, "expired-jti", time.Now().Add(-time.Minute).Unix()); err != nil {
		t.Fatalf("expired RevokeAccess() error = %v", err)
	}
	expectedCommands := []string{
		"exists dvadmin:access:revoked:access-jti",
		fmt.Sprintf("SET dvadmin:access:revoked:access-jti 1 EXAT %d", expiresAt),
		"exists dvadmin:access:revoked:access-jti",
		fmt.Sprintf("SET dvadmin:refresh:consumed:refresh-jti 1 NX EXAT %d", expiresAt),
		fmt.Sprintf("SET dvadmin:refresh:consumed:refresh-jti 1 NX EXAT %d", expiresAt),
	}
	if strings.Join(hook.commands, "\n") != strings.Join(expectedCommands, "\n") {
		t.Fatalf("commands = %#v, want %#v", hook.commands, expectedCommands)
	}
	if AccessRevokedKey("x") != "dvadmin:access:revoked:x" || RefreshConsumedKey("x") != "dvadmin:refresh:consumed:x" {
		t.Fatal("key prefix mismatch")
	}
}

func TestRedisStoreRefreshConcurrentSingleConsume(t *testing.T) {
	hook := newAuthStateHook()
	client := newHookRedisClient(hook)
	defer func() { _ = client.Close() }()
	store := NewRedisStore(client)
	expiresAt := time.Now().Add(time.Minute).Unix()
	const workers = 16
	var waitGroup sync.WaitGroup
	var resultsMu sync.Mutex
	successful := 0
	for range workers {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			consumed, err := store.ConsumeRefresh(context.Background(), "shared", expiresAt)
			if err != nil {
				t.Errorf("ConsumeRefresh() error = %v", err)
				return
			}
			if consumed {
				resultsMu.Lock()
				successful++
				resultsMu.Unlock()
			}
		}()
	}
	waitGroup.Wait()
	if successful != 1 {
		t.Fatalf("successful consumes = %d, want 1", successful)
	}
}

func TestRedisStoreFailureIsUnavailableAndExpiredSkipped(t *testing.T) {
	client := redis.NewClient(&redis.Options{
		Addr:        "127.0.0.1:1",
		DialTimeout: 50 * time.Millisecond,
		MaxRetries:  0,
	})
	store := NewRedisStore(client)
	if _, err := store.IsAccessRevoked(context.Background(), "jti"); !errors.Is(err, ErrStoreUnavailable) {
		t.Fatalf("IsAccessRevoked error = %v", err)
	}
	if err := store.RevokeAccess(context.Background(), "jti", time.Now().Add(time.Minute).Unix()); !errors.Is(err, ErrStoreUnavailable) {
		t.Fatalf("RevokeAccess error = %v", err)
	}
	if _, err := store.ConsumeRefresh(context.Background(), "jti", time.Now().Add(time.Minute).Unix()); !errors.Is(err, ErrStoreUnavailable) {
		t.Fatalf("ConsumeRefresh error = %v", err)
	}
	_ = client.Close()
	if err := store.RevokeAccess(context.Background(), "expired", time.Now().Add(-time.Second).Unix()); err != nil {
		t.Fatalf("expired revoke should skip without Redis: %v", err)
	}
	consumed, err := store.ConsumeRefresh(context.Background(), "expired", time.Now().Add(-time.Second).Unix())
	if err != nil || consumed {
		t.Fatalf("expired consume = %v, %v", consumed, err)
	}
}

func TestLoginThrottleRedisFailureIsUnavailable(t *testing.T) {
	client := redis.NewClient(&redis.Options{
		Addr:        "127.0.0.1:1",
		DialTimeout: 50 * time.Millisecond,
		MaxRetries:  0,
	})
	defer func() { _ = client.Close() }()
	throttle := NewLoginThrottle(client)
	retry, err := throttle.Enforce(context.Background(), "check", "admin", "127.0.0.1")
	if retry != 0 || !errors.Is(err, ErrStoreUnavailable) {
		t.Fatalf("Enforce() = %d, %v", retry, err)
	}
}

func TestLoginThrottlePassesPolicyScriptKeysAndArguments(t *testing.T) {
	hook := newAuthStateHook()
	client := newHookRedisClient(hook)
	defer func() { _ = client.Close() }()
	throttle := NewLoginThrottle(client)
	failureKey, cooldownKey, ipKey := RateLimitKeys("  ADMIN  ", "203.0.113.10")

	hook.evalVal = 2500
	retry, err := throttle.Enforce(context.Background(), "check", "  ADMIN  ", "203.0.113.10")
	if err != nil || retry != 3 {
		t.Fatalf("Enforce() = %d, %v; want 3, nil", retry, err)
	}
	if len(hook.evalArgs) != 13 {
		t.Fatalf("eval args length = %d: %#v", len(hook.evalArgs), hook.evalArgs)
	}
	if fmt.Sprint(hook.evalArgs[0]) != "eval" || hook.evalArgs[1] != LoginLimitScript {
		t.Fatalf("eval script mismatch: %#v", hook.evalArgs[:2])
	}
	if fmt.Sprint(hook.evalArgs[2]) != "3" ||
		hook.evalArgs[3] != failureKey || hook.evalArgs[4] != cooldownKey || hook.evalArgs[5] != ipKey {
		t.Fatalf("eval keys mismatch: %#v", hook.evalArgs[:6])
	}
	wantArgs := []string{"check", "5", "300000", "300000", "60", "60000"}
	for index, expected := range wantArgs {
		if fmt.Sprint(hook.evalArgs[6+index]) != expected {
			t.Fatalf("eval arg %d = %v, want %s", index, hook.evalArgs[6+index], expected)
		}
	}
	nonce, ok := hook.evalArgs[12].(string)
	if !ok || len(nonce) != 32 {
		t.Fatalf("eval nonce = %#v", hook.evalArgs[12])
	}
	hook.evalVal = 0
	retry, err = throttle.Enforce(context.Background(), "success", "admin", "203.0.113.10")
	if err != nil || retry != 0 {
		t.Fatalf("success Enforce() = %d, %v", retry, err)
	}
}

func TestRedisStoreUserRevocationLifecycle(t *testing.T) {
	hook := newAuthStateHook()
	client := newHookRedisClient(hook)
	defer func() { _ = client.Close() }()
	store := NewRedisStore(client)
	ctx := context.Background()
	revokedAt := time.Unix(1_800_000_000, 0).UTC()
	if err := store.RevokeAllUserTokens(ctx, 42, revokedAt, 7*24*time.Hour); err != nil {
		t.Fatalf("RevokeAllUserTokens() error = %v", err)
	}
	key := UserRevokedBeforeKey(42)
	if key != "dvadmin:user:revoked_before:42" {
		t.Fatalf("revoked key = %q", key)
	}
	if hook.values[key] != "1800000000" {
		t.Fatalf("revoked value = %q", hook.values[key])
	}
	if hook.expiries[key] != 7*24*60*60 {
		t.Fatalf("revoked ttl = %d", hook.expiries[key])
	}
	revoked, err := store.IsUserRevoked(ctx, 42, time.Unix(1_800_000_000, 0))
	if err != nil || !revoked {
		t.Fatalf("IsUserRevoked(equal) = %v, %v", revoked, err)
	}
	revoked, err = store.IsUserRevoked(ctx, 42, time.Unix(1_799_999_999, 0))
	if err != nil || !revoked {
		t.Fatalf("IsUserRevoked(before) = %v, %v", revoked, err)
	}
	revoked, err = store.IsUserRevoked(ctx, 42, time.Unix(1_800_000_001, 0))
	if err != nil || revoked {
		t.Fatalf("IsUserRevoked(after) = %v, %v", revoked, err)
	}
	revoked, err = store.IsUserRevoked(ctx, 43, time.Unix(1_800_000_000, 0))
	if err != nil || revoked {
		t.Fatalf("IsUserRevoked(other user) = %v, %v", revoked, err)
	}
}

func TestRedisStoreUserRevocationFailureIsUnavailable(t *testing.T) {
	client := redis.NewClient(&redis.Options{
		Addr:        "127.0.0.1:1",
		DialTimeout: 50 * time.Millisecond,
		MaxRetries:  0,
	})
	defer func() { _ = client.Close() }()
	store := NewRedisStore(client)
	if err := store.RevokeAllUserTokens(context.Background(), 1, time.Now(), time.Hour); !errors.Is(err, ErrStoreUnavailable) {
		t.Fatalf("RevokeAllUserTokens error = %v", err)
	}
	if _, err := store.IsUserRevoked(context.Background(), 1, time.Now()); !errors.Is(err, ErrStoreUnavailable) {
		t.Fatalf("IsUserRevoked error = %v", err)
	}
}
