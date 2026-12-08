package server

import (
	"errors"
	"log"
	"net/http"
	"time"

	"universal-curriculum/internal/platform/identity"
)

const accountAPITokenFlashLifetime = 5 * time.Minute

type accountAPITokenFlash struct {
	NewToken string
	Error    string
	Expires  time.Time
}

type accountPageData struct {
	userPageData
	APITokens              []identity.APIToken
	OAuthConnections       []identity.OAuthConnection
	NewAPIToken            string
	TokenError             string
	InvitationAvailability *identity.ContributorInvitationAvailability
	InvitationError        string
	InvitationSent         bool
}

func (server *Server) revokeOAuthConnection(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, 1<<20)
	if err := request.ParseForm(); err != nil {
		http.Error(writer, "Invalid form", http.StatusBadRequest)
		return
	}
	if !ValidCSRFToken(request, request.FormValue("csrf_token")) {
		http.Error(writer, "Invalid CSRF token", http.StatusForbidden)
		return
	}
	connectionID, err := parsePositiveID(request.PathValue("id"))
	if err != nil {
		http.Error(writer, "Connection not found", http.StatusNotFound)
		return
	}
	userID, _ := SessionUserID(request)
	deleted, err := identity.DeleteOAuthConnection(server.Database, userID, connectionID)
	if err != nil {
		log.Printf("revoke OAuth connection: %v", err)
		http.Error(writer, "Unable to revoke connection", http.StatusInternalServerError)
		return
	}
	if !deleted {
		http.Error(writer, "Connection not found", http.StatusNotFound)
		return
	}
	http.Redirect(writer, request, "/account", http.StatusSeeOther)
}

func (server *Server) account(writer http.ResponseWriter, request *http.Request) {
	userID, _ := SessionUserID(request)
	flash := server.takeAccountAPITokenFlash(userID)
	server.renderAccount(writer, request, http.StatusOK, flash, "")
}

func (server *Server) sendAccountContributorInvitation(writer http.ResponseWriter, request *http.Request) {
	if !server.parseCurriculumMutation(writer, request) {
		return
	}
	userID, _ := SessionUserID(request)
	_, err := identity.InviteContributor(request.Context(), server.Database, server.EmailSender, server.Config.AppBaseURL, request.FormValue("email"), userID)
	switch {
	case err == nil:
		http.Redirect(writer, request, "/account?invitation=sent#account-contributor-invitations", http.StatusSeeOther)
	case errors.Is(err, identity.ErrInvalidEmail):
		server.renderAccount(writer, request, http.StatusBadRequest, accountAPITokenFlash{}, "Enter a valid email address.")
	case errors.Is(err, identity.ErrContributorInvitationsDisabled), errors.Is(err, identity.ErrContributorInvitationCooldown):
		server.renderAccount(writer, request, http.StatusConflict, accountAPITokenFlash{}, "An invitation is not available right now.")
	case errors.Is(err, identity.ErrContributorInvitationPermission):
		http.Error(writer, "Forbidden", http.StatusForbidden)
	default:
		log.Printf("invite contributor: %v", err)
		server.renderAccount(writer, request, http.StatusInternalServerError, accountAPITokenFlash{}, "Unable to send the invitation. Try again.")
	}
}

func (server *Server) createAPIToken(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, 1<<20)
	if err := request.ParseForm(); err != nil {
		http.Error(writer, "Invalid form", http.StatusBadRequest)
		return
	}
	if !ValidCSRFToken(request, request.FormValue("csrf_token")) {
		http.Error(writer, "Invalid CSRF token", http.StatusForbidden)
		return
	}
	userID, _ := SessionUserID(request)
	token, err := identity.CreateAPIToken(server.Database, userID, request.FormValue("name"))
	if errors.Is(err, identity.ErrAPITokenNameRequired) || errors.Is(err, identity.ErrAPITokenNameTooLong) {
		server.setAccountAPITokenFlash(userID, accountAPITokenFlash{Error: err.Error()})
		http.Redirect(writer, request, "/account", http.StatusSeeOther)
		return
	}
	if err != nil {
		log.Printf("create API token: %v", err)
		http.Error(writer, "Unable to create API token", http.StatusInternalServerError)
		return
	}
	server.setAccountAPITokenFlash(userID, accountAPITokenFlash{NewToken: token.Token})
	http.Redirect(writer, request, "/account", http.StatusSeeOther)
}

func (server *Server) revokeAPIToken(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, 1<<20)
	if err := request.ParseForm(); err != nil {
		http.Error(writer, "Invalid form", http.StatusBadRequest)
		return
	}
	if !ValidCSRFToken(request, request.FormValue("csrf_token")) {
		http.Error(writer, "Invalid CSRF token", http.StatusForbidden)
		return
	}
	tokenID, err := parsePositiveID(request.PathValue("id"))
	if err != nil {
		http.Error(writer, "API token not found", http.StatusNotFound)
		return
	}
	userID, _ := SessionUserID(request)
	if err := identity.RevokeAPIToken(server.Database, userID, tokenID); errors.Is(err, identity.ErrAPITokenNotFound) {
		http.Error(writer, "API token not found", http.StatusNotFound)
		return
	} else if err != nil {
		log.Printf("revoke API token: %v", err)
		http.Error(writer, "Unable to revoke API token", http.StatusInternalServerError)
		return
	}
	http.Redirect(writer, request, "/account", http.StatusSeeOther)
}

func (server *Server) renderAccount(writer http.ResponseWriter, request *http.Request, status int, flash accountAPITokenFlash, invitationError string) {
	page, err := server.loadUserPageData(request, "account", false)
	if err != nil {
		log.Printf("load account user: %v", err)
		http.Error(writer, "Unable to load account", http.StatusInternalServerError)
		return
	}
	userID, _ := SessionUserID(request)
	tokens, err := identity.ListAPITokens(server.Database, userID)
	if err != nil {
		log.Printf("list API tokens: %v", err)
		http.Error(writer, "Unable to load API tokens", http.StatusInternalServerError)
		return
	}
	connections, err := identity.ListOAuthConnections(server.Database, userID)
	if err != nil {
		log.Printf("list OAuth connections: %v", err)
		http.Error(writer, "Unable to load connected apps", http.StatusInternalServerError)
		return
	}
	data := accountPageData{
		userPageData: page, APITokens: tokens, OAuthConnections: connections,
		NewAPIToken: flash.NewToken, TokenError: flash.Error,
		InvitationError: invitationError, InvitationSent: request.URL.Query().Get("invitation") == "sent",
	}
	if page.User != nil && page.User.IsContributor && !page.User.IsAdmin {
		availability, err := identity.GetContributorInvitationAvailability(server.Database, userID)
		if err != nil {
			log.Printf("load contributor invitation availability: %v", err)
			http.Error(writer, "Unable to load account", http.StatusInternalServerError)
			return
		}
		data.InvitationAvailability = &availability
	}
	server.renderStatus(writer, status, "account.html", data)
}

func (server *Server) setAccountAPITokenFlash(userID int64, flash accountAPITokenFlash) {
	now := time.Now()
	server.accountAPITokenFlashMu.Lock()
	defer server.accountAPITokenFlashMu.Unlock()
	if server.accountAPITokenFlashes == nil {
		server.accountAPITokenFlashes = make(map[int64]accountAPITokenFlash)
	}
	for existingUserID, existing := range server.accountAPITokenFlashes {
		if !existing.Expires.After(now) {
			delete(server.accountAPITokenFlashes, existingUserID)
		}
	}
	flash.Expires = now.Add(accountAPITokenFlashLifetime)
	server.accountAPITokenFlashes[userID] = flash
}

func (server *Server) takeAccountAPITokenFlash(userID int64) accountAPITokenFlash {
	server.accountAPITokenFlashMu.Lock()
	defer server.accountAPITokenFlashMu.Unlock()
	flash, ok := server.accountAPITokenFlashes[userID]
	delete(server.accountAPITokenFlashes, userID)
	if !ok || !flash.Expires.After(time.Now()) {
		return accountAPITokenFlash{}
	}
	return flash
}
