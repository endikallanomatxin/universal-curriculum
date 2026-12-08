package server

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	"universal-curriculum/internal/domain/curriculum/learning"
	"universal-curriculum/internal/platform/identity"
)

type pathMemberView struct {
	UserID int64
	Name   string
}

type pathInvitationLinkView struct {
	ID     int64
	URL    string
	Expiry string
}

type learningPathSharingView struct {
	URL           string
	Collaborators []pathMemberView
	Followers     []pathMemberView
	Invitations   []pathInvitationLinkView
}

type pathInvitationView struct {
	Token     string
	Name      string
	OwnerName string
	LoginURL  string
	IsOwner   bool
	Targets   []curriculumgraph.Unit
}

func (server *Server) learningPathInvitation(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Referrer-Policy", "no-referrer")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.Header().Set("X-Robots-Tag", "noindex")
	if request.Method == http.MethodPost {
		if !server.parseLearningPathMutation(writer, request) {
			return
		}
		userID, _ := SessionUserID(request)
		pathID, err := learning.AcceptPathInvitation(server.Database, userID, request.FormValue("token"))
		if err != nil {
			writeLearningPathSharingError(writer, err)
			return
		}
		http.Redirect(writer, request, "/learn?path="+strconv.FormatInt(pathID, 10), http.StatusSeeOther)
		return
	}
	token := request.URL.Query().Get("token")
	invitation, err := learning.GetPathInvitation(server.Database, token)
	if err != nil {
		writeLearningPathSharingError(writer, err)
		return
	}
	page, err := server.loadUserPageData(request, "learn", false)
	if err != nil {
		writeLearningPathSharingError(writer, err)
		return
	}
	owner, err := identity.GetUserByID(server.Database, invitation.OwnerID)
	if err != nil {
		writeLearningPathSharingError(writer, err)
		return
	}
	if owner == nil {
		writeLearningPathSharingError(writer, learning.ErrLearningPathInviteNotFound)
		return
	}
	targets, err := learning.ListInvitationTargets(server.Database, token)
	if err != nil {
		writeLearningPathSharingError(writer, err)
		return
	}
	userID, signedIn := SessionUserID(request)
	data := learnPageData{
		userPageData: page,
		PathInvitation: &pathInvitationView{
			Token: token, Name: invitation.Name, OwnerName: owner.DisplayName(), Targets: targets,
			LoginURL: "/auth/login?next=" + url.QueryEscape(request.URL.RequestURI()),
			IsOwner:  userID == invitation.OwnerID,
		},
	}
	if signedIn {
		data.Paths, err = learning.ListLearningPaths(server.Database, userID)
		if err != nil {
			writeLearningPathSharingError(writer, err)
			return
		}
	}
	server.render(writer, "learn.html", data)
}

func (server *Server) learningPathSharing(userID, pathID int64) (*learningPathSharingView, error) {
	sharing, err := learning.GetPathSharing(server.Database, userID, pathID)
	if err != nil || sharing == nil {
		return nil, err
	}
	view := &learningPathSharingView{}
	if sharing.Token != "" {
		view.URL = strings.TrimRight(server.Config.AppBaseURL, "/") + "/learn?share=" + sharing.Token
	}
	for _, invitation := range sharing.Invitations {
		view.Invitations = append(view.Invitations, pathInvitationLinkView{
			invitation.ID, strings.TrimRight(server.Config.AppBaseURL, "/") + "/learn/invite?token=" + invitation.Token,
			invitation.ExpiresAt.UTC().Format("2 Jan 2006, 15:04 UTC"),
		})
	}
	for _, group := range []struct {
		ids     []int64
		members *[]pathMemberView
	}{
		{sharing.CollaboratorIDs, &view.Collaborators},
		{sharing.FollowerIDs, &view.Followers},
	} {
		for _, id := range group.ids {
			account, err := identity.GetUserByID(server.Database, id)
			if err != nil {
				return nil, err
			}
			if account != nil {
				*group.members = append(*group.members, pathMemberView{id, account.DisplayName()})
			}
		}
	}
	return view, nil
}

func (server *Server) changeLearningPathSharing(writer http.ResponseWriter, request *http.Request) {
	if !server.parseLearningPathMutation(writer, request) {
		return
	}
	pathID, err := parsePositiveID(request.PathValue("id"))
	if err != nil {
		http.Error(writer, "Learning path not found", http.StatusNotFound)
		return
	}
	userID, _ := SessionUserID(request)
	redirect := "/learn?edit=" + strconv.FormatInt(pathID, 10) + "#learning-path-sharing"
	switch request.PathValue("action") {
	case "enable-link", "revoke-link":
		err = learning.SetLearningPathLink(server.Database, userID, pathID, request.PathValue("action") == "enable-link")
	case "invite":
		err = learning.CreatePathInvitation(server.Database, userID, pathID)
	case "cancel-invitation":
		invitationID, parseErr := parsePositiveID(request.FormValue("invitation_id"))
		if parseErr != nil {
			http.NotFound(writer, request)
			return
		}
		err = learning.CancelPathInvitation(server.Database, userID, pathID, invitationID)
	case "leave":
		err = learning.LeavePathCollaboration(server.Database, userID, pathID)
	case "remove", "remove-follower":
		memberID, parseErr := parsePositiveID(request.FormValue("member_id"))
		if parseErr != nil {
			http.Error(writer, "Invalid account", http.StatusBadRequest)
			return
		}
		if request.PathValue("action") == "remove-follower" {
			err = learning.RemovePathFollower(server.Database, userID, pathID, memberID)
		} else {
			err = learning.RemovePathCollaborator(server.Database, userID, pathID, memberID)
		}
	default:
		http.NotFound(writer, request)
		return
	}
	if err != nil {
		writeLearningPathSharingError(writer, err)
		return
	}
	http.Redirect(writer, request, redirect, http.StatusSeeOther)
}

func (server *Server) followLearningPath(writer http.ResponseWriter, request *http.Request) {
	if !server.parseLearningPathMutation(writer, request) {
		return
	}
	userID, _ := SessionUserID(request)
	pathID, err := learning.FollowLearningPath(server.Database, userID, request.FormValue("share"))
	if err != nil {
		writeLearningPathSharingError(writer, err)
		return
	}
	http.Redirect(writer, request, "/learn?path="+strconv.FormatInt(pathID, 10), http.StatusSeeOther)
}

func (server *Server) unfollowLearningPath(writer http.ResponseWriter, request *http.Request) {
	if !server.parseLearningPathMutation(writer, request) {
		return
	}
	pathID, err := parsePositiveID(request.PathValue("id"))
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	userID, _ := SessionUserID(request)
	if err := learning.UnfollowLearningPath(server.Database, userID, pathID); err != nil {
		writeLearningPathSharingError(writer, err)
		return
	}
	http.Redirect(writer, request, "/learn", http.StatusSeeOther)
}

func (server *Server) copyLearningPath(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Referrer-Policy", "no-referrer")
	if !server.parseLearningPathMutation(writer, request) {
		return
	}
	userID, _ := SessionUserID(request)
	token := request.FormValue("share")
	var sourceID int64
	if token == "" {
		var err error
		sourceID, err = parsePositiveID(request.FormValue("path_id"))
		if err != nil {
			http.NotFound(writer, request)
			return
		}
	}
	path, err := learning.CopyLearningPath(server.Database, userID, sourceID, token)
	if err != nil {
		writeLearningPathSharingError(writer, err)
		return
	}
	http.Redirect(writer, request, "/learn?path="+strconv.FormatInt(path.ID, 10), http.StatusSeeOther)
}

func writeLearningPathSharingError(writer http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, learning.ErrLearningPathNotFound), errors.Is(err, learning.ErrLearningPathInviteNotFound):
		http.Error(writer, "Learning path or invitation not found", http.StatusNotFound)
	case errors.Is(err, learning.ErrLearningPathAlreadyCollaborating), errors.Is(err, learning.ErrLearningPathSelfInvite), errors.Is(err, learning.ErrSharedPathNoTargets):
		http.Error(writer, err.Error(), http.StatusBadRequest)
	default:
		log.Printf("learning path sharing: %v", err)
		http.Error(writer, "Unable to update learning path sharing", http.StatusInternalServerError)
	}
}
