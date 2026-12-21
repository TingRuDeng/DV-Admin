package system

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
)

func requireUnprocessableAPIError(t *testing.T, err error) {
	t.Helper()
	var apiErr *httpapi.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("error = %v, want HTTP 422 APIError", err)
	}
}

func assertInt32PtrValue(t *testing.T, label string, got *int32, want int32) {
	t.Helper()
	if got == nil || *got != want {
		t.Fatalf("%s = %v, want %d", label, got, want)
	}
}

func TestParseUserListParamsRoleIDAliases(t *testing.T) {
	cases := []struct {
		name  string
		query string
		want  int32
	}{
		{"camelCase", "roleId=12", 12},
		{"snake_case", "role_id=13", 13},
		{"camelCase takes precedence", "role_id=13&roleId=14", 14},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(
				http.MethodGet,
				"/api/v1/system/users/?"+testCase.query,
				nil,
			)
			params, err := parseUserListParams(request)
			if err != nil {
				t.Fatalf("parseUserListParams() error = %v", err)
			}
			assertInt32PtrValue(t, "RoleID", params.RoleID, testCase.want)
		})
	}

	for _, query := range []string{"roleId=abc", "role_id=abc", "roleId=", "role_id="} {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/system/users/?"+query, nil)
		if _, err := parseUserListParams(request); err == nil {
			t.Fatalf("query %q should be rejected", query)
		} else {
			requireUnprocessableAPIError(t, err)
		}
	}

	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/system/users/?search=alice&isActive=0&deptId=7&roleId=9&ordering=-id",
		nil,
	)
	params, err := parseUserListParams(request)
	if err != nil {
		t.Fatalf("parseUserListParams() error = %v", err)
	}
	if params.Search != "alice" || params.Ordering != "-id" {
		t.Fatalf("unexpected params = %#v", params)
	}
	assertInt32PtrValue(t, "IsActive", params.IsActive, 0)
	assertInt32PtrValue(t, "DeptID", params.DeptID, 7)
	assertInt32PtrValue(t, "RoleID", params.RoleID, 9)
}

func TestParseExportUserFiltersRoleIDQueryAndBody(t *testing.T) {
	handler := &Handler{}

	for query, want := range map[string]int32{
		"roleId=21":            21,
		"role_id=22":           22,
		"role_id=23&roleId=24": 24,
	} {
		request := httptest.NewRequest(
			http.MethodPost,
			"/api/v1/system/users/export/?"+query,
			nil,
		)
		params, err := handler.parseExportUserFilters(request)
		if err != nil {
			t.Fatalf("query %q error = %v", query, err)
		}
		assertInt32PtrValue(t, "RoleID", params.RoleID, want)
	}

	for _, query := range []string{"roleId=abc", "role_id=abc", "roleId=", "role_id="} {
		request := httptest.NewRequest(
			http.MethodPost,
			"/api/v1/system/users/export/?"+query,
			nil,
		)
		if _, err := handler.parseExportUserFilters(request); err == nil {
			t.Fatalf("query %q should be rejected", query)
		} else {
			requireUnprocessableAPIError(t, err)
		}
	}

	for body, want := range map[string]int32{
		`{"roleId":31}`:              31,
		`{"role_id":32}`:             32,
		`{"roleId":33,"role_id":34}`: 33,
	} {
		request := httptest.NewRequest(
			http.MethodPost,
			"/api/v1/system/users/export/?roleId=30",
			strings.NewReader(body),
		)
		request.Header.Set("Content-Type", "application/json")
		params, err := handler.parseExportUserFilters(request)
		if err != nil {
			t.Fatalf("body %s error = %v", body, err)
		}
		assertInt32PtrValue(t, "RoleID", params.RoleID, want)
	}

	invalidBody := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/system/users/export/",
		strings.NewReader(`{"roleId":"abc"}`),
	)
	invalidBody.Header.Set("Content-Type", "application/json")
	if _, err := handler.parseExportUserFilters(invalidBody); err == nil {
		t.Fatal("invalid JSON roleId should be rejected")
	} else {
		requireUnprocessableAPIError(t, err)
	}

	for _, body := range []string{
		`{"roleId":true}`,
		`{"roleId":"1.5"}`,
		`{"roleId":1.5}`,
		`{"roleId":""}`,
	} {
		request := httptest.NewRequest(
			http.MethodPost,
			"/api/v1/system/users/export/",
			strings.NewReader(body),
		)
		request.Header.Set("Content-Type", "application/json")
		if _, err := handler.parseExportUserFilters(request); err == nil {
			t.Fatalf("invalid body %s should be rejected", body)
		} else {
			requireUnprocessableAPIError(t, err)
		}
	}

	for _, body := range []string{`null`, `{"roleId":null}`, `{"role_id":null}`} {
		request := httptest.NewRequest(
			http.MethodPost,
			"/api/v1/system/users/export/?roleId=30",
			strings.NewReader(body),
		)
		request.Header.Set("Content-Type", "application/json")
		params, err := handler.parseExportUserFilters(request)
		if err != nil {
			t.Fatalf("null body %s error = %v", body, err)
		}
		assertInt32PtrValue(t, "RoleID", params.RoleID, 30)
	}

	invalidQueryValidBody := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/system/users/export/?roleId=abc",
		strings.NewReader(`{"roleId":31}`),
	)
	invalidQueryValidBody.Header.Set("Content-Type", "application/json")
	if _, err := handler.parseExportUserFilters(invalidQueryValidBody); err == nil {
		t.Fatal("invalid query roleId must not be masked by valid body")
	} else {
		requireUnprocessableAPIError(t, err)
	}
}
