package server

import (
	"database/sql"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"universal-curriculum/internal/domain/curriculum"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	"universal-curriculum/internal/platform/identity"
	"universal-curriculum/internal/server/views"
)

func TestContributorCanDecideOwnSubmittedProposalsFromWorkspace(t *testing.T) {
	database := openAPIIntegrationDatabase(t)
	user, _ := createCurriculumModificationFixture(t, database)
	if _, err := database.Exec(`UPDATE users SET is_admin = FALSE WHERE id = $1`, user.ID); err != nil {
		t.Fatal(err)
	}
	handler := (&Server{Database: database, Templates: loadCurriculumModificationIntegrationTemplates(t)}).routes()
	for _, decision := range []struct {
		action string
		status string
	}{
		{action: "accept", status: "accepted"},
		{action: "reject", status: "rejected"},
	} {
		t.Run(decision.action, func(t *testing.T) {
			proposal, err := curriculum.CreateCurriculumProposal(database, user.ID, "Contributor proposal", "Decide from the workspace.")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := curriculum.CreateCurriculumUnit(database, user.ID, proposal.ID, "Unit to "+decision.action, "Proposed content."); err != nil {
				t.Fatal(err)
			}
			if err := curriculum.SubmitCurriculumProposal(database, user.ID, proposal.ID); err != nil {
				t.Fatal(err)
			}

			id := strconv.FormatInt(proposal.ID, 10)
			returnTo := "/curriculum-modification"
			if decision.action == "accept" {
				returnTo += "?proposal=" + id
			}
			form := url.Values{"csrf_token": {"csrf"}, "return_to": {returnTo}}
			request := httptest.NewRequest(http.MethodPost, "/curriculum-modification/proposals/"+id+"/"+decision.action, strings.NewReader(form.Encode()))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, WithSession(request, user.ID, "csrf"))
			if response.Code != http.StatusSeeOther || response.Header().Get("Location") != returnTo {
				t.Fatalf("decision response = %d, location %q: %s", response.Code, response.Header().Get("Location"), response.Body.String())
			}
			decided, err := curriculum.GetCurriculumProposal(database, proposal.ID)
			if err != nil || decided == nil || decided.Status != decision.status {
				t.Fatalf("proposal was not %s: %v, %v", decision.status, decided, err)
			}
			if decision.action == "reject" {
				page := httptest.NewRecorder()
				get := httptest.NewRequest(http.MethodGet, "/curriculum-modification?proposal="+id, nil)
				handler.ServeHTTP(page, WithSession(get, user.ID, "csrf"))
				body := page.Body.String()
				if page.Code != http.StatusOK || !strings.Contains(body, "Recent decisions") || !strings.Contains(body, "Accepted") ||
					!strings.Contains(body, "Rejected") || strings.Contains(body, "Up to date") {
					t.Fatalf("rejected proposal not identified in list and detail: %d %s", page.Code, body)
				}
			}
		})
	}
}

func TestCurriculumModificationInitialRenderDoesNotLoadAllContentOrPickerOptions(t *testing.T) {
	database := openAPIIntegrationDatabase(t)
	user, unit := createCurriculumModificationFixture(t, database)
	draft, err := curriculum.CreateCurriculumProposal(database, user.ID, "Working draft", "Render the normal editor workspace.")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`ALTER TABLE units RENAME COLUMN content TO unavailable_content`); err != nil {
		t.Fatal(err)
	}
	templates := loadCurriculumModificationIntegrationTemplates(t)
	server := &Server{Database: database, Templates: templates}
	target := "/curriculum-modification?proposal=" + strconv.FormatInt(draft.ID, 10)
	request := WithSession(httptest.NewRequest(http.MethodGet, target, nil), user.ID, "csrf")
	response := httptest.NewRecorder()

	server.curriculumModification(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("curriculum modification status = %d: %s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	if !strings.Contains(body, unit.Name) {
		t.Fatalf("lightweight graph omitted unit name: %s", body)
	}
	if strings.Contains(body, "data-unit-picker-option") {
		t.Fatal("initial curriculum modification HTML contained eager picker options")
	}
}

func TestCurriculumModificationDraftListDoesNotPlanEveryStaleRebase(t *testing.T) {
	database := openAPIIntegrationDatabase(t)
	user, _ := createCurriculumModificationFixture(t, database)
	stale, err := curriculum.CreateCurriculumProposal(database, user.ID, "Stale draft", "List without planning its full rebase.")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := curriculum.CreateCurriculumUnit(database, user.ID, stale.ID, "Stale addition", "Draft content."); err != nil {
		t.Fatal(err)
	}
	advance, err := curriculum.CreateCurriculumProposal(database, user.ID, "Advance curriculum", "Make the other draft outdated.")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := curriculum.CreateCurriculumUnit(database, user.ID, advance.ID, "Published addition", "Published content."); err != nil {
		t.Fatal(err)
	}
	if err := curriculum.SubmitCurriculumProposal(database, user.ID, advance.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := curriculum.AcceptCurriculumProposal(database, advance.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`ALTER TABLE units RENAME COLUMN content TO unavailable_content`); err != nil {
		t.Fatal(err)
	}

	server := &Server{Database: database, Templates: loadCurriculumModificationIntegrationTemplates(t)}
	request := WithSession(httptest.NewRequest(http.MethodGet, "/curriculum-modification", nil), user.ID, "csrf")
	response := httptest.NewRecorder()
	server.curriculumModification(response, request)

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Stale draft") ||
		!strings.Contains(response.Body.String(), "Outdated") {
		t.Fatalf("stale draft list response = %d: %s", response.Code, response.Body.String())
	}
}

func TestCurriculumModificationLoadsOnlyOpenedUnitContent(t *testing.T) {
	database := openAPIIntegrationDatabase(t)
	user, unit := createCurriculumModificationFixture(t, database)
	templates := loadCurriculumModificationIntegrationTemplates(t)
	server := &Server{Database: database, Templates: templates}
	target := "/curriculum-modification?unit=" + strconv.FormatInt(unit.ID, 10) + "&content=" + strconv.FormatInt(unit.ID, 10)
	request := WithSession(httptest.NewRequest(http.MethodGet, target, nil), user.ID, "csrf")
	response := httptest.NewRecorder()

	server.curriculumModification(response, request)

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Focused published content.") {
		t.Fatalf("opened unit response = %d: %s", response.Code, response.Body.String())
	}
}

func TestCurriculumModificationLoadsProposalContentAndFocusedDiff(t *testing.T) {
	database := openAPIIntegrationDatabase(t)
	user, unit := createCurriculumModificationFixture(t, database)
	draft, err := curriculum.CreateCurriculumProposal(database, user.ID, "Content draft", "Exercise focused proposal content.")
	if err != nil {
		t.Fatal(err)
	}
	if err := curriculum.UpdateCurriculumUnitContent(database, user.ID, draft.ID, unit.ID, "Focused proposed content."); err != nil {
		t.Fatal(err)
	}
	created, err := curriculum.CreateCurriculumUnit(database, user.ID, draft.ID, "Draft-only unit", "Draft-only content.")
	if err != nil {
		t.Fatal(err)
	}
	templates := loadCurriculumModificationIntegrationTemplates(t)
	server := &Server{Database: database, Templates: templates}

	for _, test := range []struct {
		unitID int64
		want   []string
	}{
		{unitID: unit.ID, want: []string{"Focused proposed content.", "Focused published content.", "Proposed content changes"}},
		{unitID: created.ID, want: []string{"Draft-only unit", "Draft-only content."}},
	} {
		target := "/curriculum-modification?proposal=" + strconv.FormatInt(draft.ID, 10) +
			"&unit=" + strconv.FormatInt(test.unitID, 10) + "&content=" + strconv.FormatInt(test.unitID, 10)
		request := WithSession(httptest.NewRequest(http.MethodGet, target, nil), user.ID, "csrf")
		response := httptest.NewRecorder()
		server.curriculumModification(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("proposal content status = %d: %s", response.Code, response.Body.String())
		}
		for _, want := range test.want {
			if !strings.Contains(response.Body.String(), want) {
				t.Fatalf("proposal content omitted %q: %s", want, response.Body.String())
			}
		}
	}
}

func TestCurriculumModificationUnitSearchReturnsLazyProposalResults(t *testing.T) {
	database := openAPIIntegrationDatabase(t)
	user, _ := createCurriculumModificationFixture(t, database)
	draft, err := curriculum.CreateCurriculumProposal(database, user.ID, "Search draft", "Search the working curriculum.")
	if err != nil {
		t.Fatal(err)
	}
	created, err := curriculum.CreateCurriculumUnit(database, user.ID, draft.ID, "Draft search result", "Draft content.")
	if err != nil {
		t.Fatal(err)
	}
	templates := loadCurriculumModificationIntegrationTemplates(t)
	server := &Server{Database: database, Templates: templates}

	target := "/curriculum-modification/unit-search?scope=recognition-target&proposal_id=" +
		strconv.FormatInt(draft.ID, 10) + "&q=draft+search"
	request := WithSession(httptest.NewRequest(http.MethodGet, target, nil), user.ID, "csrf")
	response := httptest.NewRecorder()
	server.curriculumModificationUnitSearch(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `data-unit-id="`+strconv.FormatInt(created.ID, 10)+`"`) {
		t.Fatalf("lazy search response = %d: %s", response.Code, response.Body.String())
	}
	dependencyTarget := "/curriculum-modification/unit-search?scope=dependency&proposal_id=" +
		strconv.FormatInt(draft.ID, 10) + "&unit_id=" + strconv.FormatInt(created.ID, 10) + "&q=draft+search"
	dependencyRequest := WithSession(httptest.NewRequest(http.MethodGet, dependencyTarget, nil), user.ID, "csrf")
	dependencyResponse := httptest.NewRecorder()
	server.curriculumModificationUnitSearch(dependencyResponse, dependencyRequest)
	if dependencyResponse.Code != http.StatusOK || strings.Contains(dependencyResponse.Body.String(), `data-unit-id="`+strconv.FormatInt(created.ID, 10)+`"`) {
		t.Fatalf("dependency self-filter response = %d: %s", dependencyResponse.Code, dependencyResponse.Body.String())
	}

	emptyTarget := "/curriculum-modification/unit-search?scope=recognition-target&proposal_id=" + strconv.FormatInt(draft.ID, 10)
	emptyRequest := WithSession(httptest.NewRequest(http.MethodGet, emptyTarget, nil), user.ID, "csrf")
	emptyResponse := httptest.NewRecorder()
	server.curriculumModificationUnitSearch(emptyResponse, emptyRequest)
	if emptyResponse.Code != http.StatusOK || strings.Contains(emptyResponse.Body.String(), "data-unit-picker-option") {
		t.Fatalf("empty lazy search response = %d: %s", emptyResponse.Code, emptyResponse.Body.String())
	}
}

func loadCurriculumModificationIntegrationTemplates(t *testing.T) *template.Template {
	t.Helper()
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	templates, loadErr := views.LoadTemplates()
	if err := os.Chdir(workingDirectory); err != nil {
		t.Fatal(err)
	}
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	return templates
}

func createCurriculumModificationFixture(t *testing.T, database *sql.DB) (*identity.User, *curriculumgraph.Unit) {
	t.Helper()
	user, err := identity.RegisterLocalUser(database, "Curriculum Editor", "editor@example.com", "long-enough-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE users SET is_contributor = TRUE, is_admin = TRUE WHERE id = $1`, user.ID); err != nil {
		t.Fatal(err)
	}
	proposal, err := curriculum.CreateCurriculumProposal(database, user.ID, "Initial curriculum", "Create the fixture curriculum.")
	if err != nil {
		t.Fatal(err)
	}
	unit, err := curriculum.CreateCurriculumUnit(database, user.ID, proposal.ID, "Focused unit", "Focused published content.")
	if err != nil {
		t.Fatal(err)
	}
	if err := curriculum.SubmitCurriculumProposal(database, user.ID, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := curriculum.AcceptCurriculumProposal(database, proposal.ID); err != nil {
		t.Fatal(err)
	}
	return user, unit
}

func TestProposalRefreshTracksAuthorActivity(t *testing.T) {
	database := openAPIIntegrationDatabase(t)
	user, _ := createCurriculumModificationFixture(t, database)
	other, err := identity.CreateLocalUser(database, "Other", "other@example.com", []byte("hash"))
	if err != nil {
		t.Fatal(err)
	}
	handler := (&Server{Database: database, Templates: loadCurriculumModificationIntegrationTemplates(t)}).routes()
	const list = "/curriculum-modification"
	check := func(path, scope string, previous http.Header, status int, location string) http.Header {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("X-Proposal-Refresh", scope)
		for _, key := range []string{"X-Proposal-Version", "X-Proposal-Activity"} {
			req.Header.Set(key, previous.Get(key))
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, WithSession(req, user.ID, "csrf"))
		if res.Code != status || res.Header().Get("X-Proposal-Location") != location || res.Header().Get("X-Proposal-Version") == "" {
			t.Fatalf("refresh %s: %d %v", path, res.Code, res.Header())
		}
		if status == http.StatusNoContent && res.Body.Len() != 0 {
			t.Fatal("unchanged workspace returned markup")
		}
		if location != "" && location != list && !strings.Contains(res.Body.String(), "Tracked draft") {
			t.Fatal("missing followed proposal")
		}
		return res.Header()
	}
	initial := check(list, "list", nil, 200, "")
	if _, err := curriculum.CreateCurriculumProposal(database, other.ID, "Private", "Unrelated draft"); err != nil {
		t.Fatal(err)
	}
	check(list, "list", initial, 204, "")
	draft, err := curriculum.CreateCurriculumProposal(database, user.ID, "Tracked draft", "Visible work")
	if err != nil {
		t.Fatal(err)
	}
	path := list + "?proposal=" + strconv.FormatInt(draft.ID, 10)
	state := check(list, "list", initial, 200, path)
	check(path, "list", state, 204, "")
	unit, err := curriculum.CreateCurriculumUnit(database, user.ID, draft.ID, "First unit", "Original.")
	if err != nil {
		t.Fatal(err)
	}
	state = check(path, "proposal", state, 200, "")
	if err := curriculum.UpdateCurriculumUnitContent(database, user.ID, draft.ID, unit.ID, "Edited."); err != nil {
		t.Fatal(err)
	}
	state = check(path, "proposal", state, 200, "")
	next, err := curriculum.CreateCurriculumProposal(database, user.ID, "Tracked draft two", "More work")
	if err != nil {
		t.Fatal(err)
	}
	check(path, "list", state, 200, list+"?proposal="+strconv.FormatInt(next.ID, 10))
	state = check(path, "proposal", state, 200, "")
	if err := curriculum.DeleteCurriculumUnit(database, user.ID, draft.ID, unit.ID); err != nil {
		t.Fatal(err)
	}
	state = check(path+"&content="+strconv.FormatInt(unit.ID, 10), "unit", state, 200, path)
	if err := curriculum.DeleteCurriculumProposal(database, user.ID, draft.ID); err != nil {
		t.Fatal(err)
	}
	check(path, "list", state, 200, list)
}
