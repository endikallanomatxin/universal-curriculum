package server

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"universal-curriculum/internal/domain/curriculum"
	"universal-curriculum/internal/platform/identity"
)

type administrationPageData struct {
	userPageData
	ShowUsers         bool
	Users             []identity.User
	ActiveInvitations []identity.ContributorInvitation
	InvitationPolicy  identity.ContributorInvitationPolicy
	SelectedUser      *identity.User
	UserProposals     []curriculum.CurriculumProposal
	UserProposalTotal int
	UserProposalMore  bool
	UserProposalLimit int
	UserProposalNext  int
	Error             string
}

func (server *Server) administration(writer http.ResponseWriter, request *http.Request) {
	data, err := server.loadAdministrationPage(request)
	if err != nil {
		if errors.Is(err, errInvalidProposalListLimit) {
			http.Error(writer, "Invalid proposal limit", http.StatusBadRequest)
			return
		}
		if errors.Is(err, curriculum.ErrProposalNotFound) {
			http.Error(writer, "User not found", http.StatusNotFound)
			return
		}
		log.Printf("load administration: %v", err)
		http.Error(writer, "Unable to load administration", http.StatusInternalServerError)
		return
	}
	server.render(writer, "administration.html", data)
}

func (server *Server) loadAdministrationPage(request *http.Request) (administrationPageData, error) {
	page, err := server.loadUserPageData(request, "administration", false)
	if err != nil {
		return administrationPageData{}, err
	}
	data := administrationPageData{userPageData: page}
	if request.URL.Path == "/admin" {
		return data, nil
	}
	data.ShowUsers = true
	users, err := identity.ListUsers(server.Database)
	if err != nil {
		return administrationPageData{}, err
	}
	data.Users = users
	data.InvitationPolicy, err = identity.GetContributorInvitationPolicy(server.Database)
	if err != nil {
		return administrationPageData{}, err
	}
	invitations, err := identity.ListContributorInvitations(server.Database)
	if err != nil {
		return administrationPageData{}, err
	}
	now := time.Now()
	for _, invitation := range invitations {
		if invitation.AcceptedAt == nil && invitation.RevokedAt == nil && invitation.ExpiresAt.After(now) {
			data.ActiveInvitations = append(data.ActiveInvitations, invitation)
		}
	}
	if value := request.PathValue("id"); value != "" {
		selectedID, parseErr := strconv.ParseInt(value, 10, 64)
		if parseErr != nil || selectedID <= 0 {
			return administrationPageData{}, curriculum.ErrProposalNotFound
		}
		for index := range users {
			if users[index].ID == selectedID {
				data.SelectedUser = &users[index]
				break
			}
		}
		if data.SelectedUser == nil {
			return administrationPageData{}, curriculum.ErrProposalNotFound
		}
		proposalLimit, limitErr := growingProposalLimit(request, "proposal-limit")
		if limitErr != nil {
			return administrationPageData{}, limitErr
		}
		proposals, total, listErr := curriculum.ListCurriculumProposalsByAuthor(server.Database, selectedID, proposalLimit, 0)
		if listErr != nil {
			return administrationPageData{}, listErr
		}
		data.UserProposals = proposals
		data.UserProposalTotal = total
		data.UserProposalMore = len(proposals) < total
		data.UserProposalLimit = proposalLimit
		data.UserProposalNext = proposalLimit + curriculumProposalListPageSize
	}
	return data, nil
}

func (server *Server) createContributorInvitation(writer http.ResponseWriter, request *http.Request) {
	if !server.parseCurriculumMutation(writer, request) {
		return
	}
	administratorID, _ := SessionUserID(request)
	_, err := identity.InviteContributor(request.Context(), server.Database, server.EmailSender, server.Config.AppBaseURL, request.FormValue("email"), administratorID)
	if err != nil {
		log.Printf("invite contributor: %v", err)
		http.Error(writer, "Unable to send contributor invitation", http.StatusBadRequest)
		return
	}
	http.Redirect(writer, request, "/admin/users", http.StatusSeeOther)
}

func (server *Server) revokeContributorInvitation(writer http.ResponseWriter, request *http.Request) {
	if !server.parseCurriculumMutation(writer, request) {
		return
	}
	id, err := parsePositiveID(request.PathValue("id"))
	if err != nil {
		http.Error(writer, "Invalid invitation", http.StatusBadRequest)
		return
	}
	ok, err := identity.RevokeContributorInvitation(server.Database, id)
	if err != nil {
		http.Error(writer, "Unable to revoke invitation", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(writer, "Invitation not found", http.StatusNotFound)
		return
	}
	http.Redirect(writer, request, "/admin/users", http.StatusSeeOther)
}

func (server *Server) updateContributorInvitationPolicy(writer http.ResponseWriter, request *http.Request) {
	if !server.parseCurriculumMutation(writer, request) {
		return
	}
	days, err := strconv.Atoi(request.FormValue("renewal_days"))
	if err != nil {
		http.Error(writer, identity.ErrContributorInvitationRenewal.Error(), http.StatusBadRequest)
		return
	}
	policy := identity.ContributorInvitationPolicy{
		Enabled: request.FormValue("enabled") == "true", RenewalDays: days,
	}
	if err := identity.UpdateContributorInvitationPolicy(server.Database, policy); err != nil {
		if errors.Is(err, identity.ErrContributorInvitationRenewal) {
			http.Error(writer, err.Error(), http.StatusBadRequest)
		} else {
			log.Printf("update contributor invitation policy: %v", err)
			http.Error(writer, "Unable to update invitation settings", http.StatusInternalServerError)
		}
		return
	}
	http.Redirect(writer, request, "/admin/users#contributor-invitation-policy", http.StatusSeeOther)
}

func (server *Server) acceptCurriculumProposal(writer http.ResponseWriter, request *http.Request) {
	if !server.parseCurriculumMutation(writer, request) {
		return
	}
	id, err := parsePositiveID(request.PathValue("id"))
	if err != nil {
		http.Error(writer, "Invalid proposal", http.StatusBadRequest)
		return
	}
	if _, err := curriculum.AcceptCurriculumProposal(server.Database, id); err != nil {
		server.renderCurriculumMutationError(writer, request, err)
		return
	}
	http.Redirect(writer, request, administrationUserURL(request), http.StatusSeeOther)
}

func (server *Server) rejectCurriculumProposal(writer http.ResponseWriter, request *http.Request) {
	if !server.parseCurriculumMutation(writer, request) {
		return
	}
	id, err := parsePositiveID(request.PathValue("id"))
	if err != nil {
		http.Error(writer, "Invalid proposal", http.StatusBadRequest)
		return
	}
	if err := curriculum.RejectCurriculumProposal(server.Database, id); err != nil {
		server.renderCurriculumMutationError(writer, request, err)
		return
	}
	http.Redirect(writer, request, administrationUserURL(request), http.StatusSeeOther)
}

func administrationUserURL(request *http.Request) string {
	if returnTo := request.FormValue("return_to"); returnTo == "/curriculum-modification" || strings.HasPrefix(returnTo, "/curriculum-modification?proposal=") {
		return returnTo
	}
	if userID, err := strconv.ParseInt(request.FormValue("user_id"), 10, 64); err == nil && userID > 0 {
		return "/admin/users/" + strconv.FormatInt(userID, 10)
	}
	return "/admin/users"
}
