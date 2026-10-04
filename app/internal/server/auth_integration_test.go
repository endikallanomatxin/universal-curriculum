package server

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"universal-curriculum/internal/db"
	"universal-curriculum/internal/services"
)

func TestLoginRejectsCrossOriginSessionCreation(t *testing.T) {
	database := openAPIIntegrationDatabase(t)
	user, err := services.RegisterLocalUser(database, "Login member", "login@example.com", "long-enough-password")
	if err != nil {
		t.Fatal(err)
	}
	application := (&Server{Database: database}).routes()
	for _, test := range []struct {
		name, origin, fetchSite string
		allowed                 bool
	}{
		{name: "external_origin", origin: "https://attacker.example"},
		{name: "cross_site", origin: "https://curriculum.example", fetchSite: "cross-site"},
		{name: "same_site_other_origin", origin: "https://other.curriculum.example", fetchSite: "same-site"},
		{name: "same_origin", origin: "https://curriculum.example", fetchSite: "same-origin", allowed: true},
		{name: "origin_fallback", origin: "https://curriculum.example", allowed: true},
		{name: "non_browser", allowed: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := url.Values{"email": {user.Email}, "password": {"long-enough-password"}}.Encode()
			request := httptest.NewRequest(http.MethodPost, "https://curriculum.example/auth/login", strings.NewReader(body))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if test.origin != "" {
				request.Header.Set("Origin", test.origin)
			}
			if test.fetchSite != "" {
				request.Header.Set("Sec-Fetch-Site", test.fetchSite)
			}
			response := httptest.NewRecorder()
			application.ServeHTTP(response, request)
			if !test.allowed {
				if response.Code != http.StatusForbidden || len(response.Result().Cookies()) != 0 {
					t.Fatalf("cross-origin login response = %d, cookies = %#v", response.Code, response.Result().Cookies())
				}
				return
			}
			if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/account" {
				t.Fatalf("login response = %d %s", response.Code, response.Body.String())
			}
			cookies := response.Result().Cookies()
			if len(cookies) != 1 || cookies[0].Name != sessionCookieName {
				t.Fatalf("login cookies = %#v", cookies)
			}
			session, err := db.UseSession(database, cookies[0].Value)
			if err != nil || session.UserID != user.ID {
				t.Fatalf("login session = %#v, err = %v", session, err)
			}
		})
	}
}

func TestLoginPageAllowsCrossOriginNavigation(t *testing.T) {
	application := (&Server{Templates: template.Must(template.New("login.html").Parse("Login page"))}).routes()
	request := httptest.NewRequest(http.MethodGet, "https://curriculum.example/auth/login", nil)
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	response := httptest.NewRecorder()
	application.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Body.String() != "Login page" {
		t.Fatalf("login page response = %d %s", response.Code, response.Body.String())
	}
}
