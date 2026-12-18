package files

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/media"
	"github.com/go-chi/chi/v5"
)

func TestFilesServiceDefaultsAndBoundedUpload(t *testing.T) {
	defaultService := NewService(ServiceConfig{})
	if defaultService.MediaRoot() != "./media" || defaultService.MaxUploadSize() != 10*1024*1024 {
		t.Fatalf("unexpected defaults: root=%q max=%d", defaultService.MediaRoot(), defaultService.MaxUploadSize())
	}
	root := t.TempDir()
	service := NewService(ServiceConfig{MediaRoot: root, MaxUploadSize: 32})
	relativePath, err := service.SaveUpload(strings.NewReader("file content"), "My File.txt", 7)
	if err != nil {
		t.Fatalf("SaveUpload() error = %v", err)
	}
	if !strings.HasPrefix(relativePath, "files/7/") || !strings.HasSuffix(relativePath, ".txt") {
		t.Fatalf("unexpected relative path: %s", relativePath)
	}
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relativePath)))
	if err != nil || string(content) != "file content" {
		t.Fatalf("saved file = %q, err=%v", string(content), err)
	}
	_, err = service.SaveUpload(strings.NewReader(strings.Repeat("x", 33)), "big.txt", 7)
	var tooLarge *media.FileTooLargeError
	if !errors.As(err, &tooLarge) {
		t.Fatalf("expected FileTooLargeError, got %v", err)
	}
}

type staticAuthenticator struct{}

func (staticAuthenticator) Authenticate(context.Context, string) (auth.AuthContext, error) {
	return auth.AuthContext{
		Principal: auth.Principal{ID: 7, Username: "uploader", IsActive: 1},
	}, nil
}

func TestUploadReturnsAbsoluteURLForAllowedHostAndRejectsForgedHost(t *testing.T) {
	root := t.TempDir()
	service := NewService(ServiceConfig{MediaRoot: root, MaxUploadSize: 1024})
	router := chi.NewRouter()
	router.Use(httpapi.AllowedHosts([]string{"internal"}))
	NewHandler(service, staticAuthenticator{}).RegisterRoutes(httpapi.NewRouteRegistry(router))
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	part, err := writer.CreateFormFile("file", "contract.txt")
	if err != nil {
		t.Fatalf("CreateFormFile() error = %v", err)
	}
	if _, err := part.Write([]byte("file content")); err != nil {
		t.Fatalf("write part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "http://internal/api/v1/files/", &buffer)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("Authorization", "Bearer token")
	request.Host = "internal"
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("upload status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Code int            `json:"code"`
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode upload response: %v", err)
	}
	path, _ := payload.Data["path"].(string)
	if path == "" || payload.Data["url"] != "http://internal/media/"+path {
		t.Fatalf("unexpected upload url: %#v", payload.Data)
	}
	forgedRequest := httptest.NewRequest(http.MethodPost, "http://evil.example/api/v1/files/", &buffer)
	forgedRequest.Header.Set("Content-Type", writer.FormDataContentType())
	forgedRequest.Header.Set("Authorization", "Bearer token")
	forgedRequest.Host = "evil.example"
	forgedRecorder := httptest.NewRecorder()
	router.ServeHTTP(forgedRecorder, forgedRequest)
	if forgedRecorder.Code != http.StatusBadRequest {
		t.Fatalf("forged upload Host status = %d body=%s", forgedRecorder.Code, forgedRecorder.Body.String())
	}
}

func TestUploadAbsoluteMediaURLSchemeFollowsTrustedProxyProto(t *testing.T) {
	cases := []struct {
		name           string
		trustedProxies string
		remoteAddr     string
		forwardedProto string
		wantPrefix     string
	}{
		{
			name:           "trusted proxy https",
			trustedProxies: "10.0.0.0/8",
			remoteAddr:     "10.1.2.3:5555",
			forwardedProto: "https",
			wantPrefix:     "https://internal/media/",
		},
		{
			name:           "trusted proxy multiple values",
			trustedProxies: "10.0.0.0/8",
			remoteAddr:     "10.1.2.3:5555",
			forwardedProto: "https, http",
			wantPrefix:     "https://internal/media/",
		},
		{
			name:           "trusted proxy http",
			trustedProxies: "10.0.0.0/8",
			remoteAddr:     "10.1.2.3:5555",
			forwardedProto: "http",
			wantPrefix:     "http://internal/media/",
		},
		{
			name:           "untrusted proxy ignores https",
			trustedProxies: "10.0.0.0/8",
			remoteAddr:     "203.0.113.5:5555",
			forwardedProto: "https",
			wantPrefix:     "http://internal/media/",
		},
		{
			name:           "unconfigured trusted proxies ignores https",
			trustedProxies: "",
			remoteAddr:     "10.1.2.3:5555",
			forwardedProto: "https",
			wantPrefix:     "http://internal/media/",
		},
		{
			name:           "invalid forwarded proto falls back to http",
			trustedProxies: "10.0.0.0/8",
			remoteAddr:     "10.1.2.3:5555",
			forwardedProto: "javascript",
			wantPrefix:     "http://internal/media/",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			root := t.TempDir()
			service := NewService(ServiceConfig{MediaRoot: root, MaxUploadSize: 1024})
			router := chi.NewRouter()
			router.Use(httpapi.AllowedHosts([]string{"internal"}))
			NewHandler(service, staticAuthenticator{}).
				WithTrustedProxyIPs(testCase.trustedProxies).
				RegisterRoutes(httpapi.NewRouteRegistry(router))

			var buffer bytes.Buffer
			writer := multipart.NewWriter(&buffer)
			part, err := writer.CreateFormFile("file", "scheme.txt")
			if err != nil {
				t.Fatalf("CreateFormFile() error = %v", err)
			}
			if _, err := part.Write([]byte("scheme content")); err != nil {
				t.Fatalf("write part: %v", err)
			}
			if err := writer.Close(); err != nil {
				t.Fatalf("close multipart: %v", err)
			}
			request := httptest.NewRequest(http.MethodPost, "http://internal/api/v1/files/", &buffer)
			request.Header.Set("Content-Type", writer.FormDataContentType())
			request.Header.Set("Authorization", "Bearer token")
			request.Header.Set("X-Forwarded-Proto", testCase.forwardedProto)
			request.Host = "internal"
			request.RemoteAddr = testCase.remoteAddr
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusOK {
				t.Fatalf("upload status = %d body=%s", recorder.Code, recorder.Body.String())
			}
			var payload struct {
				Data map[string]any `json:"data"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode upload response: %v", err)
			}
			path, _ := payload.Data["path"].(string)
			if path == "" || payload.Data["url"] != testCase.wantPrefix+path {
				t.Fatalf("upload url = %#v, want prefix %q", payload.Data, testCase.wantPrefix)
			}
		})
	}
}
