package oauth

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/dchest/captcha"
	"github.com/redis/go-redis/v9"
)

const (
	CaptchaTTLSeconds = 300
	CaptchaLength     = 4

	messageCaptchaInvalid     = "验证码错误或已过期"
	messageCaptchaUnavailable = "验证码服务暂不可用，请稍后重试"
)

const captchaConsumeScript = `
local value = redis.call('GET', KEYS[1])
if value then
    redis.call('DEL', KEYS[1])
end
return value
`

// CaptchaStore 保存一次性图形验证码；生产实现只使用 Redis。
type CaptchaStore interface {
	Save(ctx context.Context, key, code string, ttl time.Duration) error
	Consume(ctx context.Context, key string) (code string, exists bool, err error)
}

func CaptchaKey(key string) string {
	return "captcha:" + key
}

type RedisCaptchaStore struct {
	client *redis.Client
}

func NewRedisCaptchaStore(client *redis.Client) *RedisCaptchaStore {
	return &RedisCaptchaStore{client: client}
}

func (s *RedisCaptchaStore) Save(ctx context.Context, key, code string, ttl time.Duration) error {
	if s == nil || s.client == nil || key == "" {
		return auth.ErrStoreUnavailable
	}
	if err := s.client.Set(ctx, CaptchaKey(key), code, ttl).Err(); err != nil {
		return fmt.Errorf("%w: %v", auth.ErrStoreUnavailable, err)
	}
	return nil
}

func (s *RedisCaptchaStore) Consume(ctx context.Context, key string) (string, bool, error) {
	if s == nil || s.client == nil || key == "" {
		return "", false, auth.ErrStoreUnavailable
	}
	result, err := s.client.Eval(ctx, captchaConsumeScript, []string{CaptchaKey(key)}).Result()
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
	if !ok || value == "" {
		return "", false, nil
	}
	return value, true, nil
}

type CaptchaInput struct {
	PeerIP       string
	ForwardedFor string
}

type CaptchaResult struct {
	CaptchaKey    string `json:"captchaKey"`
	CaptchaBase64 string `json:"captchaBase64"`
}

// CreateCaptcha 执行 IP 限速、生成 4 位数字验证码并按 300 秒 TTL 写入 Redis。
func (s *Service) CreateCaptcha(ctx context.Context, input CaptchaInput) (CaptchaResult, error) {
	clientIP := auth.TrustedClientIP(input.PeerIP, input.ForwardedFor, s.trustedProxyIPs)
	if retry, err := s.enforceIPLimit(ctx, clientIP); err != nil {
		return CaptchaResult{}, err
	} else if retry > 0 {
		return CaptchaResult{}, rateLimitError(retry)
	}
	key, err := newCaptchaKey()
	if err != nil {
		return CaptchaResult{}, internalError(err)
	}
	code, err := randomCaptchaCode(CaptchaLength)
	if err != nil {
		return CaptchaResult{}, internalError(err)
	}
	if s.captchaStore == nil {
		return CaptchaResult{}, captchaUnavailableError()
	}
	if err := s.captchaStore.Save(ctx, key, code, CaptchaTTLSeconds*time.Second); err != nil {
		return CaptchaResult{}, captchaUnavailableError()
	}
	data, err := renderCaptchaPNG(key, code)
	if err != nil {
		return CaptchaResult{}, internalError(err)
	}
	return CaptchaResult{
		CaptchaKey:    key,
		CaptchaBase64: "data:image/png;base64," + base64.StdEncoding.EncodeToString(data),
	}, nil
}

func (s *Service) verifyCaptcha(ctx context.Context, key, code string) (bool, error) {
	if s.captchaStore == nil {
		return false, captchaUnavailableError()
	}
	stored, exists, err := s.captchaStore.Consume(ctx, key)
	if err != nil {
		return false, captchaUnavailableError()
	}
	if !exists {
		return false, nil
	}
	return equalFoldCaptcha(stored, code), nil
}

func (s *Service) rejectInvalidCaptcha(
	ctx context.Context,
	username, clientIP string,
) error {
	if retry, limitErr := s.enforceLimit(ctx, "failure", username, clientIP); limitErr != nil {
		return limitErr
	} else if retry > 0 {
		return rateLimitError(retry)
	}
	return httpapi.NewAPIError(401, httpapi.CodeError, messageCaptchaInvalid)
}

func (s *Service) enforceIPLimit(ctx context.Context, clientIP string) (int, error) {
	if s.limiter == nil {
		return 0, httpapi.NewAPIError(503, httpapi.CodeServiceUnavailable, messageLoginThrottleUnavailable)
	}
	retry, err := s.limiter.EnforceIPLimit(ctx, clientIP)
	if err != nil {
		return 0, httpapi.NewAPIError(503, httpapi.CodeServiceUnavailable, messageLoginThrottleUnavailable)
	}
	return retry, nil
}

func captchaUnavailableError() error {
	return httpapi.NewAPIError(503, httpapi.CodeServiceUnavailable, messageCaptchaUnavailable)
}

func renderCaptchaPNG(key, code string) ([]byte, error) {
	digits := make([]byte, len(code))
	for index := range code {
		digit := code[index]
		if digit < '0' || digit > '9' {
			return nil, fmt.Errorf("验证码字符非法: %q", code)
		}
		digits[index] = digit - '0'
	}
	image := captcha.NewImage(key, digits, captcha.StdWidth, captcha.StdHeight)
	var buffer bytes.Buffer
	if _, err := image.WriteTo(&buffer); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func randomCaptchaCode(length int) (string, error) {
	buffer := make([]byte, length)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	digits := make([]byte, length)
	for index, value := range buffer {
		digits[index] = '0' + value%10
	}
	return string(digits), nil
}

func newCaptchaKey() (string, error) {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	buffer[6] = (buffer[6] & 0x0f) | 0x40
	buffer[8] = (buffer[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(buffer)
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32], nil
}

func equalFoldCaptcha(stored, provided string) bool {
	if len(stored) != len(provided) {
		return false
	}
	return stringsEqualFoldASCII(stored, provided)
}

func stringsEqualFoldASCII(left, right string) bool {
	for index := 0; index < len(left); index++ {
		a, b := left[index], right[index]
		if a >= 'A' && a <= 'Z' {
			a += 'a' - 'A'
		}
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		if a != b {
			return false
		}
	}
	return true
}
