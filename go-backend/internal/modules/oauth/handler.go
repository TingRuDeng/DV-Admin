package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/auth"
	httpapi "github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/http"
	"github.com/go-chi/chi/v5"
)

type contextKey int

const (
	userContextKey contextKey = iota
	accessTokenContextKey
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(router chi.Router) {
	router.Post("/api/v1/oauth/login/", h.login)
	router.Post("/api/v1/oauth/refresh-token/", h.refreshToken)
	router.Group(func(protected chi.Router) {
		protected.Use(h.RequireAuth)
		protected.Post("/api/v1/oauth/logout/", h.logout)
		protected.Get("/api/v1/oauth/info/", h.info)
		protected.Get("/api/v1/oauth/menus/routes/", h.routes)
	})
}

func (h *Handler) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, token, err := h.service.Authenticate(r.Context(), r.Header.Get("Authorization"))
		if err != nil {
			writeError(w, err)
			return
		}
		ctx := context.WithValue(r.Context(), userContextKey, user)
		ctx = context.WithValue(ctx, accessTokenContextKey, token)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type loginPayload struct {
	Username *string `json:"username"`
	Password *string `json:"password"`
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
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
		PeerIP:       r.RemoteAddr,
		ForwardedFor: r.Header.Get("X-Forwarded-For"),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	httpapi.WriteSuccess(w, result)
}

type refreshPayload struct {
	RefreshToken      *string `json:"refreshToken"`
	RefreshTokenSnake *string `json:"refresh_token"`
}

func (h *Handler) refreshToken(w http.ResponseWriter, r *http.Request) {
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
	user, ok := currentUser(r.Context())
	if !ok {
		writeError(w, httpapi.NewAPIError(401, httpapi.CodeAccessTokenInvalid, messageAccessTokenMissing))
		return
	}
	token, ok := currentAccessToken(r.Context())
	if !ok {
		writeError(w, httpapi.NewAPIError(401, httpapi.CodeAccessTokenInvalid, messageAccessTokenInvalid))
		return
	}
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
	if err := h.service.Logout(r.Context(), user, token, refreshToken); err != nil {
		writeError(w, err)
		return
	}
	httpapi.WriteSuccessMessage(w, "登出成功", nil)
}

func (h *Handler) info(w http.ResponseWriter, r *http.Request) {
	user, ok := currentUser(r.Context())
	if !ok {
		writeError(w, httpapi.NewAPIError(401, httpapi.CodeAccessTokenInvalid, messageAccessTokenMissing))
		return
	}
	info, err := h.service.UserInfo(r.Context(), user)
	if err != nil {
		writeError(w, err)
		return
	}
	httpapi.WriteSuccess(w, info)
}

func (h *Handler) routes(w http.ResponseWriter, r *http.Request) {
	user, ok := currentUser(r.Context())
	if !ok {
		writeError(w, httpapi.NewAPIError(401, httpapi.CodeAccessTokenInvalid, messageAccessTokenMissing))
		return
	}
	routes, err := h.service.UserRoutes(r.Context(), user)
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

func currentUser(ctx context.Context) (User, bool) {
	user, ok := ctx.Value(userContextKey).(User)
	return user, ok
}

func currentAccessToken(ctx context.Context) (auth.ParsedToken, bool) {
	token, ok := ctx.Value(accessTokenContextKey).(auth.ParsedToken)
	return token, ok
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
	httpapi.WriteError(w, http.StatusUnprocessableEntity, 422, "请求参数验证失败")
}
