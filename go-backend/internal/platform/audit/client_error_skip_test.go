package audit

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestClientErrorReportPathSkipsAuditPersistenceAndKeepsRequestID(t *testing.T) {
	for _, path := range []string{"/api/v1/system/client-errors/", "/api/v1/system/client-errors"} {
		t.Run(path, func(t *testing.T) {
			sink := &recordingSink{}
			middleware := Middleware(sink, Options{
				Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
			})
			seenBody := ""
			seenRequestID := ""
			router := chi.NewRouter()
			router.With(middleware).Post(path, func(writer http.ResponseWriter, request *http.Request) {
				raw, err := io.ReadAll(request.Body)
				if err != nil {
					t.Fatalf("handler read body: %v", err)
				}
				seenBody = string(raw)
				seenRequestID = RequestID(request.Context())
				writer.WriteHeader(http.StatusAccepted)
				_, _ = writer.Write([]byte(`{"accepted":true}`))
			})
			body := `{"kind":"vue_error","message":"boom"}`
			request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("X-Request-ID", "client-error-request-id")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusAccepted || seenBody != body {
				t.Fatalf("response=%d body=%q", response.Code, seenBody)
			}
			if seenRequestID != "client-error-request-id" {
				t.Fatalf("context request id = %q", seenRequestID)
			}
			if response.Header().Get("X-Request-ID") != "client-error-request-id" {
				t.Fatalf("X-Request-ID = %q", response.Header().Get("X-Request-ID"))
			}
			if entries := sink.snapshot(); len(entries) != 0 {
				encoded, _ := json.Marshal(entries)
				t.Fatalf("client error report must not persist audit entries: %s", encoded)
			}
		})
	}
}
