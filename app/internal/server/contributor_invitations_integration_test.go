package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"universal-curriculum/internal/infrastructure/mailer"
	"universal-curriculum/internal/platform/identity"
)

type contributorInvitationMailbox struct {
	messages []mailer.EmailMessage
}

func (mailbox *contributorInvitationMailbox) Send(_ context.Context, message mailer.EmailMessage) error {
	mailbox.messages = append(mailbox.messages, message)
	return nil
}

func TestContributorInvitationAccountAndAdministration(t *testing.T) {
	database := openAPIIntegrationDatabase(t)
	createUser := func(name, email string) int64 {
		t.Helper()
		user, err := identity.CreateLocalUser(database, name, email, []byte("hash"))
		if err != nil {
			t.Fatal(err)
		}
		return user.ID
	}
	admin := createUser("Administrator", "admin@example.com")
	contributor := createUser("Contributor", "contributor@example.com")
	member := createUser("Member", "member@example.com")
	if _, err := database.Exec(`UPDATE users SET is_admin = TRUE WHERE id = $1`, admin); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE users SET is_contributor = TRUE WHERE id = $1`, contributor); err != nil {
		t.Fatal(err)
	}

	mailbox := &contributorInvitationMailbox{}
	server := New(Config{AppBaseURL: "https://example.test"}, database, loadCurriculumModificationIntegrationTemplates(t), mailbox)
	request := func(method, target string, userID int64, form url.Values, want int) *httptest.ResponseRecorder {
		t.Helper()
		if form != nil {
			form.Set("csrf_token", "csrf")
		}
		req := httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		server.Handler.ServeHTTP(response, WithSession(req, userID, "csrf"))
		if response.Code != want {
			t.Fatalf("%s %s = %d, want %d", method, target, response.Code, want)
		}
		return response
	}

	const sendURL = "/account/contributor-invitations"
	const policyURL = "/admin/invitations/policy"
	address := url.Values{"email": {"target@example.com"}}
	policy := url.Values{"enabled": {"false"}, "renewal_days": {"2"}}
	request(http.MethodPost, sendURL, member, address, http.StatusForbidden)
	request(http.MethodPost, policyURL, contributor, policy, http.StatusForbidden)
	if body := request(http.MethodGet, "/account", contributor, nil, http.StatusOK).Body.String(); !strings.Contains(body, sendURL) {
		t.Fatal("account does not show the available invitation")
	}
	if body := request(http.MethodGet, "/admin/users", admin, nil, http.StatusOK).Body.String(); !strings.Contains(body, policyURL) {
		t.Fatal("administration does not show invitation settings")
	}
	request(http.MethodPost, policyURL, admin, policy, http.StatusSeeOther)
	if body := request(http.MethodPost, sendURL, contributor, address, http.StatusConflict).Body.String(); !strings.Contains(body, "Contributor invitations are paused.") {
		t.Fatal("account does not explain the pause")
	}
	policy.Set("enabled", "true")
	request(http.MethodPost, policyURL, admin, policy, http.StatusSeeOther)
	sent := request(http.MethodPost, sendURL, contributor, address, http.StatusSeeOther)
	redirect, err := url.Parse(sent.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if body := request(http.MethodGet, redirect.RequestURI(), contributor, nil, http.StatusOK).Body.String(); !strings.Contains(body, "Invitation sent.") || !strings.Contains(body, "Next invitation available") {
		t.Fatal("account does not confirm delivery and show the next invitation")
	}
	request(http.MethodPost, sendURL, contributor, address, http.StatusConflict)
	if len(mailbox.messages) != 1 || mailbox.messages[0].To != "target@example.com" {
		t.Fatalf("unexpected invitation mail: %d messages", len(mailbox.messages))
	}
}
