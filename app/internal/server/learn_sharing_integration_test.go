package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"universal-curriculum/internal/domain/curriculum/graph"
	"universal-curriculum/internal/domain/curriculum/learning"
	"universal-curriculum/internal/platform/identity"
	"universal-curriculum/internal/testutil"
)

func TestLearningPathSharingKeepsCopyAndCollaborationSeparate(t *testing.T) {
	database := openAPIIntegrationDatabase(t)
	owner, unit := createCurriculumModificationFixture(t, database)
	editor, err := identity.RegisterLocalUser(database, "Invited learner", "invited@example.com", "long-enough-password")
	if err != nil {
		t.Fatal(err)
	}
	reader, err := identity.RegisterLocalUser(database, "Another learner", "reader@example.com", "long-enough-password")
	if err != nil {
		t.Fatal(err)
	}
	path, err := learning.CreateLearningPath(database, owner.ID, "Shared study goals", []int64{unit.ID})
	if err != nil {
		t.Fatal(err)
	}
	server := New(Config{AppBaseURL: "https://example.test"}, database, loadCurriculumModificationIntegrationTemplates(t), nil)
	pathID := fmt.Sprint(path.ID)
	request := func(method, target string, userID int64, form url.Values, expected int, hx ...bool) *httptest.ResponseRecorder {
		t.Helper()
		if form == nil {
			form = url.Values{}
		}
		form.Set("csrf_token", "test-token")
		req := httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if len(hx) > 0 && hx[0] {
			req.Header.Set("HX-Request", "true")
		}
		if userID != 0 {
			req = WithSession(req, userID, "test-token")
		}
		response := httptest.NewRecorder()
		server.Handler.ServeHTTP(response, req)
		if response.Code != expected {
			t.Fatalf("%s %s as user %d = %d, want %d: %.500s", method, target, userID, response.Code, expected, response.Body.String())
		}
		return response
	}
	sharing := "/learn/paths/" + pathID + "/sharing/"
	pathURL := "/learn?path=" + pathID
	editURL := "/learn?edit=" + pathID
	request(http.MethodGet, pathURL, reader.ID, nil, http.StatusNotFound)
	request(http.MethodPost, sharing+"enable-link", reader.ID, nil, http.StatusNotFound)
	request(http.MethodPost, sharing+"enable-link", owner.ID, nil, http.StatusSeeOther)
	settings, err := learning.GetPathSharing(database, owner.ID, path.ID)
	if err != nil || settings == nil || settings.Token == "" {
		t.Fatalf("read-only link missing: %v", err)
	}
	shareURL := "/learn?share=" + settings.Token
	if _, err := learning.SetUnitProgress(database, owner.ID, unit.ID, true); err != nil {
		t.Fatal(err)
	}
	published := request(http.MethodGet, shareURL, 0, nil, http.StatusOK)
	if body := published.Body.String(); !strings.Contains(body, "Shared study goals") || !strings.Contains(body, fmt.Sprintf("%s&amp;unit=%d", shareURL, unit.ID)) {
		t.Fatal("anonymous visitor cannot navigate the shared path")
	}
	targetView := request(http.MethodGet, shareURL+"&view=targets", 0, nil, http.StatusOK)
	if body := targetView.Body.String(); !strings.Contains(body, "Target units only.") ||
		!strings.Contains(body, fmt.Sprintf("&amp;view=targets&amp;unit=%d&amp;content=%d", unit.ID, unit.ID)) {
		t.Fatal("target view should keep the shared URL and target mode when opening content")
	}
	focusedFullView := request(http.MethodGet, fmt.Sprintf("%s&view=full&unit=%d", shareURL, unit.ID), 0, nil, http.StatusOK)
	if body := focusedFullView.Body.String(); !strings.Contains(body, "Show full graph") ||
		!strings.Contains(body, `href="`+shareURL+`&amp;view=full"`) {
		t.Fatal("focused visitors should be able to return to the full shared graph")
	}
	if strings.Count(focusedFullView.Body.String(), "Back to next steps") != 1 {
		t.Fatal("a focused unit in the full path should offer only one way back to next steps")
	}
	if published.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("shared path exposes its URL through referrers")
	}
	if strings.Contains(published.Body.String(), "Path completed") {
		t.Fatal("anonymous visitors inherit the owner's progress")
	}
	if page := request(http.MethodGet, shareURL, owner.ID, nil, http.StatusOK); !strings.Contains(page.Body.String(), "Path completed") {
		t.Fatal("the signed-in reader's own progress was not applied")
	}
	followForm := url.Values{"share": {settings.Token}}
	request(http.MethodPost, "/learn/paths/follow", reader.ID, followForm, http.StatusSeeOther)
	request(http.MethodPost, "/learn/paths/follow", reader.ID, followForm, http.StatusSeeOther)
	followed := request(http.MethodGet, editURL, reader.ID, nil, http.StatusOK)
	if !strings.Contains(followed.Body.String(), "Unfollow path") {
		t.Fatal("followed path does not offer unfollow")
	}
	if strings.Contains(followed.Body.String(), `id="learning-path-form"`) {
		t.Fatal("follower can see editable fields")
	}
	request(http.MethodPost, sharing+"remove", reader.ID, url.Values{"member_id": {fmt.Sprint(editor.ID)}}, http.StatusNotFound)
	request(http.MethodPost, "/learn/paths/"+pathID+"/unfollow", reader.ID, nil, http.StatusSeeOther)
	request(http.MethodGet, pathURL, reader.ID, nil, http.StatusNotFound)
	request(http.MethodPost, "/learn/paths/follow", reader.ID, followForm, http.StatusSeeOther)
	copied := request(http.MethodPost, "/learn/paths/copy", reader.ID, url.Values{"share": {settings.Token}}, http.StatusSeeOther)
	if copied.Header().Get("Location") == pathURL {
		t.Fatal("copy redirected to the original path")
	}
	request(http.MethodPost, sharing+"invite", reader.ID, nil, http.StatusNotFound)
	for range 4 {
		request(http.MethodPost, sharing+"invite", owner.ID, nil, http.StatusSeeOther)
	}
	settings, err = learning.GetPathSharing(database, owner.ID, path.ID)
	if err != nil || len(settings.Invitations) != 4 {
		t.Fatalf("expected four pending invitations: %v", err)
	}
	firstInvite, canceled, expired, contested := settings.Invitations[0], settings.Invitations[1], settings.Invitations[2], settings.Invitations[3]
	inviteURL := "/learn/invite?token=" + firstInvite.Token
	request(http.MethodGet, pathURL, editor.ID, nil, http.StatusNotFound)
	if page := request(http.MethodGet, inviteURL, 0, nil, http.StatusOK); !strings.Contains(page.Body.String(), "Log in to accept") {
		t.Fatal("invitation does not offer a sign-in flow")
	}
	if _, err := learning.CreateLearningPath(database, editor.ID, "My existing path", []int64{unit.ID}); err != nil {
		t.Fatal(err)
	}
	invitePage := request(http.MethodGet, inviteURL, editor.ID, nil, http.StatusOK).Body.String()
	for _, text := range []string{"Your paths", "My existing path", "Target units", unit.Name, "Accept collaboration invite"} {
		if !strings.Contains(invitePage, text) {
			t.Errorf("invitation preview is missing %q", text)
		}
	}
	request(http.MethodGet, pathURL, editor.ID, nil, http.StatusNotFound)
	request(http.MethodPost, "/learn/invite", owner.ID, url.Values{"token": {firstInvite.Token}}, http.StatusBadRequest)
	request(http.MethodPost, sharing+"cancel-invitation", owner.ID, url.Values{"invitation_id": {fmt.Sprint(canceled.ID)}}, http.StatusSeeOther)
	request(http.MethodPost, "/learn/invite", reader.ID, url.Values{"token": {canceled.Token}}, http.StatusNotFound)
	if _, err := database.Exec(`UPDATE learning_path_invitations SET expires_at = NOW() - INTERVAL '1 day' WHERE id = $1`, expired.ID); err != nil {
		t.Fatal(err)
	}
	request(http.MethodPost, "/learn/invite", reader.ID, url.Values{"token": {expired.Token}}, http.StatusNotFound)
	request(http.MethodPost, "/learn/paths/follow", editor.ID, followForm, http.StatusSeeOther)
	request(http.MethodPost, "/learn/invite", editor.ID, url.Values{"token": {firstInvite.Token}}, http.StatusSeeOther)
	request(http.MethodPost, "/learn/invite", reader.ID, url.Values{"token": {firstInvite.Token}}, http.StatusNotFound)
	checkSharing, err := learning.GetPathSharing(database, owner.ID, path.ID)
	if err != nil || len(checkSharing.Invitations) != 1 || len(checkSharing.CollaboratorIDs) != 1 {
		t.Fatalf("unexpected owner sharing state: %v", err)
	}
	editorPage := request(http.MethodGet, editURL, editor.ID, nil, http.StatusOK).Body.String()
	if !strings.Contains(editorPage, `name="revision" value="1"`) || strings.Contains(editorPage, "Create read-only link") || strings.Contains(editorPage, "Delete path") {
		t.Fatal("collaborator editor lacks a revision or shows owner controls")
	}

	if !strings.Contains(editorPage, "Make my own copy") || !strings.Contains(editorPage, "Leave collaboration") || strings.Contains(editorPage, "Unfollow path") {
		t.Fatal("collaborator editor should offer copy and leave collaboration")
	}
	if page := request(http.MethodGet, pathURL, editor.ID, nil, http.StatusOK).Body.String(); strings.Contains(page, "Make my own copy") || strings.Contains(page, "Unfollow path") {
		t.Fatal("collaborator should only see copy and unfollow in the editor")
	}

	for _, page := range []string{followed.Body.String(), editorPage} {
		if !strings.Contains(page, shareURL) || !strings.Contains(page, "Copy link") ||
			strings.Contains(page, "Revoke link") || strings.Contains(page, "Create invite link") {
			t.Fatal("members should be able to copy the read-only link without seeing owner controls")
		}
	}
	request(http.MethodPost, sharing+"revoke-link", editor.ID, nil, http.StatusNotFound)

	concurrent := testutil.OpenConcurrentPostgresDatabase(t, database)
	other, err := identity.RegisterLocalUser(database, "Fourth learner", "other@example.com", "long-enough-password")
	if err != nil {
		t.Fatal(err)
	}
	contender, err := identity.RegisterLocalUser(database, "Fifth learner", "contender@example.com", "long-enough-password")
	if err != nil {
		t.Fatal(err)
	}
	acceptances := make(chan error, 2)
	for _, id := range []int64{contender.ID, other.ID} {
		go func(id int64) {
			_, err := learning.AcceptPathInvitation(concurrent, id, contested.Token)
			acceptances <- err
		}(id)
	}
	left, right := <-acceptances, <-acceptances
	if !(left == nil && errors.Is(right, learning.ErrLearningPathInviteNotFound) ||
		right == nil && errors.Is(left, learning.ErrLearningPathInviteNotFound)) {
		t.Fatalf("concurrent invitation acceptance = %v, %v", left, right)
	}
	results := make(chan error, 2)
	for _, name := range []string{"Owner's revision", "Collaborator's revision"} {
		go func(name string) {
			id := owner.ID
			if name == "Collaborator's revision" {
				id = editor.ID
			}
			results <- learning.UpdateLearningPath(concurrent, id, path.ID, name, []int64{unit.ID}, path.Revision)
		}(name)
	}
	first, second := <-results, <-results
	if !(first == nil && second == learning.ErrLearningPathConflict || second == nil && first == learning.ErrLearningPathConflict) {
		t.Fatalf("concurrent saves = %v, %v, want one success and one conflict", first, second)
	}
	updateURL := "/learn/paths/" + pathID
	update := url.Values{"name": {"Autosaved path"}, "unit_ids": {fmt.Sprint(unit.ID)}, "revision": {"2"}}
	savedStatus := request(http.MethodPost, updateURL, editor.ID, update, http.StatusOK, true).Body.String()
	if !strings.Contains(savedStatus, `name="revision" value="3" hx-swap-oob="outerHTML"`) {
		t.Fatal("autosave must return the new revision to the editor")
	}
	update.Set("revision", "3")
	request(http.MethodPost, updateURL, editor.ID, update, http.StatusOK, true)
	conflict := request(http.MethodPost, updateURL, owner.ID, update, http.StatusOK, true).Body.String()
	if !strings.Contains(conflict, "Autosave paused") || !strings.Contains(conflict, editURL) || strings.Contains(conflict, `name="revision"`) {
		t.Fatal("stale autosave must offer review without updating the editor revision")
	}
	request(http.MethodPost, "/learn/paths/"+pathID+"/delete", editor.ID, nil, http.StatusNotFound)
	sharingPage := request(http.MethodGet, editURL, owner.ID, nil, http.StatusOK).Body.String()
	for _, text := range []string{"Collaborators", "Followers", "Invite to collaborate", "Read-only link", "Remove Another learner", "Remove Invited learner"} {
		if !strings.Contains(sharingPage, text) {
			t.Errorf("sharing page is missing %q", text)
		}
	}
	if strings.Count(sharingPage, "Remove Invited learner") != 1 {
		t.Fatal("account with both roles should only appear as a collaborator")
	}
	request(http.MethodPost, sharing+"revoke-link", owner.ID, nil, http.StatusSeeOther)
	request(http.MethodGet, shareURL, 0, nil, http.StatusNotFound)
	request(http.MethodPost, "/learn/paths/follow", reader.ID, followForm, http.StatusNotFound)
	request(http.MethodGet, pathURL, reader.ID, nil, http.StatusOK)
	followerForm := url.Values{"member_id": {fmt.Sprint(reader.ID)}}
	request(http.MethodPost, sharing+"remove-follower", editor.ID, followerForm, http.StatusNotFound)
	request(http.MethodPost, sharing+"remove-follower", reader.ID, followerForm, http.StatusNotFound)
	request(http.MethodPost, sharing+"remove-follower", owner.ID, followerForm, http.StatusSeeOther)
	request(http.MethodGet, pathURL, reader.ID, nil, http.StatusNotFound)

	copyByID := url.Values{"path_id": {pathID}}
	request(http.MethodPost, "/learn/paths/copy", owner.ID, copyByID, http.StatusNotFound)
	if page := request(http.MethodGet, editURL, editor.ID, nil, http.StatusOK); !strings.Contains(page.Body.String(), "Make my own copy") {
		t.Fatal("collaborator cannot find the copy action")
	}
	collaboratorCopy := request(http.MethodPost, "/learn/paths/copy", editor.ID, copyByID, http.StatusSeeOther)
	request(http.MethodPost, sharing+"remove", owner.ID, url.Values{"member_id": {fmt.Sprint(editor.ID)}}, http.StatusSeeOther)
	request(http.MethodGet, pathURL, editor.ID, nil, http.StatusNotFound)
	request(http.MethodPost, "/learn/paths/copy", editor.ID, copyByID, http.StatusNotFound)
	request(http.MethodGet, collaboratorCopy.Header().Get("Location"), editor.ID, nil, http.StatusOK)
	request(http.MethodPost, sharing+"invite", owner.ID, nil, http.StatusSeeOther)
	reinvite, err := learning.GetPathSharing(database, owner.ID, path.ID)
	if err != nil || len(reinvite.Invitations) != 1 {
		t.Fatalf("reinvite collaborator: %v", err)
	}
	request(http.MethodPost, "/learn/invite", editor.ID, url.Values{"token": {reinvite.Invitations[0].Token}}, http.StatusSeeOther)
	request(http.MethodPost, sharing+"leave", editor.ID, nil, http.StatusSeeOther)
	if page := request(http.MethodGet, editURL, editor.ID, nil, http.StatusOK).Body.String(); !strings.Contains(page, "Unfollow path") || strings.Contains(page, "Leave collaboration") {
		t.Fatal("leaving collaboration should retain read access as a follower")
	}
	request(http.MethodPost, "/learn/paths/"+pathID+"/unfollow", editor.ID, nil, http.StatusSeeOther)
	request(http.MethodGet, pathURL, editor.ID, nil, http.StatusNotFound)
	request(http.MethodPost, "/learn/paths/copy", reader.ID, url.Values{"share": {settings.Token}}, http.StatusNotFound)
	saved := request(http.MethodGet, copied.Header().Get("Location"), reader.ID, nil, http.StatusOK)
	if !strings.Contains(saved.Body.String(), "Shared study goals") {
		t.Fatal("the reader's copy changed with the original")
	}
}

type previewProvider struct{}

func (previewProvider) Space() string { return "preview" }
func (previewProvider) Embed(_ context.Context, text string) ([]float64, error) {
	if text == "Understanding air quality" {
		return []float64{1, 0}, nil
	}
	return []float64{4, 3}, nil
}

func TestSemanticGoalPreviewAndSharing(t *testing.T) {
	db := openAPIIntegrationDatabase(t)
	owner, unit := createCurriculumModificationFixture(t, db)
	provider := previewProvider{}
	server := New(Config{AppBaseURL: "https://example.test", Embedder: provider}, db, loadCurriculumModificationIntegrationTemplates(t), nil)
	if _, err := graph.IndexUnit(t.Context(), db, provider, 0); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"csrf_token": {"test-token"}, "description": {"Understanding air quality"}, "threshold": {"0.5"}, "gain": {"0.5"}, "name": {"Preview"}}
	post := func(path string, code int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		server.Handler.ServeHTTP(w, WithSession(r, owner.ID, "test-token"))
		if w.Code != code {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w
	}
	response := post("/learn/goals/preview", http.StatusOK)
	var scores map[int64]float64
	if err := json.Unmarshal(response.Body.Bytes(), &scores); err != nil || math.Abs(scores[unit.ID]-0.8) > 1e-6 {
		t.Fatal(scores, err)
	}
	form.Set("threshold", "1")
	post("/learn/paths", http.StatusBadRequest)
	form.Set("threshold", "0.5")
	form.Set("saturation", "0.5")
	post("/learn/paths", http.StatusBadRequest)
	form.Set("saturation", "0.7")
	form.Set("unit_ids", fmt.Sprint(unit.ID))
	form.Set(fmt.Sprintf("weight_%d", unit.ID), "0.2")
	post("/learn/paths", http.StatusSeeOther)
	if _, err := learning.IndexGoal(t.Context(), db, provider, 0); err != nil {
		t.Fatal(err)
	}
	paths, err := learning.ListLearningPaths(db, owner.ID)
	if err != nil || len(paths) != 1 || len(paths[0].Semantic) != 1 || paths[0].Semantic[0].SaturationLimit() != 0.7 || paths[0].Weights[unit.ID] != 0.5 {
		t.Fatal(paths, err)
	}
	indexed, err := learning.EditorSimilarities(t.Context(), db, owner.ID, paths[0].ID)
	if err != nil || math.Abs(indexed["Understanding air quality"][unit.ID]-scores[unit.ID]) > 1e-6 {
		t.Fatalf("indexed editor scores differ from preview: %v, %v", indexed, err)
	}
	if err = learning.SetLearningPathLink(db, owner.ID, paths[0].ID, true); err != nil {
		t.Fatal(err)
	}
	settings, err := learning.GetPathSharing(db, owner.ID, paths[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := learning.EditorSimilarities(t.Context(), db, owner.ID+1, paths[0].ID)
	if err != nil || len(hidden) != 0 {
		t.Fatalf("shared path exposed private goal scores: %v, %v", hidden, err)
	}
	shared, err := learning.GetSharedLearningPath(db, settings.Token)
	if err != nil || shared == nil || len(shared.Semantic) != 1 || shared.Semantic[0].Description != "Understanding air quality" || shared.CanEdit || shared.Weights[unit.ID] != paths[0].Weights[unit.ID] {
		t.Fatal(shared, err)
	}

	reader, err := identity.RegisterLocalUser(db, "Reader", "reader@example.org", "long-enough-password")
	if err != nil {
		t.Fatal(err)
	}
	checkShared := func(description string) {
		t.Helper()
		response := httptest.NewRecorder()
		server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/learn?share="+settings.Token, nil))
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), description) || !strings.Contains(response.Body.String(), "Log in to make a copy") || strings.Contains(response.Body.String(), "data-goal-scores") {
			t.Fatalf("shared goal not readable or copyable: %d", response.Code)
		}
	}
	checkShared("Understanding air quality")
	copyPath, err := learning.CopyLearningPath(db, reader.ID, 0, settings.Token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := learning.FollowLearningPath(db, reader.ID, settings.Token); err != nil {
		t.Fatal(err)
	}
	followed, err := learning.GetLearningPath(db, reader.ID, shared.ID)
	if err != nil || followed == nil || followed.CanEdit || len(followed.Semantic) != 1 {
		t.Fatal(followed, err)
	}
	if err := learning.UpdatePathWithGoals(db, owner.ID, shared.ID, "Updated", nil, learning.Goals{Semantic: []learning.SemanticGoal{{Description: "New goal", Threshold: 0.9, Gain: 1}}}); err != nil {
		t.Fatal(err)
	}
	independent, err := learning.GetLearningPath(db, reader.ID, copyPath.ID)
	if err != nil || independent == nil || !independent.CanEdit || len(independent.Manual) != 1 || independent.Manual[0].Weight != 0.2 || len(independent.Semantic) != 1 || independent.Weights[unit.ID] != 0.5 {
		t.Fatal(independent, err)
	}
	g := independent.Semantic[0]
	if g.Description != "Understanding air quality" || g.Threshold != 0.5 || g.SaturationLimit() != 0.7 || g.Gain != 0.5 {
		t.Fatal(g)
	}
	checkShared("New goal")
	pending, err := learning.CopyLearningPath(db, reader.ID, shared.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := learning.GetLearningPath(db, reader.ID, pending.ID)
	if err != nil || saved == nil || len(saved.Units) != 0 || len(saved.Semantic) != 1 || saved.Semantic[0].Description != "New goal" {
		t.Fatal(saved, err)
	}
}
