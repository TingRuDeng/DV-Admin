package oauth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	jose "github.com/go-jose/go-jose/v4"
)

const (
	StateTTLSeconds      = 600
	HTTPTimeoutSeconds   = 5
	MetadataCacheSeconds = 3600
	ClockSkewSeconds     = 60
	StateKeyPrefix       = "oidc:state:"
	DefaultScopes        = "openid profile email"
	IssuerMaxLength      = 255
	SubjectMaxLength     = 255
	EmailMaxLength       = 254
	NameMaxLength        = 20
	UsernameMaxLength    = 150

	MessageDisabled         = "未启用单点登录"
	MessageFlowInvalid      = "登录状态无效或已过期，请重新发起单点登录"
	MessageProviderFailed   = "身份提供方校验失败"
	MessageNotProvisioned   = "该账号未开通，请联系管理员"
	MessageEmailAmbiguous   = "该邮箱对应多个本地账号，请联系管理员"
	MessageUserDisabled     = "用户已被禁用，请联系管理员"
	MessageStateUnavailable = "单点登录暂不可用，请稍后重试"
)

var (
	supportedSigningAlgorithms = []string{"RS256", "ES256", "PS256"}
	oidcSettingSeparator       = regexp.MustCompile(`[\s,]+`)
	usernamePattern            = regexp.MustCompile(`^[\p{L}\p{N}_.@+\-]+$`)
	mobilePattern              = regexp.MustCompile(`^1[3-9][0-9]{9}$`)
	oidcNow                    = time.Now
)

// OidcError 是可返回给调用方的单点登录策略错误。
type OidcError struct {
	Message string
}

func (e *OidcError) Error() string {
	return e.Message
}

// UnknownSigningKey 表示 ID Token 的 kid 不在当前 JWKS 中，需要强制刷新一次 JWKS。
type UnknownSigningKey struct {
	OidcError
}

func newOidcError() *OidcError {
	return &OidcError{Message: MessageProviderFailed}
}

func newFlowInvalidError() *OidcError {
	return &OidcError{Message: MessageFlowInvalid}
}

func randomSecret() (string, error) {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}

func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func pkceChallenge(codeVerifier string) string {
	sum := sha256.Sum256([]byte(codeVerifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func stateKey(state string) string {
	return StateKeyPrefix + sha256Hex(state)
}

type OIDCFlowRecord struct {
	Nonce          string `json:"nonce"`
	CodeVerifier   string `json:"codeVerifier"`
	FlowSecretHash string `json:"flowSecretHash"`
}

type OIDCFlow struct {
	State        string
	Nonce        string
	CodeVerifier string
	FlowSecret   string
	Record       string
}

// startFlow 生成一次登录流程的随机值；record 存入 Redis，flowSecret 只返回给发起方。
func startFlow() (OIDCFlow, error) {
	state, err := randomSecret()
	if err != nil {
		return OIDCFlow{}, err
	}
	nonce, err := randomSecret()
	if err != nil {
		return OIDCFlow{}, err
	}
	codeVerifier, err := randomSecret()
	if err != nil {
		return OIDCFlow{}, err
	}
	flowSecret, err := randomSecret()
	if err != nil {
		return OIDCFlow{}, err
	}
	record := OIDCFlowRecord{
		Nonce:          nonce,
		CodeVerifier:   codeVerifier,
		FlowSecretHash: sha256Hex(flowSecret),
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		return OIDCFlow{}, err
	}
	return OIDCFlow{
		State:        state,
		Nonce:        nonce,
		CodeVerifier: codeVerifier,
		FlowSecret:   flowSecret,
		Record:       string(encoded),
	}, nil
}

// readFlowRecord 解析已原子取出的 state 记录，并确认请求方持有发起时下发的 flowSecret。
func readFlowRecord(raw any, flowSecret any) (OIDCFlowRecord, error) {
	text, ok := raw.(string)
	if !ok {
		if bytesValue, isBytes := raw.([]byte); isBytes {
			text = string(bytesValue)
		} else {
			return OIDCFlowRecord{}, newFlowInvalidError()
		}
	}
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	var parsed any
	if err := decoder.Decode(&parsed); err != nil {
		return OIDCFlowRecord{}, newFlowInvalidError()
	}
	record, ok := parsed.(map[string]any)
	if !ok {
		return OIDCFlowRecord{}, newFlowInvalidError()
	}
	nonce, nonceOK := record["nonce"].(string)
	codeVerifier, verifierOK := record["codeVerifier"].(string)
	flowSecretHash, hashOK := record["flowSecretHash"].(string)
	if !nonceOK || !verifierOK || !hashOK {
		return OIDCFlowRecord{}, newFlowInvalidError()
	}
	presented := ""
	if secret, isString := flowSecret.(string); isString {
		presented = sha256Hex(secret)
	}
	if subtle.ConstantTimeCompare([]byte(flowSecretHash), []byte(presented)) != 1 {
		return OIDCFlowRecord{}, newFlowInvalidError()
	}
	return OIDCFlowRecord{
		Nonce:          nonce,
		CodeVerifier:   codeVerifier,
		FlowSecretHash: flowSecretHash,
	}, nil
}

func splitSetting(value string) []string {
	parts := oidcSettingSeparator.Split(value, -1)
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func normalizedScopes(value string) string {
	scopes := splitSetting(value)
	if len(scopes) == 0 {
		scopes = splitSetting(DefaultScopes)
	}
	if !containsStringValue(scopes, "openid") {
		scopes = append([]string{"openid"}, scopes...)
	}
	deduplicated := make([]string, 0, len(scopes))
	seen := make(map[string]struct{}, len(scopes))
	for _, scope := range scopes {
		if _, exists := seen[scope]; exists {
			continue
		}
		seen[scope] = struct{}{}
		deduplicated = append(deduplicated, scope)
	}
	return strings.Join(deduplicated, " ")
}

func containsStringValue(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// oidcSettingsErrors 与 oidc_policy.py 的 settings_errors 保持同一判定与文案。
func oidcSettingsErrors(issuer, clientID, redirectURI string, production bool) []string {
	errorsList := make([]string, 0)
	required := []struct {
		name  string
		value string
	}{
		{"OIDC_ISSUER", issuer},
		{"OIDC_CLIENT_ID", clientID},
		{"OIDC_REDIRECT_URI", redirectURI},
	}
	for _, item := range required {
		if item.value == "" {
			errorsList = append(errorsList, item.name+" 未配置")
		}
	}
	if production {
		for _, item := range []struct {
			name  string
			value string
		}{
			{"OIDC_ISSUER", issuer},
			{"OIDC_REDIRECT_URI", redirectURI},
		} {
			if item.value != "" && urlScheme(item.value) != "https" {
				errorsList = append(errorsList, item.name+" 在生产环境必须使用 https")
			}
		}
	}
	return errorsList
}

func discoveryURL(issuer string) string {
	return strings.TrimRight(issuer, "/") + "/.well-known/openid-configuration"
}

func requireURL(value any, secure bool) error {
	text, ok := value.(string)
	if !ok {
		return newOidcError()
	}
	parsed, err := url.Parse(text)
	if err != nil {
		return newOidcError()
	}
	scheme := strings.ToLower(parsed.Scheme)
	if (scheme != "https" && scheme != "http") || parsed.Host == "" {
		return newOidcError()
	}
	if secure && scheme != "https" {
		return newOidcError()
	}
	return nil
}

func signingAlgorithms(discovery map[string]any) []string {
	advertisedValue, exists := discovery["id_token_signing_alg_values_supported"]
	advertised := make([]string, 0)
	if exists && advertisedValue != nil {
		switch typed := advertisedValue.(type) {
		case []any:
			if len(typed) > 0 {
				for _, item := range typed {
					if text, ok := item.(string); ok {
						advertised = append(advertised, text)
					}
				}
			}
		case []string:
			advertised = append(advertised, typed...)
		case string:
			if typed != "" {
				advertised = append(advertised, typed)
			}
		}
	}
	if len(advertised) == 0 {
		advertised = []string{"RS256"}
	}
	result := make([]string, 0, len(supportedSigningAlgorithms))
	for _, algorithm := range supportedSigningAlgorithms {
		if containsStringValue(advertised, algorithm) {
			result = append(result, algorithm)
		}
	}
	return result
}

// validateDiscovery 校验 discovery 文档：issuer 必须逐字符匹配，端点协议不得低于 issuer。
func validateDiscovery(document any, expectedIssuer string) (map[string]any, error) {
	typed, ok := document.(map[string]any)
	if !ok {
		return nil, newOidcError()
	}
	issuer, ok := typed["issuer"].(string)
	if !ok || issuer != expectedIssuer {
		return nil, newOidcError()
	}
	if utf8.RuneCountInString(expectedIssuer) > IssuerMaxLength {
		return nil, newOidcError()
	}
	secure := urlScheme(expectedIssuer) == "https"
	for _, key := range []string{"authorization_endpoint", "token_endpoint", "jwks_uri"} {
		if err := requireURL(typed[key], secure); err != nil {
			return nil, err
		}
	}
	if responseTypes, isList := typed["response_types_supported"].([]any); isList &&
		!anyListContainsString(responseTypes, "code") {
		return nil, newOidcError()
	}
	if methods, isList := typed["code_challenge_methods_supported"].([]any); isList &&
		!anyListContainsString(methods, "S256") {
		return nil, newOidcError()
	}
	if len(signingAlgorithms(typed)) == 0 {
		return nil, newOidcError()
	}
	return typed, nil
}

func anyListContainsString(values []any, target string) bool {
	for _, value := range values {
		if text, ok := value.(string); ok && text == target {
			return true
		}
	}
	return false
}

func tokenEndpointAuthMethod(discovery map[string]any, hasClientSecret bool) (string, error) {
	if !hasClientSecret {
		return "none", nil
	}
	supported := []string{}
	if value, exists := discovery["token_endpoint_auth_methods_supported"]; exists && value != nil {
		switch typed := value.(type) {
		case []any:
			for _, item := range typed {
				if text, ok := item.(string); ok {
					supported = append(supported, text)
				}
			}
		case []string:
			supported = append(supported, typed...)
		case string:
			if typed != "" {
				supported = append(supported, typed)
			}
		}
	}
	if len(supported) == 0 {
		supported = []string{"client_secret_basic"}
	}
	for _, method := range []string{"client_secret_basic", "client_secret_post"} {
		if containsStringValue(supported, method) {
			return method, nil
		}
	}
	return "", newOidcError()
}

func authorizationURL(
	discovery map[string]any,
	clientID, redirectURI, scopes, state, nonce, codeVerifier string,
) (string, error) {
	endpoint, ok := discovery["authorization_endpoint"].(string)
	if !ok {
		return "", newOidcError()
	}
	params := []string{
		"response_type=" + url.QueryEscape("code"),
		"client_id=" + url.QueryEscape(clientID),
		"redirect_uri=" + url.QueryEscape(redirectURI),
		"scope=" + url.QueryEscape(normalizedScopes(scopes)),
		"state=" + url.QueryEscape(state),
		"nonce=" + url.QueryEscape(nonce),
		"code_challenge=" + url.QueryEscape(pkceChallenge(codeVerifier)),
		"code_challenge_method=S256",
	}
	separator := "?"
	if strings.Contains(endpoint, "?") {
		separator = "&"
	}
	return endpoint + separator + strings.Join(params, "&"), nil
}

func tokenRequest(
	discovery map[string]any,
	clientID, clientSecret, redirectURI, code, codeVerifier string,
) (string, map[string]string, map[string]string, error) {
	method, err := tokenEndpointAuthMethod(discovery, clientSecret != "")
	if err != nil {
		return "", nil, nil, err
	}
	endpoint, ok := discovery["token_endpoint"].(string)
	if !ok {
		return "", nil, nil, newOidcError()
	}
	form := map[string]string{
		"grant_type":    "authorization_code",
		"code":          code,
		"redirect_uri":  redirectURI,
		"code_verifier": codeVerifier,
	}
	headers := map[string]string{"Accept": "application/json"}
	switch method {
	case "client_secret_basic":
		credentials := url.QueryEscape(clientID) + ":" + url.QueryEscape(clientSecret)
		encoded := base64.StdEncoding.EncodeToString([]byte(credentials))
		headers["Authorization"] = "Basic " + encoded
	case "client_secret_post":
		form["client_id"] = clientID
		form["client_secret"] = clientSecret
	default:
		form["client_id"] = clientID
	}
	return endpoint, form, headers, nil
}

func idTokenFromResponse(payload any) (string, error) {
	typed, ok := payload.(map[string]any)
	if !ok {
		return "", newOidcError()
	}
	idToken, ok := typed["id_token"].(string)
	if !ok {
		return "", newOidcError()
	}
	return idToken, nil
}

func checkResponseIssuer(discovery map[string]any, iss any) error {
	if pyTruthy(iss) {
		expected, _ := discovery["issuer"].(string)
		actual, _ := iss.(string)
		if actual != expected {
			return newOidcError()
		}
		return nil
	}
	if required, ok := discovery["authorization_response_iss_parameter_supported"].(bool); ok && required {
		return newOidcError()
	}
	return nil
}

func pyTruthy(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case bool:
		return typed
	case string:
		return typed != ""
	case json.Number:
		number, err := typed.Float64()
		return err == nil && number != 0
	case float64:
		return typed != 0
	case int:
		return typed != 0
	case int64:
		return typed != 0
	case []any:
		return len(typed) > 0
	case map[string]any:
		return len(typed) > 0
	default:
		return true
	}
}

func selectSigningKey(jwks any, header map[string]any) (map[string]any, error) {
	typedJWKS, ok := jwks.(map[string]any)
	if !ok {
		return nil, newOidcError()
	}
	keysValue, exists := typedJWKS["keys"]
	if !exists {
		return nil, newOidcError()
	}
	keys, ok := keysValue.([]any)
	if !ok {
		return nil, newOidcError()
	}
	kidValue, hasKID := header["kid"]
	if kidValue == nil {
		hasKID = false
	}
	candidates := make([]map[string]any, 0)
	for _, rawKey := range keys {
		key, isMap := rawKey.(map[string]any)
		if !isMap {
			continue
		}
		use := "sig"
		if useValue, useExists := key["use"]; useExists {
			text, isText := useValue.(string)
			if !isText {
				continue
			}
			use = text
		}
		if use != "sig" {
			continue
		}
		if hasKID {
			keyKID, isText := key["kid"].(string)
			headerKID, headerIsText := kidValue.(string)
			if !headerIsText || !isText || keyKID != headerKID {
				continue
			}
		}
		candidates = append(candidates, key)
	}
	if len(candidates) == 0 {
		return nil, &UnknownSigningKey{OidcError: OidcError{Message: MessageProviderFailed}}
	}
	if !hasKID && len(candidates) != 1 {
		return nil, newOidcError()
	}
	return candidates[0], nil
}

func parseJWKSigningKey(jwk map[string]any, algorithm string) (any, error) {
	for _, privateField := range []string{"d", "p", "q", "dp", "dq", "qi", "k"} {
		if value, exists := jwk[privateField]; exists && value != nil {
			return nil, newOidcError()
		}
	}
	raw, err := json.Marshal(jwk)
	if err != nil {
		return nil, newOidcError()
	}
	var parsed jose.JSONWebKey
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, newOidcError()
	}
	if parsed.Key == nil {
		return nil, newOidcError()
	}
	switch algorithm {
	case "RS256", "PS256":
		if _, ok := parsed.Key.(*rsa.PublicKey); !ok {
			return nil, newOidcError()
		}
	case "ES256":
		publicKey, ok := parsed.Key.(*ecdsa.PublicKey)
		if !ok || publicKey.Curve != elliptic.P256() {
			return nil, newOidcError()
		}
	default:
		return nil, newOidcError()
	}
	return parsed.Key, nil
}

// verifyIDToken 校验签名、iss、aud、azp、exp、iat、nbf 和 nonce，只接受非对称签名算法。
func verifyIDToken(
	idToken string,
	jwks any,
	discovery map[string]any,
	clientID, nonce string,
) (map[string]any, error) {
	segments := strings.Split(idToken, ".")
	if len(segments) != 3 || segments[0] == "" || segments[1] == "" {
		return nil, newOidcError()
	}
	headerBytes, err := decodeJWTSegment(segments[0])
	if err != nil {
		return nil, newOidcError()
	}
	headerDecoder := json.NewDecoder(strings.NewReader(string(headerBytes)))
	headerDecoder.UseNumber()
	var headerRaw any
	if err := headerDecoder.Decode(&headerRaw); err != nil {
		return nil, newOidcError()
	}
	header, ok := headerRaw.(map[string]any)
	if !ok {
		return nil, newOidcError()
	}
	algorithm, ok := header["alg"].(string)
	if !ok || !containsStringValue(signingAlgorithms(discovery), algorithm) {
		return nil, newOidcError()
	}
	jwk, err := selectSigningKey(jwks, header)
	if err != nil {
		return nil, err
	}
	if jwkAlg, exists := jwk["alg"]; exists && jwkAlg != nil {
		text, isText := jwkAlg.(string)
		if !isText || text != algorithm {
			return nil, newOidcError()
		}
	}
	signingKey, err := parseJWKSigningKey(jwk, algorithm)
	if err != nil {
		return nil, err
	}
	jws, err := jose.ParseSignedCompact(idToken, []jose.SignatureAlgorithm{jose.SignatureAlgorithm(algorithm)})
	if err != nil || len(jws.Signatures) != 1 {
		return nil, newOidcError()
	}
	payload, err := jws.Verify(signingKey)
	if err != nil {
		return nil, newOidcError()
	}
	claims, err := decodeClaims(payload)
	if err != nil {
		return nil, err
	}
	if err := validateIDTokenClaims(claims, discovery, clientID, nonce); err != nil {
		return nil, err
	}
	return claims, nil
}

func decodeJWTSegment(segment string) ([]byte, error) {
	if decoded, err := base64.RawURLEncoding.DecodeString(segment); err == nil {
		return decoded, nil
	}
	return base64.URLEncoding.DecodeString(segment)
}

func decodeClaims(payload []byte) (map[string]any, error) {
	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.UseNumber()
	var raw any
	if err := decoder.Decode(&raw); err != nil {
		return nil, newOidcError()
	}
	claims, ok := raw.(map[string]any)
	if !ok {
		return nil, newOidcError()
	}
	for _, required := range []string{"iss", "sub", "aud", "exp", "iat"} {
		if _, exists := claims[required]; !exists {
			return nil, newOidcError()
		}
	}
	return claims, nil
}

func validateIDTokenClaims(
	claims map[string]any,
	discovery map[string]any,
	clientID, nonce string,
) error {
	issuer, ok := claims["iss"].(string)
	expectedIssuer, expectedOK := discovery["issuer"].(string)
	if !ok || !expectedOK || issuer != expectedIssuer {
		return newOidcError()
	}
	audRaw := claims["aud"]
	audiences := make([]string, 0)
	switch typed := audRaw.(type) {
	case string:
		audiences = append(audiences, typed)
	case []any:
		for _, item := range typed {
			text, isText := item.(string)
			if !isText {
				return newOidcError()
			}
			audiences = append(audiences, text)
		}
	default:
		return newOidcError()
	}
	if len(audiences) == 0 || !containsStringValue(audiences, clientID) {
		return newOidcError()
	}
	azpRaw, hasAZP := claims["azp"]
	if hasAZP && azpRaw != nil {
		azp, isText := azpRaw.(string)
		if !isText || azp != clientID {
			return newOidcError()
		}
	} else if len(audiences) > 1 {
		return newOidcError()
	}
	nowUnix := oidcNow().Unix()
	expUnix, err := claimNumericDate(claims["exp"])
	if err != nil || expUnix <= nowUnix-ClockSkewSeconds {
		return newOidcError()
	}
	iatUnix, err := claimNumericDate(claims["iat"])
	if err != nil || iatUnix > nowUnix+ClockSkewSeconds {
		return newOidcError()
	}
	if nbfRaw, exists := claims["nbf"]; exists && nbfRaw != nil {
		nbfUnix, err := claimNumericDate(nbfRaw)
		if err != nil || nbfUnix > nowUnix+ClockSkewSeconds {
			return newOidcError()
		}
	}
	tokenNonce, isText := claims["nonce"].(string)
	if !isText || subtle.ConstantTimeCompare([]byte(tokenNonce), []byte(nonce)) != 1 {
		return newOidcError()
	}
	subject, isText := claims["sub"].(string)
	if !isText || subject == "" || utf8.RuneCountInString(subject) > SubjectMaxLength {
		return newOidcError()
	}
	return nil
}

func claimNumericDate(value any) (int64, error) {
	switch typed := value.(type) {
	case json.Number:
		if integer, err := typed.Int64(); err == nil {
			return integer, nil
		}
		number, err := typed.Float64()
		if err != nil {
			return 0, err
		}
		return int64(number), nil
	case float64:
		return int64(typed), nil
	case int64:
		return typed, nil
	case int:
		return int64(typed), nil
	default:
		return 0, errors.New("numeric date expected")
	}
}

type OIDCProfile struct {
	Subject           string `json:"subject"`
	Email             string `json:"email"`
	EmailVerified     bool   `json:"email_verified"`
	Name              string `json:"name"`
	PreferredUsername string `json:"preferred_username"`
}

func claimText(claims map[string]any, name string) string {
	value, ok := claims[name].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(value)
}

// profileFromClaims 把 ID Token claims 映射为本地账号资料；邮箱统一小写，姓名截断到本地字段长度。
func profileFromClaims(claims map[string]any) OIDCProfile {
	email := strings.ToLower(claimText(claims, "email"))
	if utf8.RuneCountInString(email) > EmailMaxLength || strings.Count(email, "@") != 1 {
		email = ""
	}
	preferredUsername := claimText(claims, "preferred_username")
	name := claimText(claims, "name")
	if name == "" {
		name = preferredUsername
	}
	if name == "" {
		if index := strings.Index(email, "@"); index >= 0 {
			name = email[:index]
		} else {
			name = email
		}
	}
	verified := false
	if email != "" {
		switch value := claims["email_verified"].(type) {
		case bool:
			verified = value
		case string:
			verified = value == "true"
		}
	}
	subject, _ := claims["sub"].(string)
	return OIDCProfile{
		Subject:           subject,
		Email:             email,
		EmailVerified:     verified,
		Name:              truncateRunes(name, NameMaxLength),
		PreferredUsername: preferredUsername,
	}
}

func isAcceptableUsername(value string) bool {
	if value == "" || utf8.RuneCountInString(value) > UsernameMaxLength {
		return false
	}
	if !usernamePattern.MatchString(value) {
		return false
	}
	if allDigits(value) {
		return false
	}
	return !mobilePattern.MatchString(value)
}

func allDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, char := range value {
		if !unicode.IsDigit(char) {
			return false
		}
	}
	return true
}

// usernameCandidates 按优先级给出候选用户名；最后两项由身份哈希保证唯一。
func usernameCandidates(profile OIDCProfile, issuer string) []string {
	digest := sha256Hex(issuer + "|" + profile.Subject)
	rawBases := []string{profile.PreferredUsername}
	if index := strings.Index(profile.Email, "@"); index >= 0 {
		rawBases = append(rawBases, profile.Email[:index])
	} else {
		rawBases = append(rawBases, profile.Email)
	}
	bases := make([]string, 0, len(rawBases))
	for _, base := range rawBases {
		if isAcceptableUsername(base) {
			bases = append(bases, base)
		}
	}
	candidates := make([]string, 0, len(bases)*2+2)
	candidates = append(candidates, bases...)
	for _, base := range bases {
		candidates = append(candidates, truncateRunes(base, UsernameMaxLength-7)+"_"+digest[:6])
	}
	candidates = append(candidates, "oidc_"+digest[:12], "oidc_"+digest[:32])
	deduplicated := make([]string, 0, len(candidates))
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		if _, exists := seen[candidate]; exists {
			continue
		}
		seen[candidate] = struct{}{}
		deduplicated = append(deduplicated, candidate)
	}
	return deduplicated
}

// endSessionURL 返回身份提供方退出地址；IdP 未声明 end_session_endpoint 时返回 nil。
func endSessionURL(discovery map[string]any, postLogoutRedirectURI string) *string {
	value, exists := discovery["end_session_endpoint"]
	if !exists || value == nil {
		return nil
	}
	endpoint, ok := value.(string)
	if !ok || endpoint == "" {
		return nil
	}
	separator := "?"
	if strings.Contains(endpoint, "?") {
		separator = "&"
	}
	result := endpoint + separator + "post_logout_redirect_uri=" + url.QueryEscape(postLogoutRedirectURI)
	return &result
}

// emailDomainAllowed 未配置域名白名单时不限制；配置后只接受已验证且域名在列表内的邮箱。
func emailDomainAllowed(profile OIDCProfile, allowedDomains []string) bool {
	if len(allowedDomains) == 0 {
		return true
	}
	if !profile.EmailVerified {
		return false
	}
	domain := profile.Email
	if index := strings.LastIndex(profile.Email, "@"); index >= 0 {
		domain = profile.Email[index+1:]
	}
	domain = strings.ToLower(domain)
	for _, allowed := range allowedDomains {
		if domain == strings.ToLower(allowed) {
			return true
		}
	}
	return false
}

func urlScheme(value string) string {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil {
		return ""
	}
	return strings.ToLower(parsed.Scheme)
}

func truncateRunes(value string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	return string(runes[:maxRunes])
}
