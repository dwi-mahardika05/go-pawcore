package handler

import (
	"crypto/subtle"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	core "github.com/dwi-mahardika05/go-pawcore/core/user"
	"github.com/dwi-mahardika05/go-pawcore/handler"
	"github.com/dwi-mahardika05/go-pawcore/handler/dto"
	"github.com/dwi-mahardika05/go-pawcore/handler/middleware"
)

const (
	oauthStateCookie = "oauth_state"
	oauthStateMaxAge = 10 * 60 // seconds; the state token itself also expires after 10 minutes
)

// AuthHandler serves registration, sign-in (password and OAuth), token refresh and the
// caller's own account.
//
//	POST /api/v1/auth/register                    public
//	POST /api/v1/auth/login                       public
//	POST /api/v1/auth/refresh                     public (the refresh token is the credential)
//	POST /api/v1/auth/logout                      public (the refresh token is the credential)
//	GET  /api/v1/auth/oauth/{provider}            public, returns the provider consent URL
//	GET  /api/v1/auth/oauth/{provider}/callback   public, the provider redirects the browser here
//	GET  /api/v1/me                               authenticated
//	PUT  /api/v1/me/password                      authenticated
type AuthHandler struct {
	auth          *core.AuthService
	oauth         *core.OAuthService
	guards        handler.Guards
	secureCookies bool
}

// NewAuthHandler. secureCookies marks the OAuth state cookie Secure; set it when the service
// is served over https.
func NewAuthHandler(auth *core.AuthService, oauth *core.OAuthService, guards handler.Guards, secureCookies bool) *AuthHandler {
	return &AuthHandler{auth: auth, oauth: oauth, guards: guards, secureCookies: secureCookies}
}

func (h *AuthHandler) InitializeRoute(r handler.Router) {
	r.Post(handler.APIPrefix+"/auth/register", h.register)
	r.Post(handler.APIPrefix+"/auth/login", h.login)
	r.Post(handler.APIPrefix+"/auth/refresh", h.refresh)
	r.Post(handler.APIPrefix+"/auth/logout", h.logout)
	r.Get(handler.APIPrefix+"/auth/oauth/{provider}", h.oauthStart)
	r.Get(handler.APIPrefix+"/auth/oauth/{provider}/callback", h.oauthCallback)

	// Not behind Ready: a user who must change the password has to reach these.
	r.Group(func(g chi.Router) {
		g.Use(h.guards.Authenticated)
		g.Get(handler.APIPrefix+"/me", h.me)
		g.Put(handler.APIPrefix+"/me/password", h.changePassword)
	})
}

func (h *AuthHandler) register(w http.ResponseWriter, r *http.Request) {
	var req dto.RegisterRequest
	if !handler.DecodeJSON(w, r, &req) {
		return
	}
	u, err := h.auth.Register(r.Context(), req.Name, req.Email, req.Password)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	resp := dto.Response{Code: http.StatusCreated, Message: "created", Data: dto.NewUserResponse(u)}
	handler.WriteJSON(w, http.StatusCreated, resp)
}

func (h *AuthHandler) login(w http.ResponseWriter, r *http.Request) {
	var req dto.LoginRequest
	if !handler.DecodeJSON(w, r, &req) {
		return
	}
	tokens, err := h.auth.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteTokens(w, http.StatusOK, dto.NewTokenResponse(tokens))
}

func (h *AuthHandler) refresh(w http.ResponseWriter, r *http.Request) {
	var req dto.RefreshRequest
	if !handler.DecodeJSON(w, r, &req) {
		return
	}
	if req.RefreshToken == "" {
		handler.WriteError(w, r, constants.ErrUnauthenticated)
		return
	}
	tokens, err := h.auth.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteTokens(w, http.StatusOK, dto.NewTokenResponse(tokens))
}

func (h *AuthHandler) logout(w http.ResponseWriter, r *http.Request) {
	var req dto.LogoutRequest
	if !handler.DecodeJSON(w, r, &req) {
		return
	}
	// An empty or unknown token is not an error: the caller is signed out either way.
	if req.RefreshToken != "" {
		if err := h.auth.Logout(r.Context(), req.RefreshToken); err != nil {
			handler.WriteError(w, r, err)
			return
		}
	}
	handler.WriteNoContent(w)
}

func (h *AuthHandler) me(w http.ResponseWriter, r *http.Request) {
	p, _ := middleware.PrincipalFrom(r.Context())
	handler.WriteJSON(w, http.StatusOK, dto.NewMeResponse(p))
}

func (h *AuthHandler) changePassword(w http.ResponseWriter, r *http.Request) {
	var req dto.ChangePasswordRequest
	if !handler.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := middleware.PrincipalFrom(r.Context())
	tokens, err := h.auth.ChangePassword(r.Context(), p, req.CurrentPassword, req.NewPassword)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteTokens(w, http.StatusOK, dto.NewTokenResponse(tokens))
}

// oauthStart returns the consent URL and also binds the login to this browser: the signed state
// is set as a cookie and compared with the state the provider sends back.
func (h *AuthHandler) oauthStart(w http.ResponseWriter, r *http.Request) {
	authURL, state, err := h.oauth.OAuthStart(r.Context(), chi.URLParam(r, "provider"))
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	http.SetCookie(w, h.stateCookie(state, oauthStateMaxAge))
	w.Header().Set("Cache-Control", "no-store")
	handler.WriteJSON(w, http.StatusOK, dto.NewOAuthStartResponse(authURL, state))
}

func (h *AuthHandler) oauthCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	req := dto.OAuthCallbackRequest{Code: q.Get("code"), State: q.Get("state")}

	// The browser may only finish the login it started. The cookie is single use.
	cookie, err := r.Cookie(oauthStateCookie)
	http.SetCookie(w, h.stateCookie("", -1))
	if err != nil || req.State == "" || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(req.State)) != 1 {
		handler.WriteError(w, r, constants.ErrUnauthenticated)
		return
	}
	if q.Get("error") != "" { // the user refused at the provider
		handler.WriteError(w, r, fmt.Errorf("%w: sign-in was refused at the provider", constants.ErrInvalid))
		return
	}

	tokens, err := h.oauth.OAuthCallback(r.Context(), chi.URLParam(r, "provider"), req.Code, req.State)
	if err != nil {
		handler.WriteError(w, r, err)
		return
	}
	handler.WriteTokens(w, http.StatusOK, dto.NewTokenResponse(tokens))
}

func (h *AuthHandler) stateCookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     oauthStateCookie,
		Value:    value,
		Path:     handler.APIPrefix + "/auth/oauth/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteLaxMode, // the provider redirects with a top-level GET, which Lax allows
	}
}
