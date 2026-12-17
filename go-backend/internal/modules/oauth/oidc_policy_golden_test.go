package oauth

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const goldenVectorCount = 130

func goldenFixturePaths() []string {
	return []string{
		"../../../../tests/fixtures/oidc_policy_golden.json",
		"../../../tests/fixtures/oidc_policy_golden.json",
	}
}

func loadGoldenFixture(t *testing.T) map[string]any {
	t.Helper()
	var raw []byte
	for _, candidate := range goldenFixturePaths() {
		data, err := os.ReadFile(filepath.Clean(candidate))
		if err == nil {
			raw = data
			break
		}
	}
	if raw == nil {
		t.Fatalf("读取 Golden JSON 失败: 尝试路径 %v", goldenFixturePaths())
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	var fixture any
	if err := decoder.Decode(&fixture); err != nil {
		t.Fatalf("解析 Golden JSON 失败: %v", err)
	}
	typed, ok := fixture.(map[string]any)
	if !ok {
		t.Fatal("Golden JSON 顶层必须为对象")
	}
	return typed
}

func resolveGoldenRefs(value any, jwks map[string]any) any {
	switch typed := value.(type) {
	case map[string]any:
		if len(typed) == 1 {
			if name, exists := typed["$jwks"]; exists {
				resolved, ok := jwks[name.(string)]
				if !ok {
					panic("未知 JWKS 引用: " + name.(string))
				}
				return resolved
			}
		}
		result := make(map[string]any, len(typed))
		for key, item := range typed {
			result[key] = resolveGoldenRefs(item, jwks)
		}
		return result
	case []any:
		result := make([]any, 0, len(typed))
		for _, item := range typed {
			result = append(result, resolveGoldenRefs(item, jwks))
		}
		return result
	default:
		return value
	}
}

func goldenArgMap(args map[string]any, key string) map[string]any {
	value, _ := args[key].(map[string]any)
	if value == nil {
		return map[string]any{}
	}
	return value
}

func goldenArgString(args map[string]any, key string) string {
	value, _ := args[key].(string)
	return value
}

func goldenArgBool(args map[string]any, key string) bool {
	value, _ := args[key].(bool)
	return value
}

func goldenProfileFromMap(value map[string]any) OIDCProfile {
	raw, _ := json.Marshal(value)
	var profile OIDCProfile
	_ = json.Unmarshal(raw, &profile)
	return profile
}

func goldenStringList(value any) []string {
	items, _ := value.([]any)
	result := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok {
			result = append(result, text)
		}
	}
	return result
}

func callGoldenFunction(function string, args map[string]any) (any, error) {
	switch function {
	case "sha256_hex":
		return sha256Hex(goldenArgString(args, "value")), nil
	case "state_key":
		return stateKey(goldenArgString(args, "state")), nil
	case "pkce_challenge":
		return pkceChallenge(goldenArgString(args, "code_verifier")), nil
	case "read_flow_record":
		return readFlowRecord(args["raw"], args["flow_secret"])
	case "normalized_scopes":
		return normalizedScopes(goldenArgString(args, "value")), nil
	case "settings_errors":
		return oidcSettingsErrors(
			goldenArgString(args, "issuer"),
			goldenArgString(args, "client_id"),
			goldenArgString(args, "redirect_uri"),
			goldenArgBool(args, "production"),
		), nil
	case "discovery_url":
		return discoveryURL(goldenArgString(args, "issuer")), nil
	case "signing_algorithms":
		return signingAlgorithms(goldenArgMap(args, "discovery")), nil
	case "validate_discovery":
		return validateDiscovery(args["document"], goldenArgString(args, "expected_issuer"))
	case "token_endpoint_auth_method":
		return tokenEndpointAuthMethod(
			goldenArgMap(args, "discovery"),
			goldenArgBool(args, "has_client_secret"),
		)
	case "authorization_url":
		return authorizationURL(
			goldenArgMap(args, "discovery"),
			goldenArgString(args, "client_id"),
			goldenArgString(args, "redirect_uri"),
			goldenArgString(args, "scopes"),
			goldenArgString(args, "state"),
			goldenArgString(args, "nonce"),
			goldenArgString(args, "code_verifier"),
		)
	case "token_request":
		requestURL, form, headers, err := tokenRequest(
			goldenArgMap(args, "discovery"),
			goldenArgString(args, "client_id"),
			goldenArgString(args, "client_secret"),
			goldenArgString(args, "redirect_uri"),
			goldenArgString(args, "code"),
			goldenArgString(args, "code_verifier"),
		)
		if err != nil {
			return nil, err
		}
		return [3]any{requestURL, form, headers}, nil
	case "id_token_from_response":
		return idTokenFromResponse(args["payload"])
	case "check_response_issuer":
		err := checkResponseIssuer(goldenArgMap(args, "discovery"), args["iss"])
		return nil, err
	case "verify_id_token":
		return verifyIDToken(
			goldenArgString(args, "id_token"),
			args["jwks"],
			goldenArgMap(args, "discovery"),
			goldenArgString(args, "client_id"),
			goldenArgString(args, "nonce"),
		)
	case "profile_from_claims":
		return profileFromClaims(goldenArgMap(args, "claims")), nil
	case "email_domain_allowed":
		return emailDomainAllowed(
			goldenProfileFromMap(goldenArgMap(args, "profile")),
			goldenStringList(args["allowed_domains"]),
		), nil
	case "is_acceptable_username":
		return isAcceptableUsername(goldenArgString(args, "value")), nil
	case "username_candidates":
		return usernameCandidates(
			goldenProfileFromMap(goldenArgMap(args, "profile")),
			goldenArgString(args, "issuer"),
		), nil
	case "end_session_url":
		return endSessionURL(
			goldenArgMap(args, "discovery"),
			goldenArgString(args, "post_logout_redirect_uri"),
		), nil
	default:
		return nil, errors.New("未知 Golden 函数: " + function)
	}
}

func classifyGoldenError(err error) string {
	if err == nil {
		return ""
	}
	var unknown *UnknownSigningKey
	if errors.As(err, &unknown) {
		return "unknown_signing_key"
	}
	var policyError *OidcError
	if errors.As(err, &policyError) {
		switch policyError.Message {
		case MessageFlowInvalid:
			return "flow_invalid"
		case MessageProviderFailed:
			return "provider_failed"
		}
	}
	return "unclassified:" + err.Error()
}

func normalizeJSONValue(t *testing.T, value any) any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal actual value %#v: %v", value, err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	var normalized any
	if err := decoder.Decode(&normalized); err != nil {
		t.Fatalf("decode normalized value %s: %v", string(raw), err)
	}
	return normalized
}

func goldenURLParts(t *testing.T, raw string) map[string]any {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse URL %q: %v", raw, err)
	}
	query, err := url.ParseQuery(parsed.RawQuery)
	if err != nil {
		t.Fatalf("parse URL query %q: %v", raw, err)
	}
	return map[string]any{
		"scheme":   parsed.Scheme,
		"netloc":   parsed.Host,
		"path":     parsed.Path,
		"query":    query,
		"fragment": parsed.Fragment,
	}
}

func assertGoldenURL(t *testing.T, caseID string, actual any, expected any) {
	t.Helper()
	if expected == nil {
		if actual == nil {
			return
		}
		if pointer, ok := actual.(*string); ok && pointer == nil {
			return
		}
		t.Fatalf("%s: 期望 null URL，实际 %#v", caseID, actual)
	}
	expectedText, ok := expected.(string)
	if !ok {
		t.Fatalf("%s: 期望 URL 字符串，实际期望值 %#v", caseID, expected)
	}
	var actualText string
	switch typed := actual.(type) {
	case string:
		actualText = typed
	case *string:
		if typed == nil {
			t.Fatalf("%s: 期望 URL %q，实际 nil", caseID, expectedText)
		}
		actualText = *typed
	default:
		t.Fatalf("%s: 期望 URL 字符串，实际 %#v", caseID, actual)
	}
	if !reflect.DeepEqual(
		normalizeJSONValue(t, goldenURLParts(t, actualText)),
		normalizeJSONValue(t, goldenURLParts(t, expectedText)),
	) {
		t.Fatalf("%s: URL 不匹配\n期望 %s\n实际 %s", caseID, expectedText, actualText)
	}
}

func assertGoldenResult(t *testing.T, caseID, function string, actual any, expected any) {
	t.Helper()
	switch function {
	case "authorization_url", "discovery_url", "end_session_url":
		assertGoldenURL(t, caseID, actual, expected)
		return
	case "token_request":
		actualTuple, ok := actual.([3]any)
		if !ok {
			t.Fatalf("%s: token_request 返回格式错误: %#v", caseID, actual)
		}
		expectedList, ok := expected.([]any)
		if !ok || len(expectedList) != 3 {
			t.Fatalf("%s: token_request 期望格式错误: %#v", caseID, expected)
		}
		assertGoldenURL(t, caseID, actualTuple[0], expectedList[0])
		if !reflect.DeepEqual(
			normalizeJSONValue(t, actualTuple[1]),
			normalizeJSONValue(t, expectedList[1]),
		) {
			t.Fatalf("%s: token_request form 不匹配\n期望 %#v\n实际 %#v", caseID, expectedList[1], actualTuple[1])
		}
		if !reflect.DeepEqual(
			normalizeJSONValue(t, actualTuple[2]),
			normalizeJSONValue(t, expectedList[2]),
		) {
			t.Fatalf("%s: token_request headers 不匹配\n期望 %#v\n实际 %#v", caseID, expectedList[2], actualTuple[2])
		}
		return
	}
	if !reflect.DeepEqual(normalizeJSONValue(t, actual), normalizeJSONValue(t, expected)) {
		t.Fatalf("%s: 结果不匹配\n期望 %#v\n实际 %#v", caseID, expected, actual)
	}
}

func TestOIDCPolicyGoldenVectors(t *testing.T) {
	fixture := loadGoldenFixture(t)
	version, ok := fixture["version"].(json.Number)
	if !ok || version.String() != "1" {
		t.Fatalf("Golden fixture version 必须为 1: %#v", fixture["version"])
	}
	nowNumber, ok := fixture["now"].(json.Number)
	if !ok {
		t.Fatalf("Golden fixture now 必须为数字: %#v", fixture["now"])
	}
	nowFloat, err := nowNumber.Float64()
	if err != nil {
		t.Fatalf("Golden fixture now 解析失败: %v", err)
	}
	fixtureNow := time.Unix(int64(nowFloat), 0).UTC()
	originalNow := oidcNow
	oidcNow = func() time.Time { return fixtureNow }
	defer func() { oidcNow = originalNow }()

	jwks, ok := fixture["jwks"].(map[string]any)
	if !ok {
		t.Fatal("Golden fixture 缺少 jwks")
	}
	cases, ok := fixture["cases"].([]any)
	if !ok {
		t.Fatal("Golden fixture 缺少 cases")
	}
	if len(cases) != goldenVectorCount {
		t.Fatalf("Golden fixture case 数量 = %d, want %d", len(cases), goldenVectorCount)
	}
	executed := 0
	for _, rawCase := range cases {
		caseMap, ok := rawCase.(map[string]any)
		if !ok {
			t.Fatal("Golden case 必须为对象")
		}
		caseID, ok := caseMap["id"].(string)
		if !ok || caseID == "" {
			t.Fatal("Golden case 缺少 id")
		}
		function, ok := caseMap["function"].(string)
		if !ok || function == "" {
			t.Fatalf("%s: 缺少 function", caseID)
		}
		args, ok := caseMap["args"].(map[string]any)
		if !ok {
			t.Fatalf("%s: args 必须为对象", caseID)
		}
		resolvedArgs, ok := resolveGoldenRefs(args, jwks).(map[string]any)
		if !ok {
			t.Fatalf("%s: 解析 args 失败", caseID)
		}
		expected, hasExpect := caseMap["expect"]
		expectedErrorRaw, hasError := caseMap["error"]
		if hasExpect == hasError {
			t.Fatalf("%s: 必须且只能提供 expect 或 error", caseID)
		}
		actual, callErr := callGoldenFunction(function, resolvedArgs)
		executed++
		if hasError {
			expectedError, ok := expectedErrorRaw.(string)
			if !ok {
				t.Fatalf("%s: 错误分类必须为字符串", caseID)
			}
			if callErr == nil {
				t.Fatalf("%s: 期望错误 %s，实际返回 %#v", caseID, expectedError, actual)
			}
			actualError := classifyGoldenError(callErr)
			if actualError != expectedError {
				t.Fatalf("%s: 期望错误 %s，实际错误 %s (%v)", caseID, expectedError, actualError, callErr)
			}
			continue
		}
		if callErr != nil {
			t.Fatalf("%s: 期望成功，实际抛出 %s: %v", caseID, classifyGoldenError(callErr), callErr)
		}
		assertGoldenResult(t, caseID, function, actual, expected)
	}
	if executed != goldenVectorCount {
		t.Fatalf("Golden 实际执行向量数 = %d, want %d", executed, goldenVectorCount)
	}
	t.Logf("OIDC Golden JSON 向量全部通过: %d/%d", executed, goldenVectorCount)
}
