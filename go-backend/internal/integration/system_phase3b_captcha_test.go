//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/modules/oauth"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
)

type captchaResponseData struct {
	CaptchaKey    string `json:"captchaKey"`
	CaptchaBase64 string `json:"captchaBase64"`
}

func requestCaptcha(t *testing.T, env *phase3bEnvironment) captchaResponseData {
	t.Helper()
	response := env.request(t, http.MethodGet, "/api/v1/oauth/captcha/", "", nil)
	requireSuccessEnvelope(t, response)
	var data captchaResponseData
	if err := json.Unmarshal(response.Envelope.Data, &data); err != nil {
		t.Fatalf("decode captcha response: %v", err)
	}
	if data.CaptchaKey == "" || !strings.HasPrefix(data.CaptchaBase64, "data:image/png;base64,") {
		t.Fatalf("unexpected captcha response: %#v", data)
	}
	return data
}

func captchaCodeFromRedis(t *testing.T, env *phase3bEnvironment, key string) string {
	t.Helper()
	code, err := env.redisClient.Get(context.Background(), oauth.CaptchaKey(key)).Result()
	if err != nil {
		t.Fatalf("读取验证码 Redis 值失败: %v", err)
	}
	return code
}

func assertCaptchaImagePNG(t *testing.T, encoded string) {
	t.Helper()
	raw := strings.TrimPrefix(encoded, "data:image/png;base64,")
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		t.Fatalf("decode captcha base64: %v", err)
	}
	if len(decoded) < 8 || !bytes.Equal(decoded[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		t.Fatalf("captcha 不是有效 PNG: %v", decoded[:min(8, len(decoded))])
	}
	config, err := png.DecodeConfig(bytes.NewReader(decoded))
	if err != nil {
		t.Fatalf("decode captcha PNG config: %v", err)
	}
	if config.Width <= 0 || config.Height <= 0 {
		t.Fatalf("invalid captcha PNG dimensions: %dx%d", config.Width, config.Height)
	}
}

func TestPhase3BCaptchaPNGTTLAndAtomicConsume(t *testing.T) {
	env := newPhase3bEnvironment(t, phase3bOptions{CaptchaEnabled: true})
	data := requestCaptcha(t, env)
	assertCaptchaImagePNG(t, data.CaptchaBase64)
	ttl, err := env.redisClient.TTL(context.Background(), oauth.CaptchaKey(data.CaptchaKey)).Result()
	if err != nil {
		t.Fatalf("query captcha TTL: %v", err)
	}
	if ttl <= 0 || ttl > 300*time.Second {
		t.Fatalf("captcha TTL = %v, want (0, 300s]", ttl)
	}
	code := captchaCodeFromRedis(t, env, data.CaptchaKey)
	if len(code) != oauth.CaptchaLength {
		t.Fatalf("captcha length = %d, want %d", len(code), oauth.CaptchaLength)
	}
	const concurrency = 4
	start := make(chan struct{})
	results := make(chan integrationHTTPResponse, concurrency)
	var waitGroup sync.WaitGroup
	for index := 0; index < concurrency; index++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			<-start
			results <- env.passwordLogin(t, "admin", "123456", map[string]any{
				"captchaKey":  data.CaptchaKey,
				"captchaCode": code,
			})
		}()
	}
	close(start)
	waitGroup.Wait()
	close(results)
	successes := 0
	rejected := 0
	for response := range results {
		switch {
		case response.Status == http.StatusOK && response.Envelope.Code == httpapi.CodeSuccess:
			successes++
		case response.Status == http.StatusUnauthorized && response.Envelope.Code == httpapi.CodeError:
			rejected++
		default:
			t.Fatalf("unexpected concurrent captcha login response: status=%d body=%s", response.Status, string(response.Raw))
		}
	}
	if successes != 1 || rejected != concurrency-1 {
		t.Fatalf("concurrent captcha consumption successes=%d rejected=%d", successes, rejected)
	}
	if exists, err := env.redisClient.Exists(context.Background(), oauth.CaptchaKey(data.CaptchaKey)).Result(); err != nil || exists != 0 {
		t.Fatalf("captcha key should be consumed atomically: exists=%d err=%v", exists, err)
	}

	failed := requestCaptcha(t, env)
	failedCode := captchaCodeFromRedis(t, env, failed.CaptchaKey)
	wrongCode := "0000"
	if failedCode == wrongCode {
		wrongCode = "1111"
	}
	wrongResponse := env.passwordLogin(t, "admin", "123456", map[string]any{
		"captchaKey":  failed.CaptchaKey,
		"captchaCode": wrongCode,
	})
	requireErrorCode(t, wrongResponse, http.StatusUnauthorized, httpapi.CodeError, "")
	if exists, _ := env.redisClient.Exists(context.Background(), oauth.CaptchaKey(failed.CaptchaKey)).Result(); exists != 0 {
		t.Fatal("wrong captcha attempt must still consume the key")
	}
	replayResponse := env.passwordLogin(t, "admin", "123456", map[string]any{
		"captchaKey":  failed.CaptchaKey,
		"captchaCode": failedCode,
	})
	requireErrorCode(t, replayResponse, http.StatusUnauthorized, httpapi.CodeError, "")
}

func TestPhase3BCaptchaEnabledAndDisabledRules(t *testing.T) {
	enabledEnv := newPhase3bEnvironment(t, phase3bOptions{CaptchaEnabled: true})
	missing := enabledEnv.passwordLogin(t, "admin", "123456", nil)
	requireErrorCode(t, missing, http.StatusUnauthorized, httpapi.CodeError, "")
	partial := enabledEnv.passwordLogin(t, "admin", "123456", map[string]any{
		"captchaKey": "some-key",
	})
	requireErrorCode(t, partial, http.StatusUnauthorized, httpapi.CodeError, "")
	failureKey, _, _ := auth.RateLimitKeys("admin", "127.0.0.1")
	failures, err := enabledEnv.redisClient.ZCard(context.Background(), failureKey).Result()
	if err != nil || failures < 2 {
		t.Fatalf("captcha failures should be counted: failures=%d err=%v", failures, err)
	}
	snakeCase := enabledEnv.passwordLogin(t, "admin", "123456", map[string]any{
		"captcha_key":  "some-key",
		"captcha_code": "1234",
	})
	requireErrorCode(t, snakeCase, http.StatusUnauthorized, httpapi.CodeError, "")

	disabledEnv := newPhase3bEnvironment(t, phase3bOptions{})
	for _, extra := range []map[string]any{
		{"captchaKey": "half-key"},
		{"captchaCode": "1234"},
	} {
		response := disabledEnv.passwordLogin(t, "admin", "123456", extra)
		requireErrorCode(t, response, http.StatusUnauthorized, httpapi.CodeError, "")
	}
	plain := disabledEnv.passwordLogin(t, "admin", "123456", map[string]any{
		"captchaKey":  "",
		"captchaCode": "",
	})
	requireSuccessEnvelope(t, plain)
	captchaData := requestCaptcha(t, disabledEnv)
	code := captchaCodeFromRedis(t, disabledEnv, captchaData.CaptchaKey)
	withValid := disabledEnv.passwordLogin(t, "admin", "123456", map[string]any{
		"captchaKey":  captchaData.CaptchaKey,
		"captchaCode": code,
	})
	requireSuccessEnvelope(t, withValid)
}

type outageCaptchaStore struct{}

func (outageCaptchaStore) Save(context.Context, string, string, time.Duration) error {
	return auth.ErrStoreUnavailable
}

func (outageCaptchaStore) Consume(context.Context, string) (string, bool, error) {
	return "", false, auth.ErrStoreUnavailable
}

func TestPhase3BCaptchaRedisOutageReturns503(t *testing.T) {
	env := newPhase3bEnvironment(t, phase3bOptions{
		CaptchaEnabled: true,
		CaptchaStore:   outageCaptchaStore{},
	})
	captchaResponse := env.request(t, http.MethodGet, "/api/v1/oauth/captcha/", "", nil)
	requireErrorCode(t, captchaResponse, http.StatusServiceUnavailable, httpapi.CodeServiceUnavailable, "")
	loginResponse := env.passwordLogin(t, "admin", "123456", map[string]any{
		"captchaKey":  "key",
		"captchaCode": "1234",
	})
	requireErrorCode(t, loginResponse, http.StatusServiceUnavailable, httpapi.CodeServiceUnavailable, "")
	failureKey, _, _ := auth.RateLimitKeys("admin", "127.0.0.1")
	if failures, _ := env.redisClient.ZCard(context.Background(), failureKey).Result(); failures != 0 {
		t.Fatalf("Redis outage should not be counted as captcha failure: failures=%d", failures)
	}
}

func TestPhase3BCaptchaIPLimit(t *testing.T) {
	env := newPhase3bEnvironment(t, phase3bOptions{CaptchaEnabled: true})
	for index := 0; index < auth.IPAttemptLimit; index++ {
		response := env.request(t, http.MethodGet, "/api/v1/oauth/captcha/", "", nil)
		requireSuccessEnvelope(t, response)
	}
	limitedCaptcha := env.request(t, http.MethodGet, "/api/v1/oauth/captcha/", "", nil)
	requireErrorCode(t, limitedCaptcha, http.StatusTooManyRequests, httpapi.CodeRateLimit, "")
	if retry := limitedCaptcha.Header.Get("Retry-After"); retry == "" {
		t.Fatal("429 response must include Retry-After")
	}
	limitedLogin := env.passwordLogin(t, "admin", "123456", nil)
	requireErrorCode(t, limitedLogin, http.StatusTooManyRequests, httpapi.CodeRateLimit, "")
}
