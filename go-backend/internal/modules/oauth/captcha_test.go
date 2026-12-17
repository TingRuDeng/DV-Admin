package oauth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
)

type memoryCaptchaStore struct {
	mu   sync.Mutex
	data map[string]string
	err  error
}

func newMemoryCaptchaStore() *memoryCaptchaStore {
	return &memoryCaptchaStore{data: map[string]string{}}
}

func (s *memoryCaptchaStore) Save(_ context.Context, key, code string, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	s.data[key] = code
	return nil
}

func (s *memoryCaptchaStore) Consume(_ context.Context, key string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return "", false, s.err
	}
	value, exists := s.data[key]
	if !exists {
		return "", false, nil
	}
	delete(s.data, key)
	return value, true, nil
}

func TestCaptchaGenerationAndPNGFormat(t *testing.T) {
	for index := 0; index < 20; index++ {
		code, err := randomCaptchaCode(CaptchaLength)
		if err != nil {
			t.Fatalf("randomCaptchaCode() error = %v", err)
		}
		if len(code) != CaptchaLength || !regexp.MustCompile(`^[0-9]+$`).MatchString(code) {
			t.Fatalf("generated captcha code invalid: %q", code)
		}
		key, err := newCaptchaKey()
		if err != nil {
			t.Fatalf("newCaptchaKey() error = %v", err)
		}
		if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(key) {
			t.Fatalf("captcha key is not UUID v4: %q", key)
		}
		data, err := renderCaptchaPNG(key, code)
		if err != nil {
			t.Fatalf("renderCaptchaPNG() error = %v", err)
		}
		config, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("decode PNG: %v", err)
		}
		if config.Width <= 0 || config.Height <= 0 {
			t.Fatalf("invalid PNG dimensions: %dx%d", config.Width, config.Height)
		}
	}
	if CaptchaKey("abc") != "captcha:abc" {
		t.Fatalf("CaptchaKey() = %q", CaptchaKey("abc"))
	}
}

func TestCaptchaLoginRulesWithMemoryStore(t *testing.T) {
	newService := func(enabled bool, store CaptchaStore) (*Service, *fakeLimiter) {
		limiter := newFakeLimiter()
		return &Service{
			limiter:        limiter,
			captchaEnabled: enabled,
			captchaStore:   store,
		}, limiter
	}
	store := newMemoryCaptchaStore()
	service, limiter := newService(true, store)
	if err := service.checkLoginCaptcha(context.Background(), LoginInput{}, "127.0.0.1"); err == nil {
		t.Fatal("enabled captcha must reject missing fields")
	} else {
		var apiError *httpapi.APIError
		if !errors.As(err, &apiError) || apiError.StatusCode != 401 || apiError.Code != httpapi.CodeError {
			t.Fatalf("unexpected missing captcha error: %v", err)
		}
	}
	if last := limiter.lastCall(); last.action != "failure" || last.username != "" {
		t.Fatalf("missing captcha must count failure: %#v", last)
	}
	if err := store.Save(context.Background(), "key-1", "1234", 300*time.Second); err != nil {
		t.Fatalf("save captcha: %v", err)
	}
	if err := service.checkLoginCaptcha(context.Background(), LoginInput{
		CaptchaKey: "key-1", CaptchaCode: "1234",
	}, "127.0.0.1"); err != nil {
		t.Fatalf("valid captcha rejected: %v", err)
	}
	if err := service.checkLoginCaptcha(context.Background(), LoginInput{
		CaptchaKey: "key-1", CaptchaCode: "1234",
	}, "127.0.0.1"); err == nil {
		t.Fatal("consumed captcha must be rejected on replay")
	}
	if err := store.Save(context.Background(), "key-2", "5678", 300*time.Second); err != nil {
		t.Fatalf("save captcha: %v", err)
	}
	if err := service.checkLoginCaptcha(context.Background(), LoginInput{
		CaptchaKey: "key-2", CaptchaCode: "5678",
	}, "127.0.0.1"); err != nil {
		t.Fatalf("captcha should be case-insensitive and valid: %v", err)
	}

	disabledStore := newMemoryCaptchaStore()
	disabled, _ := newService(false, disabledStore)
	if err := disabled.checkLoginCaptcha(context.Background(), LoginInput{}, "127.0.0.1"); err != nil {
		t.Fatalf("disabled captcha with no fields should pass: %v", err)
	}
	if err := disabled.checkLoginCaptcha(context.Background(), LoginInput{CaptchaKey: "only-key"}, "127.0.0.1"); err == nil {
		t.Fatal("disabled captcha with half-filled key must be rejected")
	}
	if err := disabled.checkLoginCaptcha(context.Background(), LoginInput{CaptchaCode: "1234"}, "127.0.0.1"); err == nil {
		t.Fatal("disabled captcha with half-filled code must be rejected")
	}
	_ = disabledStore.Save(context.Background(), "key-3", "4321", 300*time.Second)
	if err := disabled.checkLoginCaptcha(context.Background(), LoginInput{
		CaptchaKey: "key-3", CaptchaCode: "4321",
	}, "127.0.0.1"); err != nil {
		t.Fatalf("disabled captcha with full fields should verify: %v", err)
	}

	outageStore := newMemoryCaptchaStore()
	outageStore.err = auth.ErrStoreUnavailable
	outage, _ := newService(true, outageStore)
	err := outage.checkLoginCaptcha(context.Background(), LoginInput{
		CaptchaKey: "key", CaptchaCode: "1234",
	}, "127.0.0.1")
	var apiError *httpapi.APIError
	if !errors.As(err, &apiError) || apiError.StatusCode != 503 || apiError.Code != httpapi.CodeServiceUnavailable {
		t.Fatalf("captcha store outage must return 503, got %v", err)
	}
}

func TestParseOIDCLoginCallbackValidation(t *testing.T) {
	valid := `{"authorizationCode":"code-1","state":"state-1","flowSecret":"secret-1"}`
	callback, err := parseOIDCLoginCallback([]byte(valid))
	if err != nil {
		t.Fatalf("valid callback rejected: %v", err)
	}
	if callback.AuthorizationCode != "code-1" || callback.State != "state-1" ||
		callback.FlowSecret != "secret-1" || callback.Iss != "" {
		t.Fatalf("unexpected callback: %#v", callback)
	}
	withIss := `{"authorizationCode":"c","state":"s","flowSecret":"f","iss":"https://idp"}`
	callback, err = parseOIDCLoginCallback([]byte(withIss))
	if err != nil || callback.Iss != "https://idp" {
		t.Fatalf("iss callback = %#v, %v", callback, err)
	}
	long := strings.Repeat("s", oidcCallbackFieldMaxLength+1)
	invalidPayloads := []string{
		"",
		"{}",
		`{"authorizationCode":"c","state":"s","flowSecret":12345}`,
		`{"authorizationCode":"c","state":"` + long + `","flowSecret":"f"}`,
		`{"authorizationCode":"c","state":"s","flowSecret":"f","iss":42}`,
		`{"authorizationCode":"c","state":"s","flowSecret":"f"} trailing`,
		"{}",
		`null`,
		`[]`,
		`"text"`,
	}
	for _, payload := range invalidPayloads {
		if _, err := parseOIDCLoginCallback([]byte(payload)); err == nil {
			t.Fatalf("invalid callback payload accepted: %q", payload)
		}
	}
	nullIss := `{"authorizationCode":"c","state":"s","flowSecret":"f","iss":null}`
	if _, err := parseOIDCLoginCallback([]byte(nullIss)); err != nil {
		t.Fatalf("null iss should be accepted: %v", err)
	}
	data, _ := json.Marshal(callback)
	if !strings.Contains(string(data), "https://idp") {
		t.Fatalf("unexpected callback marshal: %s", string(data))
	}
}
