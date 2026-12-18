package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"strings"

	"github.com/redis/go-redis/v9"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

const (
	AccountFailureLimit = 5
	AccountWindowMS     = 300000
	AccountCooldownMS   = 300000
	IPAttemptLimit      = 60
	IPWindowMS          = 60000

	OIDCAccountFailureKey  = "login:oidc:failures"
	OIDCAccountCooldownKey = "login:oidc:cooldown"
)

const LoginLimitScript = `
local action = ARGV[1]
local clock = redis.call('TIME')
local now = tonumber(clock[1]) * 1000 + math.floor(tonumber(clock[2]) / 1000)
local function count_recent(key, window)
    redis.call('ZREMRANGEBYSCORE', key, '-inf', now - tonumber(window))
    return redis.call('ZCARD', key)
end
if action == 'check' then
    local attempts = count_recent(KEYS[3], ARGV[6])
    if attempts >= tonumber(ARGV[5]) then
        local oldest = redis.call('ZRANGE', KEYS[3], 0, 0, 'WITHSCORES')
        return math.max(1, tonumber(oldest[2]) + tonumber(ARGV[6]) - now)
    end
    redis.call('ZADD', KEYS[3], now, ARGV[7])
    redis.call('PEXPIRE', KEYS[3], ARGV[6])
    return math.max(0, redis.call('PTTL', KEYS[2]))
elseif action == 'failure' then
    local cooldown = redis.call('PTTL', KEYS[2])
    if cooldown > 0 then return cooldown end
    local failures = count_recent(KEYS[1], ARGV[3]) + 1
    redis.call('ZADD', KEYS[1], now, ARGV[7])
    redis.call('PEXPIRE', KEYS[1], ARGV[3])
    if failures >= tonumber(ARGV[2]) then
        redis.call('SET', KEYS[2], '1', 'PX', ARGV[4], 'NX')
        redis.call('DEL', KEYS[1])
        return redis.call('PTTL', KEYS[2])
    end
elseif action == 'success' then
    redis.call('DEL', KEYS[1])
end
return 0
`

// LoginLimiter 是登录端点依赖的限流接口，单元测试可注入内存实现。
type LoginLimiter interface {
	Enforce(ctx context.Context, action, username, clientIP string) (retryAfterSeconds int, err error)
	EnforceIPLimit(ctx context.Context, clientIP string) (retryAfterSeconds int, err error)
}

type LoginThrottle struct {
	client *redis.Client
}

func NewLoginThrottle(client *redis.Client) *LoginThrottle {
	return &LoginThrottle{client: client}
}

func (t *LoginThrottle) Enforce(ctx context.Context, action, username, clientIP string) (int, error) {
	if t == nil || t.client == nil {
		return 0, ErrStoreUnavailable
	}
	failureKey, cooldownKey, ipKey := RateLimitKeys(username, clientIP)
	return t.runScript(ctx, action, failureKey, cooldownKey, ipKey)
}

// EnforceIPLimit 只对客户端 IP 桶计数，供验证码与 OIDC 端点复用同一 IP 限速桶。
func (t *LoginThrottle) EnforceIPLimit(ctx context.Context, clientIP string) (int, error) {
	if t == nil || t.client == nil {
		return 0, ErrStoreUnavailable
	}
	_, _, ipKey := RateLimitKeys("", clientIP)
	return t.runScript(ctx, "check", OIDCAccountFailureKey, OIDCAccountCooldownKey, ipKey)
}

func (t *LoginThrottle) runScript(
	ctx context.Context,
	action, failureKey, cooldownKey, ipKey string,
) (int, error) {
	randomID, err := randomHex(16)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrStoreUnavailable, err)
	}
	args := []any{
		action,
		AccountFailureLimit,
		AccountWindowMS,
		AccountCooldownMS,
		IPAttemptLimit,
		IPWindowMS,
		randomID,
	}
	result, err := t.client.Eval(ctx, LoginLimitScript, []string{failureKey, cooldownKey, ipKey}, args...).Int64()
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrStoreUnavailable, err)
	}
	if result <= 0 {
		return 0, nil
	}
	return RetrySeconds(result), nil
}

func RateLimitKeys(username, clientIP string) (failureKey, cooldownKey, ipKey string) {
	account := cases.Fold().String(strings.TrimSpace(norm.NFKC.String(username)))
	accountHash := sha256Hex(account)
	ipHash := sha256Hex(clientIP)
	return "login:failures:" + accountHash,
		"login:cooldown:" + accountHash,
		"login:ip:" + ipHash
}

func RetrySeconds(milliseconds int64) int {
	seconds := (milliseconds + 999) / 1000
	if seconds < 1 {
		return 1
	}
	return int(seconds)
}

// TrustedClientIP 与 login_throttle_policy.py 保持一致：
// 仅当直连 peer 命中受信代理网段时，才从 X-Forwarded-For 最右侧向左寻找首个非受信跳点。
func TrustedClientIP(peer, forwarded, trustedProxies string) string {
	address := parseIP(peer)
	if address == nil {
		return "unknown"
	}
	networks := parseTrustedNetworks(trustedProxies)
	if !ipInNetworks(address, networks) || strings.TrimSpace(forwarded) == "" {
		return address.String()
	}
	parts := strings.Split(forwarded, ",")
	hops := make([]net.IP, 0, len(parts))
	for _, part := range parts {
		hop := parseIP(part)
		if hop == nil {
			return address.String()
		}
		hops = append(hops, hop)
	}
	for index := len(hops) - 1; index >= 0; index-- {
		address = hops[index]
		if !ipInNetworks(address, networks) {
			break
		}
	}
	return address.String()
}

// IsTrustedProxy 判断连接对端是否命中受信代理 IP/CIDR 列表。
func IsTrustedProxy(peerAddr, trustedProxyIPs string) bool {
	address := parseIP(peerAddr)
	if address == nil {
		return false
	}
	networks := parseTrustedNetworks(trustedProxyIPs)
	if len(networks) == 0 {
		return false
	}
	return ipInNetworks(address, networks)
}

func parseIP(value string) net.IP {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	if address := net.ParseIP(trimmed); address != nil {
		return address
	}
	host, _, err := net.SplitHostPort(trimmed)
	if err != nil {
		return nil
	}
	return net.ParseIP(host)
}

type ipNetwork struct {
	network *net.IPNet
}

func parseTrustedNetworks(raw string) []ipNetwork {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	result := make([]ipNetwork, 0)
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, network, err := net.ParseCIDR(item); err == nil {
			result = append(result, ipNetwork{network: network})
			continue
		}
		if address := net.ParseIP(item); address != nil {
			bits := 32
			if address.To4() == nil {
				bits = 128
			}
			result = append(result, ipNetwork{network: &net.IPNet{IP: address, Mask: net.CIDRMask(bits, bits)}})
		}
	}
	return result
}

func ipInNetworks(address net.IP, networks []ipNetwork) bool {
	for _, item := range networks {
		if item.network.Contains(address) {
			return true
		}
	}
	return false
}

func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func randomHex(bytes int) (string, error) {
	buffer := make([]byte, bytes)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}
