package oauth

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/audit"
	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
)

type Handler struct {
	service         *Service
	oidc            *OIDCService
	authenticator   auth.TokenAuthenticator
	auditMiddleware func(http.Handler) http.Handler
}

func NewHandler(service *Service, authenticators ...auth.TokenAuthenticator) *Handler {
	var authenticator auth.TokenAuthenticator
	if len(authenticators) > 0 && authenticators[0] != nil {
		authenticator = authenticators[0]
	} else {
		authenticator = NewAuthenticator(service)
	}
	return &Handler{service: service, authenticator: authenticator}
}

// WithAudit 挂载写请求审计中间件。
func (h *Handler) WithAudit(middleware func(http.Handler) http.Handler) *Handler {
	h.auditMiddleware = middleware
	return h
}

// WithOIDC 挂载单点登录服务；未挂载时 OIDC 路由仍注册并统一返回未启用错误。
func (h *Handler) WithOIDC(service *OIDCService) *Handler {
	h.oidc = service
	return h
}

func (h *Handler) RegisterRoutes(routes *httpapi.RouteRegistry) {
	publicWrites := []func(http.Handler) http.Handler{}
	if h.auditMiddleware != nil {
		publicWrites = append(publicWrites, h.auditMiddleware)
	}
	routes.Post("/api/v1/oauth/login/", "login", "auth_login", false, "", h.login, publicWrites...)
	routes.Get("/api/v1/oauth/captcha/", "getCaptcha", "", false, "", h.captcha, publicWrites...)
	routes.Post("/api/v1/oauth/refresh-token/", "refreshToken", "auth_refresh", false, "", h.refreshToken, publicWrites...)
	protectedWrites := []func(http.Handler) http.Handler{auth.RequireAuth(h.authenticator)}
	if h.auditMiddleware != nil {
		protectedWrites = append(protectedWrites, h.auditMiddleware)
	}
	routes.Post("/api/v1/oauth/logout/", "logout", "", true, "", h.logout, protectedWrites...)
	routes.Post("/api/v1/oauth/oidc/authorize/", "oidcAuthorize", "auth_oidc_authorize", false, "", h.oidcAuthorize, publicWrites...)
	routes.Post("/api/v1/oauth/oidc/login/", "oidcLogin", "auth_oidc_login", false, "", h.oidcLogin, publicWrites...)
	routes.Get("/api/v1/oauth/oidc/end-session/", "oidcEndSession", "auth_oidc_end_session", true, "", h.oidcEndSession, auth.RequireAuth(h.authenticator))
	routes.Get("/api/v1/oauth/info/", "getCurrentUserInfo", "auth_info", true, "", h.info, auth.RequireAuth(h.authenticator))
	routes.Get("/api/v1/oauth/menus/routes/", "getUserRoutes", "auth_routes", true, "", h.routes, auth.RequireAuth(h.authenticator))
}

type loginPayload struct {
	Username         *string `json:"username"`
	Password         *string `json:"password"`
	CaptchaKey       *string `json:"captchaKey"`
	CaptchaCode      *string `json:"captchaCode"`
	CaptchaKeySnake  *string `json:"captcha_key"`
	CaptchaCodeSnake *string `json:"captcha_code"`
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	audit.SetObject(
		r,
		"system.users",
		"",
		audit.WithChangedFields("username", "password"),
	)
	audit.SetOperation(r, "用户登录")
	var payload loginPayload
	if err := decodeJSON(w, r, &payload, false); err != nil {
		writeValidationError(w)
		return
	}
	if payload.Username == nil || payload.Password == nil {
		writeValidationError(w)
		return
	}
	result, err := h.service.Login(r.Context(), LoginInput{
		Username:     *payload.Username,
		Password:     *payload.Password,
		CaptchaKey:   firstStringValue(payload.CaptchaKey, payload.CaptchaKeySnake),
		CaptchaCode:  firstStringValue(payload.CaptchaCode, payload.CaptchaCodeSnake),
		PeerIP:       r.RemoteAddr,
		ForwardedFor: r.Header.Get("X-Forwarded-For"),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	httpapi.WriteSuccess(w, result)
}

func (h *Handler) captcha(w http.ResponseWriter, r *http.Request) {
	result, err := h.service.CreateCaptcha(r.Context(), CaptchaInput{
		PeerIP:       r.RemoteAddr,
		ForwardedFor: r.Header.Get("X-Forwarded-For"),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	httpapi.WriteSuccess(w, result)
}

func firstStringValue(primary, fallback *string) string {
	if primary != nil {
		return *primary
	}
	if fallback != nil {
		return *fallback
	}
	return ""
}

type refreshPayload struct {
	RefreshToken      *string `json:"refreshToken"`
	RefreshTokenSnake *string `json:"refresh_token"`
}

func (h *Handler) refreshToken(w http.ResponseWriter, r *http.Request) {
	audit.SetObject(r, "system.users", "", audit.WithChangedFields("refreshToken"))
	audit.SetOperation(r, "刷新令牌")
	var payload refreshPayload
	if err := decodeJSON(w, r, &payload, false); err != nil {
		writeValidationError(w)
		return
	}
	refreshToken := ""
	if payload.RefreshToken != nil {
		refreshToken = *payload.RefreshToken
	} else if payload.RefreshTokenSnake != nil {
		refreshToken = *payload.RefreshTokenSnake
	}
	result, err := h.service.Refresh(r.Context(), refreshToken)
	if err != nil {
		writeError(w, err)
		return
	}
	httpapi.WriteSuccess(w, result)
}

type logoutPayload struct {
	RefreshToken      *string `json:"refreshToken"`
	RefreshTokenSnake *string `json:"refresh_token"`
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	authContext, ok := auth.CurrentAuth(r.Context())
	if !ok {
		writeError(w, httpapi.NewAPIError(401, httpapi.CodeAccessTokenInvalid, messageAccessTokenMissing))
		return
	}
	user := UserFromPrincipal(authContext.Principal)
	audit.SetObject(
		r,
		"system.users",
		authContext.Principal.ID,
		audit.WithChangedFields("refreshToken"),
	)
	audit.SetOperation(r, "用户登出")
	refreshToken := ""
	var payload logoutPayload
	if err := decodeJSON(w, r, &payload, true); err != nil && !errors.Is(err, io.EOF) {
		writeValidationError(w)
		return
	}
	if payload.RefreshToken != nil {
		refreshToken = *payload.RefreshToken
	} else if payload.RefreshTokenSnake != nil {
		refreshToken = *payload.RefreshTokenSnake
	}
	if err := h.service.Logout(r.Context(), user, authContext.Token, refreshToken); err != nil {
		writeError(w, err)
		return
	}
	httpapi.WriteSuccessMessage(w, "登出成功", nil)
}

func (h *Handler) info(w http.ResponseWriter, r *http.Request) {
	authContext, ok := auth.CurrentAuth(r.Context())
	if !ok {
		writeError(w, httpapi.NewAPIError(401, httpapi.CodeAccessTokenInvalid, messageAccessTokenMissing))
		return
	}
	info, err := h.service.UserInfo(r.Context(), UserFromPrincipal(authContext.Principal))
	if err != nil {
		writeError(w, err)
		return
	}
	httpapi.WriteSuccess(w, info)
}

func (h *Handler) routes(w http.ResponseWriter, r *http.Request) {
	authContext, ok := auth.CurrentAuth(r.Context())
	if !ok {
		writeError(w, httpapi.NewAPIError(401, httpapi.CodeAccessTokenInvalid, messageAccessTokenMissing))
		return
	}
	routes, err := h.service.UserRoutes(r.Context(), UserFromPrincipal(authContext.Principal))
	if err != nil {
		writeError(w, err)
		return
	}
	httpapi.WriteSuccess(w, routes)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any, allowEmpty bool) error {
	if r.Body == nil {
		if allowEmpty {
			return io.EOF
		}
		return errors.New("empty body")
	}
	limited := http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(limited)
	if err := decoder.Decode(destination); err != nil {
		if errors.Is(err, io.EOF) && allowEmpty {
			return io.EOF
		}
		return err
	}
	return nil
}

func writeError(w http.ResponseWriter, err error) {
	var apiError *httpapi.APIError
	if errors.As(err, &apiError) {
		httpapi.WriteAPIError(w, apiError)
		return
	}
	httpapi.WriteError(w, http.StatusInternalServerError, 500, "服务器内部错误")
}

func writeValidationError(w http.ResponseWriter) {
	httpapi.WriteError(w, http.StatusUnprocessableEntity, httpapi.CodeUnprocessable, "请求参数验证失败")
}
