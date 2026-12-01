package platform

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSignedSessionAndRBAC(t *testing.T) {
	auth := NewAuth(strings.Repeat("s", 32), false)
	login := httptest.NewRecorder()
	request := httptest.NewRequest("POST", "/api/auth/demo", strings.NewReader(`{"role":"operator"}`))
	auth.DemoLogin(login, request)
	cookie := login.Result().Cookies()[0]

	called := false
	handler := auth.Middleware(RoleViewer, func(_ http.ResponseWriter, r *http.Request) {
		called = CurrentUser(r.Context()).ID == "demo-operator"
	})
	recorder := httptest.NewRecorder()
	authed := httptest.NewRequest("GET", "/", nil)
	authed.AddCookie(cookie)
	handler(recorder, authed)
	if !called {
		t.Fatal("signed user was not admitted")
	}

	forbidden := httptest.NewRecorder()
	handler = auth.Middleware(RoleRelease, func(http.ResponseWriter, *http.Request) { t.Fatal("operator reached release action") })
	handler(forbidden, authed)
	if forbidden.Code != 403 {
		t.Fatalf("got %d", forbidden.Code)
	}
}

func TestOIDCRoleMappingFailsToViewer(t *testing.T) {
	if got := mappedRole("", []string{"ordinary-employees"}); got != RoleViewer {
		t.Fatalf("got %s", got)
	}
	if got := mappedRole("", []string{"rasad-release"}); got != RoleRelease {
		t.Fatalf("got %s", got)
	}
}
