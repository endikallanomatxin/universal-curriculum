package server

import (
	"errors"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"universal-curriculum/internal/platform/identity"
)

func TestLoginRejectsCrossOriginSessionCreation(t *testing.T) {
	database := openAPIIntegrationDatabase(t)
	user, err := identity.RegisterLocalUser(database, "Login member", "login@example.com", "long-enough-password")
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
			session, err := identity.UseSession(database, cookies[0].Value)
			if err != nil || session.UserID != user.ID {
				t.Fatalf("login session = %#v, err = %v", session, err)
			}
		})
	}
}

func TestConcurrentRequestsKeepSessionDuringRotation(t *testing.T) {
	database := openAPIIntegrationDatabase(t)
	user, err := identity.RegisterLocalUser(database, "Rotating member", "rotation@example.com", "long-enough-password")
	if err != nil {
		t.Fatal(err)
	}
	token, err := identity.CreateSession(database, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE sessions SET rotated_at = clock_timestamp() - INTERVAL '8 days'`); err != nil {
		t.Fatal(err)
	}
	application := (&Server{Database: database, Templates: template.Must(template.New("login.html").Parse("Login"))}).routes()
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			<-start
			request := httptest.NewRequest(http.MethodGet, "/auth/login", nil)
			request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
			response := httptest.NewRecorder()
			application.ServeHTTP(response, request)
			responses <- response
		}()
	}
	close(start)
	var rotatedToken string
	for range 2 {
		response := <-responses
		if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/account" {
			t.Fatalf("session lost during rotation: %d %s", response.Code, response.Body.String())
		}
		for _, cookie := range response.Result().Cookies() {
			if cookie.Name != sessionCookieName || cookie.Value == "" || cookie.Value == token || cookie.MaxAge < 0 || rotatedToken != "" {
				t.Fatalf("unexpected rotation cookie: %#v", cookie)
			}
			rotatedToken = cookie.Value
		}
	}
	if rotatedToken == "" {
		t.Fatal("session token was not rotated")
	}
	current, err := identity.UseSession(database, rotatedToken)
	if err != nil {
		t.Fatal(err)
	}
	previous, err := identity.UseSession(database, token)
	if err != nil || previous.UserID != user.ID || previous.CSRFToken != current.CSRFToken || previous.RefreshCookie || previous.RotatedToken != "" {
		t.Fatalf("previous token use = %#v, err = %v", previous, err)
	}
	if _, err := database.Exec(`UPDATE sessions SET previous_token_expires_at = clock_timestamp() - INTERVAL '1 second'`); err != nil {
		t.Fatal(err)
	}
	if _, err := identity.UseSession(database, token); !errors.Is(err, identity.ErrSessionSuperseded) {
		t.Fatalf("expired previous token error = %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, "/auth/login", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
	response := httptest.NewRecorder()
	application.ServeHTTP(response, request)
	if response.Code != http.StatusOK || len(response.Result().Cookies()) != 0 {
		t.Fatalf("superseded response must be unauthenticated without clearing cookies: %d, %#v", response.Code, response.Result().Cookies())
	}
	if _, err := identity.UseSession(database, rotatedToken); err != nil {
		t.Fatalf("current token expired with previous token: %v", err)
	}
}

func TestLogoutWithPreviousTokenRevokesRotatedSession(t *testing.T) {
	database := openAPIIntegrationDatabase(t)
	user, err := identity.RegisterLocalUser(database, "Logging out", "logout@example.com", "long-enough-password")
	if err != nil {
		t.Fatal(err)
	}
	token, err := identity.CreateSession(database, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE sessions SET rotated_at = clock_timestamp() - INTERVAL '8 days'`); err != nil {
		t.Fatal(err)
	}
	use, err := identity.UseSession(database, token)
	if err != nil || use.RotatedToken == "" {
		t.Fatalf("rotate session = %#v, err = %v", use, err)
	}
	if err := identity.DeleteSession(database, token); err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{token, use.RotatedToken} {
		if _, err := identity.UseSession(database, secret); !errors.Is(err, identity.ErrSessionNotFound) {
			t.Fatalf("revoked session error = %v", err)
		}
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
