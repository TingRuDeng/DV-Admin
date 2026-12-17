package oauth

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"unicode/utf8"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
)

const oidcCallbackFieldMaxLength = 2048

func (h *Handler) oidcAuthorize(w http.ResponseWriter, r *http.Request) {
	audit.SetObject(r, "oauth.oidc", "", audit.WithChangedFields("state", "flowSecret"))
	audit.SetOperation(r, "发起单点登录")
	if h.oidc == nil {
		writeError(w, httpapi.NewAPIError(401, httpapi.CodeError, MessageDisabled))
		return
	}
	result, err := h.oidc.Authorize(r.Context(), captchaInputFromRequest(r))
	if err != nil {
		writeError(w, err)
		return
	}
	httpapi.WriteSuccess(w, result)
}

func (h *Handler) oidcLogin(w http.ResponseWriter, r *http.Request) {
	audit.SetObject(
		r,
		"oauth.oidc",
		"",
		audit.WithChangedFields("authorizationCode", "state", "flowSecret"),
	)
	audit.SetOperation(r, "单点登录回调")
	if h.oidc == nil {
		writeError(w, httpapi.NewAPIError(401, httpapi.CodeError, MessageDisabled))
		return
	}
	if err := h.oidc.Begin(r.Context(), captchaInputFromRequest(r)); err != nil {
		writeError(w, err)
		return
	}
	body, err := readLimitedBody(w, r)
	if err != nil {
		writeError(w, mapOIDCError(newFlowInvalidError()))
		return
	}
	callback, err := parseOIDCLoginCallback(body)
	if err != nil {
		writeError(w, mapOIDCError(err))
		return
	}
	result, err := h.oidc.CompleteLogin(r.Context(), callback)
	if err != nil {
		writeError(w, err)
		return
	}
	httpapi.WriteSuccess(w, result)
}

func (h *Handler) oidcEndSession(w http.ResponseWriter, r *http.Request) {
	var url *string
	if h.oidc != nil {
		url = h.oidc.EndSessionURL(r.Context())
	}
	httpapi.WriteSuccess(w, map[string]any{"endSessionUrl": url})
}

func captchaInputFromRequest(r *http.Request) CaptchaInput {
	return CaptchaInput{
		PeerIP:       r.RemoteAddr,
		ForwardedFor: r.Header.Get("X-Forwarded-For"),
	}
}

func readLimitedBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return []byte{}, nil
	}
	limited := http.MaxBytesReader(w, r.Body, 1<<20)
	defer func() { _ = limited.Close() }()
	return io.ReadAll(limited)
}

func parseOIDCLoginCallback(body []byte) (OIDCLoginCallback, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return OIDCLoginCallback{}, newFlowInvalidError()
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var raw any
	if err := decoder.Decode(&raw); err != nil {
		return OIDCLoginCallback{}, newFlowInvalidError()
	}
	if err := ensureJSONEOF(decoder); err != nil {
		return OIDCLoginCallback{}, newFlowInvalidError()
	}
	payload, ok := raw.(map[string]any)
	if !ok {
		return OIDCLoginCallback{}, newFlowInvalidError()
	}
	required := []string{"authorizationCode", "state", "flowSecret"}
	values := make(map[string]string, len(required))
	for _, field := range required {
		rawValue, exists := payload[field]
		if !exists || rawValue == nil {
			return OIDCLoginCallback{}, newFlowInvalidError()
		}
		text, isText := rawValue.(string)
		if !isText || text == "" || utf8.RuneCountInString(text) > oidcCallbackFieldMaxLength {
			return OIDCLoginCallback{}, newFlowInvalidError()
		}
		values[field] = text
	}
	iss := ""
	if rawIss, exists := payload["iss"]; exists && rawIss != nil {
		text, isText := rawIss.(string)
		if !isText || utf8.RuneCountInString(text) > oidcCallbackFieldMaxLength {
			return OIDCLoginCallback{}, newFlowInvalidError()
		}
		iss = text
	}
	return OIDCLoginCallback{
		AuthorizationCode: values["authorizationCode"],
		State:             values["state"],
		FlowSecret:        values["flowSecret"],
		Iss:               iss,
	}, nil
}

func ensureJSONEOF(decoder *json.Decoder) error {
	var trailing any
	err := decoder.Decode(&trailing)
	if err == io.EOF {
		return nil
	}
	if err == nil {
		return newFlowInvalidError()
	}
	return err
}
