package information

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/db/sqlcgen"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
)

func TestInformationDefaultsAndAvatarNormalization(t *testing.T) {
	service := NewService(nil, nil, ServiceConfig{})
	if service.config.PasswordMinLength != 15 || service.config.PasswordMaxLength != 128 ||
		service.config.RefreshTokenTTL != 7*24*time.Hour || service.config.MediaRoot != "./media" {
		t.Fatalf("unexpected defaults: %#v", service.config)
	}
	policy := service.PasswordPolicy()
	if policy.MinLength != 15 || policy.MaxLength != 128 {
		t.Fatalf("password policy = %#v", policy)
	}
	cases := map[string]string{
		"":                    "",
		"http://cdn/a.png":    "http://cdn/a.png",
		"/media/avatar/a.png": "/media/avatar/a.png",
		"avatar/default.png":  "/media/avatar/default.png",
		"avatar_7_test.png":   "/media/avatar/avatar_7_test.png",
	}
	for input, expected := range cases {
		if actual := normalizeAvatar(input); actual != expected {
			t.Fatalf("normalizeAvatar(%q) = %q, want %q", input, actual, expected)
		}
	}
}

func TestActiveRoleCodesCollection(t *testing.T) {
	code := func(value string) *string { return &value }
	roles := []sqlcgen.ListUserRolesWithCodeByUserIDRow{
		{ID: 1, Name: "管理员", Code: code("ADMIN"), Status: 1},
		{ID: 2, Name: "禁用角色", Code: code("DISABLED"), Status: 0},
		{ID: 3, Name: "访客", Code: nil, Status: 1},
		{ID: 4, Name: "重复角色", Code: code("ADMIN"), Status: 1},
		{ID: 5, Name: "伪 ROOT", Code: code("ROOT"), Status: 1},
	}
	codes := collectActiveRoleCodes(roles, false)
	if len(codes) != 2 || codes[0] != "ADMIN" || codes[1] != "访客" {
		t.Fatalf("role codes = %#v", codes)
	}
	rootCodes := collectActiveRoleCodes(roles, true)
	if len(rootCodes) != 3 || rootCodes[2] != "ROOT" {
		t.Fatalf("superuser role codes = %#v", rootCodes)
	}
}

func TestAvatarValidationRejectsBeforePersistence(t *testing.T) {
	root := t.TempDir()
	service := NewService(nil, failingStateStore{}, ServiceConfig{MediaRoot: root})
	cases := []struct {
		name        string
		filename    string
		contentType string
		content     []byte
	}{
		{"empty filename", "", "image/png", []byte("x")},
		{"bad mime", "a.png", "text/plain", []byte("x")},
		{"unsupported extension", "a.svg", "image/svg+xml", []byte("<svg/>")},
		{"spoof content", "a.png", "image/png", []byte("not an image")},
		{"empty content", "a.png", "image/png", nil},
	}
	for _, testCase := range cases {
		if _, err := service.ChangeAvatar(
			context.Background(),
			1,
			testCase.filename,
			testCase.contentType,
			testCase.content,
		); err == nil {
			t.Fatalf("case %s should be rejected", testCase.name)
		}
	}
	if err := service.ValidateNewPassword("short"); err == nil {
		t.Fatal("short password should be rejected by policy")
	}
}

func TestUpdateProfileRejectsInvalidGender(t *testing.T) {
	service := NewService(nil, nil, ServiceConfig{})
	for _, invalid := range []int32{-1, 3, 99} {
		value := invalid
		_, err := service.UpdateProfile(context.Background(), 1, UpdateProfileInput{Gender: &value})
		var apiError *httpapi.APIError
		if !errors.As(err, &apiError) || apiError.StatusCode != 400 || apiError.Code != 400 {
			t.Fatalf("gender %d should return 400 validation error, got %v", invalid, err)
		}
	}
}

type failingStateStore struct{}

func (failingStateStore) IsAccessRevoked(context.Context, string) (bool, error) {
	return false, nil
}

func (failingStateStore) RevokeAccess(context.Context, string, int64) error {
	return nil
}

func (failingStateStore) ConsumeRefresh(context.Context, string, int64) (bool, error) {
	return false, nil
}

func (failingStateStore) RevokeAllUserTokens(context.Context, int32, time.Time, time.Duration) error {
	return nil
}

func (failingStateStore) IsUserRevoked(context.Context, int32, time.Time) (bool, error) {
	return false, nil
}
