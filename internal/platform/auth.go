package platform

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type Role string

const (
	RoleViewer   Role = "viewer"
	RoleOperator Role = "operator"
	RoleRelease  Role = "release_manager"
	RoleAdmin    Role = "platform_admin"
)

type User struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role Role   `json:"role"`
}

type userContextKey struct{}

type Auth struct {
	secret   []byte
	secure   bool
	demo     bool
	provider *oidc.Provider
	verifier *oidc.IDTokenVerifier
	oauth    oauth2.Config
}

func NewAuth(secret string, secure bool) *Auth {
	key := []byte(secret)
	if len(key) < 32 {
		key = make([]byte, 32)
		_, _ = rand.Read(key)
	}
	return &Auth{secret: key, secure: secure, demo: true}
}

func (a *Auth) DemoLogin(w http.ResponseWriter, r *http.Request) error {
	if !a.demo {
		return errors.New("demo authentication is disabled")
	}
	var input struct {
		Role Role `json:"role"`
	}
	if err := decode(w, r, &input); err != nil {
		return err
	}
	users := map[Role]User{
		RoleViewer:   {ID: "demo-viewer", Name: "Noura", Role: RoleViewer},
		RoleOperator: {ID: "demo-operator", Name: "Omar", Role: RoleOperator},
		RoleRelease:  {ID: "demo-release", Name: "Reem", Role: RoleRelease},
		RoleAdmin:    {ID: "demo-admin", Name: "Zohdi", Role: RoleAdmin},
	}
	user, ok := users[input.Role]
	if !ok {
		return errors.New("unknown demo role")
	}
	if err := a.setSession(w, user); err != nil {
		return err
	}
	writeJSON(w, 200, user)
	return nil
}

func (a *Auth) ConfigureOIDC(ctx context.Context, issuer, clientID, clientSecret, redirectURL string) error {
	if issuer == "" || clientID == "" || redirectURL == "" {
		return errors.New("issuer, client ID and redirect URL are required")
	}
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return fmt.Errorf("discover OIDC provider: %w", err)
	}
	a.provider, a.verifier = provider, provider.Verifier(&oidc.Config{ClientID: clientID})
	a.oauth = oauth2.Config{ClientID: clientID, ClientSecret: clientSecret, Endpoint: provider.Endpoint(), RedirectURL: redirectURL, Scopes: []string{oidc.ScopeOpenID, "profile", "email"}}
	return nil
}

func (a *Auth) OIDCEnabled() bool { return a.provider != nil }
func (a *Auth) DemoEnabled() bool { return a.demo }

func (a *Auth) BeginOIDC(w http.ResponseWriter, r *http.Request) {
	if !a.OIDCEnabled() {
		writeJSON(w, 404, map[string]string{"error": "OIDC is not configured"})
		return
	}
	state := newID("state")
	signed, _ := a.sign(User{ID: state, Name: "oidc-state", Role: RoleViewer}, time.Now().UTC().Add(10*time.Minute))
	http.SetCookie(w, &http.Cookie{Name: "rasad_oidc_state", Value: signed, Path: "/api/auth/oidc/callback", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode, MaxAge: 600})
	http.Redirect(w, r, a.oauth.AuthCodeURL(state), http.StatusFound)
}

func (a *Auth) OIDCCallback(w http.ResponseWriter, r *http.Request) error {
	stateCookie, err := r.Cookie("rasad_oidc_state")
	if err != nil {
		return errors.New("OIDC state cookie missing")
	}
	stateUser, ok := a.verify(stateCookie.Value)
	if !ok || stateUser.ID != r.URL.Query().Get("state") {
		return errors.New("invalid OIDC state")
	}
	token, err := a.oauth.Exchange(r.Context(), r.URL.Query().Get("code"))
	if err != nil {
		return fmt.Errorf("exchange OIDC code: %w", err)
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return errors.New("OIDC provider did not return an ID token")
	}
	idToken, err := a.verifier.Verify(r.Context(), raw)
	if err != nil {
		return fmt.Errorf("verify OIDC token: %w", err)
	}
	var claims struct {
		Subject   string   `json:"sub"`
		Name      string   `json:"name"`
		Email     string   `json:"email"`
		RasadRole string   `json:"rasad_role"`
		Roles     []string `json:"roles"`
		Groups    []string `json:"groups"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return errors.New("read OIDC claims")
	}
	role := mappedRole(claims.RasadRole, append(claims.Roles, claims.Groups...))
	name := claims.Name
	if name == "" {
		name = claims.Email
	}
	if name == "" {
		name = claims.Subject
	}
	return a.setSession(w, User{ID: claims.Subject, Name: name, Role: role})
}

func mappedRole(direct string, groups []string) Role {
	for _, candidate := range append([]string{direct}, groups...) {
		switch strings.ToLower(candidate) {
		case "platform_admin", "rasad-admin":
			return RoleAdmin
		case "release_manager", "rasad-release":
			return RoleRelease
		case "operator", "rasad-operator":
			return RoleOperator
		}
	}
	return RoleViewer
}

func (a *Auth) setSession(w http.ResponseWriter, user User) error {
	encoded, err := a.sign(user, time.Now().UTC().Add(8*time.Hour))
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: "rasad_session", Value: encoded, Path: "/", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode, MaxAge: 8 * 60 * 60})
	return nil
}

func (a *Auth) Logout(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: "rasad_session", Value: "", Path: "/", HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteStrictMode, MaxAge: -1})
}

func (a *Auth) User(r *http.Request) (User, bool) {
	cookie, err := r.Cookie("rasad_session")
	if err != nil {
		return User{}, false
	}
	return a.verify(cookie.Value)
}

func (a *Auth) Middleware(minimum Role, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, ok := a.User(r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
			return
		}
		if roleRank(user.Role) < roleRank(minimum) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "role does not permit this action"})
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userContextKey{}, user)))
	}
}

func CurrentUser(ctx context.Context) User {
	user, _ := ctx.Value(userContextKey{}).(User)
	return user
}

func roleRank(role Role) int {
	switch role {
	case RoleViewer:
		return 1
	case RoleOperator:
		return 2
	case RoleRelease:
		return 3
	case RoleAdmin:
		return 4
	}
	return 0
}

func (a *Auth) sign(user User, expires time.Time) (string, error) {
	payload, err := json.Marshal(struct {
		User    User  `json:"user"`
		Expires int64 `json:"expires"`
	}{user, expires.Unix()})
	if err != nil {
		return "", err
	}
	message := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, a.secret)
	_, _ = mac.Write([]byte(message))
	return message + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

func (a *Auth) verify(value string) (User, bool) {
	parts := strings.Split(value, ".")
	if len(parts) != 2 {
		return User{}, false
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return User{}, false
	}
	mac := hmac.New(sha256.New, a.secret)
	_, _ = mac.Write([]byte(parts[0]))
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return User{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return User{}, false
	}
	var session struct {
		User    User  `json:"user"`
		Expires int64 `json:"expires"`
	}
	if json.Unmarshal(payload, &session) != nil || time.Now().Unix() >= session.Expires || roleRank(session.User.Role) == 0 {
		return User{}, false
	}
	return session.User, true
}
