package mcpadapter

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"universal-curriculum/internal/domain/curriculum"
	"universal-curriculum/internal/domain/curriculum/graph"
	"universal-curriculum/internal/domain/curriculum/learning"
	"universal-curriculum/internal/platform/identity"

	_ "github.com/lib/pq"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"universal-curriculum/internal/infrastructure/database/migrations"
)

func TestMCPAgentWorkflowWithPostgreSQL(t *testing.T) {
	database := openMCPIntegrationDatabase(t)
	admin := registerMCPIntegrationUser(t, database, "MCP Administrator", "mcp-admin@example.com", true)
	learner := registerMCPIntegrationUser(t, database, "MCP Learner", "mcp-learner@example.com", false)
	otherLearner := registerMCPIntegrationUser(t, database, "Other Learner", "other-mcp-learner@example.com", false)

	baseProposal, err := curriculum.CreateCurriculumProposal(database, admin.ID, "Initial curriculum", "Create an agent workflow fixture.")
	if err != nil {
		t.Fatal(err)
	}
	foundation, err := curriculum.CreateCurriculumUnit(database, admin.ID, baseProposal.ID, "Foundations", "Learn the foundations.")
	if err != nil {
		t.Fatal(err)
	}
	advanced, err := curriculum.CreateCurriculumUnit(database, admin.ID, baseProposal.ID, "Advanced topic", "Build on the foundations.")
	if err != nil {
		t.Fatal(err)
	}
	if err := curriculum.AddUnitDependency(database, admin.ID, baseProposal.ID, advanced.ID, foundation.ID); err != nil {
		t.Fatal(err)
	}
	if err := curriculum.SubmitCurriculumProposal(database, admin.ID, baseProposal.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := curriculum.AcceptCurriculumProposal(database, baseProposal.ID); err != nil {
		t.Fatal(err)
	}

	learnerSession, closeLearner := connectIntegrationHTTPMCP(t, database, learner)
	defer closeLearner()
	if learnerSession.InitializeResult() == nil || learnerSession.InitializeResult().Instructions == "" {
		t.Fatal("HTTP MCP discovery did not advertise instructions")
	}

	curriculumResult := callIntegrationTool[curriculumOverview](t, learnerSession, "get_curriculum", map[string]any{})
	if !curriculumResult.OK || curriculumResult.Data == nil || len(curriculumResult.Data.Units) != 2 {
		t.Fatalf("curriculum result = %#v", curriculumResult)
	}
	searchResult := callIntegrationTool[searchUnitsOutput](t, learnerSession, "search_units", map[string]any{
		"query": "build on the foundations",
	})
	if !searchResult.OK || searchResult.Data == nil || len(searchResult.Data.Units) != 1 || searchResult.Data.Units[0].Match != "content" || searchResult.Data.Units[0].ID != advanced.ID {
		t.Fatalf("content search result = %#v", searchResult)
	}
	publishedResource, err := learnerSession.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: "curriculum://published"})
	if err != nil || len(publishedResource.Contents) != 1 {
		t.Fatalf("published curriculum resource = %#v, %v", publishedResource, err)
	}
	var publishedDocument struct {
		Units []map[string]any `json:"units"`
	}
	if err := json.Unmarshal([]byte(publishedResource.Contents[0].Text), &publishedDocument); err != nil {
		t.Fatal(err)
	}
	for _, summary := range publishedDocument.Units {
		if _, present := summary["content"]; present {
			t.Fatalf("published curriculum resource exposed unit content: %#v", summary)
		}
	}
	advancedResource, err := learnerSession.ReadResource(context.Background(), &mcp.ReadResourceParams{
		URI: fmt.Sprintf("curriculum://units/%d", advanced.ID),
	})
	if err != nil || len(advancedResource.Contents) != 1 {
		t.Fatalf("unit resource = %#v, %v", advancedResource, err)
	}
	var advancedDocument unit
	if err := json.Unmarshal([]byte(advancedResource.Contents[0].Text), &advancedDocument); err != nil {
		t.Fatal(err)
	}
	if advancedDocument.Content != "Build on the foundations." || len(advancedDocument.PrerequisiteIDs) != 1 || advancedDocument.PrerequisiteIDs[0] != foundation.ID {
		t.Fatalf("unit resource detail = %#v", advancedDocument)
	}
	pathResult := callIntegrationTool[learningPath](t, learnerSession, "create_learning_path", map[string]any{
		"name": "Agent path", "manual_targets": []any{map[string]any{"unit_id": advanced.ID, "weight": 0.7}},
		"semantic_goals": []any{map[string]any{"description": "Learn foundations", "threshold": 0.5, "gain": 0.6}},
	})
	if !pathResult.OK || pathResult.Data == nil || len(pathResult.Data.Semantic) != 1 || len(pathResult.Data.TargetUnits) != 1 || pathResult.Data.TargetUnits[0].Weight != 0.7 {
		t.Fatalf("create path result = %#v", pathResult)
	}
	recommendations := callIntegrationTool[recommendationsOutput](t, learnerSession, "get_recommendations", map[string]any{})
	if !recommendations.OK || len(recommendations.Data.Recommendations) != 1 ||
		len(recommendations.Data.Recommendations[0].Units) != 1 || recommendations.Data.Recommendations[0].Units[0].ID != foundation.ID {
		t.Fatalf("initial recommendations = %#v", recommendations)
	}
	completion := callIntegrationTool[progress](t, learnerSession, "set_progress", map[string]any{
		"unit_id": foundation.ID, "completed": true,
	})
	if !completion.OK || !completion.Data.Direct || !completion.Data.Completed || completion.Data.Recognized {
		t.Fatalf("completion = %#v", completion)
	}
	recommendations = callIntegrationTool[recommendationsOutput](t, learnerSession, "get_recommendations", map[string]any{})
	if len(recommendations.Data.Recommendations[0].Units) != 1 || recommendations.Data.Recommendations[0].Units[0].ID != advanced.ID {
		t.Fatalf("recommendations after progress = %#v", recommendations)
	}

	// Update a mixed path to a semantic-only goal before the worker catches up.
	updatedPath := callIntegrationTool[learningPath](t, learnerSession, "update_learning_path", map[string]any{
		"learning_path_id": pathResult.Data.ID, "revision": pathResult.Data.Revision, "name": "Semantic path",
		"semantic_goals": []any{map[string]any{"description": "Learn foundations", "threshold": 0.4, "saturation": 0.8, "gain": 0.6}},
	})
	if !updatedPath.OK || updatedPath.Data == nil || len(updatedPath.Data.TargetUnits) != 0 || len(updatedPath.Data.Manual) != 0 {
		t.Fatal(updatedPath)
	}
	checkMatches := func(want int) {
		t.Helper()
		result := callIntegrationTool[learningPathsOutput](t, learnerSession, "get_learning_paths", map[string]any{})
		if !result.OK || result.Data == nil || len(result.Data.LearningPaths) != 1 {
			t.Fatal(result)
		}
		path := result.Data.LearningPaths[0]
		if len(path.TargetUnits) != want || len(path.Semantic) != 1 || path.Semantic[0].SaturationLimit() != 0.8 || path.Revision != updatedPath.Data.Revision {
			t.Fatal(path)
		}
		for _, u := range path.TargetUnits {
			if u.Weight != 0.6 {
				t.Fatal(u)
			}
		}
	}
	for _, provider := range []graph.Embedder{duplicateTestProvider{}, replacementProvider{}} {
		if _, err := learning.IndexGoal(t.Context(), database, provider, 0); err != nil {
			t.Fatal(err)
		}
		checkMatches(0)
		for n := 1; n <= 2; n++ {
			if _, err := graph.IndexUnit(t.Context(), database, provider, 0); err != nil {
				t.Fatal(err)
			}
			checkMatches(n)
		}
	}

	otherSession, closeOther := connectIntegrationMCP(t, database, otherLearner)
	defer closeOther()
	otherPaths := callIntegrationTool[learningPathsOutput](t, otherSession, "get_learning_paths", map[string]any{})
	if !otherPaths.OK || len(otherPaths.Data.LearningPaths) != 0 {
		t.Fatalf("another user's learning paths leaked: %#v", otherPaths)
	}
	learnerTools, err := learnerSession.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range learnerTools.Tools {
		if tool.Name == "create_proposal" || tool.Name == "find_duplicate_units" {
			t.Fatalf("learner discovered contributor tool %s", tool.Name)
		}
	}

	adminSession, closeAdmin := connectIntegrationMCP(t, database, admin)
	defer closeAdmin()
	proposalResult := callIntegrationTool[proposal](t, adminSession, "create_proposal", map[string]any{
		"title": "Agent-authored extension", "rationale": "Exercise proposal tools through MCP.",
	})
	proposalID := proposalResult.Data.ID
	unitResult := callIntegrationTool[unit](t, adminSession, "create_proposal_unit", map[string]any{
		"proposal_id": proposalID, "name": "Applied topic", "content": "Apply the advanced topic.",
	})
	createdUnitID := unitResult.Data.ID
	for _, update := range []struct {
		name    string
		content string
	}{
		{name: "Refined applied topic", content: "Apply the refined topic."},
		{name: "Final applied topic", content: "Apply the final topic."},
	} {
		updated := callIntegrationTool[unit](t, adminSession, "update_proposal_unit", map[string]any{
			"proposal_id": proposalID, "unit_id": createdUnitID,
			"name": update.name, "content": update.content,
		})
		if !updated.OK || updated.Data.ID != createdUnitID ||
			updated.Data.Name != update.name || updated.Data.Content != update.content {
			t.Fatalf("updated proposal unit = %#v", updated)
		}
	}
	normalized := callIntegrationTool[proposal](t, adminSession, "get_proposal", map[string]any{"proposal_id": proposalID})
	var createdChanges int
	for _, change := range normalized.Data.Changes {
		if change.UnitID == nil || *change.UnitID != createdUnitID {
			continue
		}
		if change.Kind != "create_unit" || change.UnitName != "Final applied topic" || change.UnitContent != "Apply the final topic." {
			t.Fatalf("MCP unit update left edit-history changes: %#v", normalized.Data.Changes)
		}
		createdChanges++
	}
	if createdChanges != 1 {
		t.Fatalf("MCP unit creation count = %d, changes = %#v", createdChanges, normalized.Data.Changes)
	}
	dependencyResult := callIntegrationTool[dependencyState](t, adminSession, "set_proposal_dependency", map[string]any{
		"proposal_id": proposalID, "unit_id": createdUnitID, "prerequisite_id": advanced.ID, "present": true,
	})
	if !dependencyResult.OK || !dependencyResult.Data.Present {
		t.Fatalf("dependency result = %#v", dependencyResult)
	}
	updatedWithDependency := callIntegrationTool[unit](t, adminSession, "update_proposal_unit", map[string]any{
		"proposal_id": proposalID, "unit_id": createdUnitID,
		"name": "Final applied topic", "content": "Apply the final topic with its prerequisite.",
	})
	if !updatedWithDependency.OK || len(updatedWithDependency.Data.PrerequisiteIDs) != 1 ||
		updatedWithDependency.Data.PrerequisiteIDs[0] != advanced.ID {
		t.Fatalf("focused proposal unit dependencies = %#v", updatedWithDependency)
	}
	// The convergent dependency action is safe to retry.
	dependencyResult = callIntegrationTool[dependencyState](t, adminSession, "set_proposal_dependency", map[string]any{
		"proposal_id": proposalID, "unit_id": createdUnitID, "prerequisite_id": advanced.ID, "present": true,
	})
	if !dependencyResult.OK {
		t.Fatalf("retried dependency result = %#v", dependencyResult)
	}
	recognitionResult := callIntegrationTool[proposal](t, adminSession, "add_proposal_recognition", map[string]any{
		"proposal_id": proposalID, "source_unit_ids": []int64{advanced.ID}, "target_unit_ids": []int64{createdUnitID},
	})
	if !recognitionResult.OK {
		t.Fatalf("recognition result = %#v", recognitionResult)
	}
	// An identical recognition is also a successful no-op.
	recognitionResult = callIntegrationTool[proposal](t, adminSession, "add_proposal_recognition", map[string]any{
		"proposal_id": proposalID, "source_unit_ids": []int64{advanced.ID}, "target_unit_ids": []int64{createdUnitID},
	})
	if !recognitionResult.OK {
		t.Fatalf("retried recognition result = %#v", recognitionResult)
	}
	if got := recognitionChangeCount(*recognitionResult.Data); got != 1 {
		t.Fatalf("recognition change count = %d, want 1", got)
	}
	rebase := callIntegrationTool[rebasePlan](t, adminSession, "get_proposal_rebase", map[string]any{"proposal_id": proposalID})
	if !rebase.OK || rebase.Data.Status != curriculum.ProposalRebaseCurrent {
		t.Fatalf("rebase plan = %#v", rebase)
	}
	resolved := callIntegrationTool[proposal](t, adminSession, "resolve_proposal_rebase", map[string]any{
		"proposal_id": proposalID, "resolutions": []any{},
	})
	if !resolved.OK {
		t.Fatalf("current rebase no-op = %#v", resolved)
	}
	cycle := callIntegrationTool[dependencyState](t, adminSession, "set_proposal_dependency", map[string]any{
		"proposal_id": proposalID, "unit_id": foundation.ID, "prerequisite_id": advanced.ID, "present": true,
	})
	if cycle.OK || cycle.Error == nil || cycle.Error.Code != "conflict" {
		t.Fatalf("cycle response = %#v", cycle)
	}
	unconfirmed := callIntegrationTool[proposal](t, adminSession, "submit_proposal", map[string]any{
		"proposal_id": proposalID, "expected_title": proposalResult.Data.Title, "confirmed": false,
	})
	if unconfirmed.OK || unconfirmed.Error.Code != "confirmation_required" {
		t.Fatalf("unconfirmed submission = %#v", unconfirmed)
	}
	submitted := callIntegrationTool[proposal](t, adminSession, "submit_proposal", map[string]any{
		"proposal_id": proposalID, "expected_title": proposalResult.Data.Title, "confirmed": true,
	})
	if !submitted.OK || submitted.Data.Status != "submitted" {
		t.Fatalf("submission result = %#v", submitted)
	}
	reviewer := registerMCPIntegrationUser(t, database, "Contributor Reviewer", "mcp-reviewer@example.com", false)
	if _, err := database.Exec(`UPDATE users SET is_contributor = TRUE WHERE id = $1`, reviewer.ID); err != nil {
		t.Fatal(err)
	}
	reviewer.IsContributor = true
	reviewerSession, closeReviewer := connectIntegrationMCP(t, database, reviewer)
	defer closeReviewer()
	published := callIntegrationTool[proposal](t, reviewerSession, "accept_proposal", map[string]any{"proposal_id": proposalID})
	if !published.OK || published.Data.Status != "accepted" {
		t.Fatalf("acceptance result = %#v", published)
	}
	readCreated := callIntegrationTool[unit](t, adminSession, "get_unit", map[string]any{"unit_id": createdUnitID})
	if !readCreated.OK || readCreated.Data.Name != "Final applied topic" || readCreated.Data.Content != "Apply the final topic with its prerequisite." {
		t.Fatalf("published unit = %#v", readCreated)
	}

	toReject, err := curriculum.CreateCurriculumProposal(database, admin.ID, "Rejection fixture", "Exercise contributor rejection.")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := curriculum.CreateCurriculumUnit(database, admin.ID, toReject.ID, "Unpublished topic", "Proposed content."); err != nil {
		t.Fatal(err)
	}
	if err := curriculum.SubmitCurriculumProposal(database, admin.ID, toReject.ID); err != nil {
		t.Fatal(err)
	}
	rejected := callIntegrationTool[proposal](t, reviewerSession, "reject_proposal", map[string]any{"proposal_id": toReject.ID})
	if !rejected.OK || rejected.Data.Status != "rejected" {
		t.Fatalf("rejection result = %#v", rejected)
	}
}

func TestMCPOAuthTokensUsePKCEAudienceAndRotation(t *testing.T) {
	database := openMCPIntegrationDatabase(t)
	user := registerMCPIntegrationUser(t, database, "OAuth Learner", "oauth-learner@example.com", false)
	verifier := "0123456789abcdefghijklmnopqrstuvwxyzABCDEFG"
	digest := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(digest[:])
	resource := "https://curriculum.example/mcp"
	clientID := "https://client.example/oauth.json"
	code, err := identity.CreateOAuthAuthorizationCode(database, identity.OAuthAuthorizationGrant{
		UserID: user.ID, ClientID: clientID, ClientName: "MCP integration client", RedirectURI: "https://client.example/callback",
		Resource: resource, Scope: "mcp", CodeChallenge: challenge,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := identity.ExchangeOAuthAuthorizationCode(database, code, clientID, "https://client.example/callback", resource, verifier+"wrong"); !errors.Is(err, identity.ErrInvalidOAuthGrant) {
		t.Fatalf("wrong verifier error = %v", err)
	}
	pair, err := identity.ExchangeOAuthAuthorizationCode(database, code, clientID, "https://client.example/callback", resource, verifier)
	if err != nil {
		t.Fatal(err)
	}
	if authenticated, err := identity.AuthenticateOAuthAccessToken(database, pair.AccessToken, resource); err != nil || authenticated == nil || authenticated.ID != user.ID {
		t.Fatalf("authenticate OAuth token = %#v, %v", authenticated, err)
	}
	if authenticated, err := identity.AuthenticateOAuthAccessToken(database, pair.AccessToken, "https://other.example/mcp"); err != nil || authenticated != nil {
		t.Fatalf("wrong audience authentication = %#v, %v", authenticated, err)
	}
	rotated, err := identity.RefreshOAuthAccessToken(database, pair.RefreshToken, clientID, resource)
	if err != nil {
		t.Fatal(err)
	}
	if rotated.AccessToken == pair.AccessToken || rotated.RefreshToken == pair.RefreshToken {
		t.Fatal("OAuth refresh did not rotate both tokens")
	}
	if _, err := identity.RefreshOAuthAccessToken(database, pair.RefreshToken, clientID, resource); !errors.Is(err, identity.ErrInvalidOAuthGrant) {
		t.Fatalf("reused refresh token error = %v", err)
	}
	var rawRows int
	if err := database.QueryRow(`
		SELECT count(*) FROM oauth_access_tokens WHERE token_hash = $1
	`, pair.AccessToken).Scan(&rawRows); err != nil {
		t.Fatal(err)
	}
	if rawRows != 0 {
		t.Fatal("raw OAuth access token was persisted")
	}
}

func openMCPIntegrationDatabase(t *testing.T) *sql.DB {
	t.Helper()
	connectionString := os.Getenv("TEST_DATABASE_URL")
	if connectionString == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL MCP integration tests")
	}
	database, err := sql.Open("postgres", connectionString)
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	schema := fmt.Sprintf("mcp_test_%d", time.Now().UnixNano())
	if _, err := database.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = database.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE")
		_ = database.Close()
	})
	if _, err := database.Exec("SET search_path TO " + schema); err != nil {
		t.Fatal(err)
	}
	if err := migrations.Up(database); err != nil {
		t.Fatal(err)
	}
	return database
}

func registerMCPIntegrationUser(t *testing.T, database *sql.DB, name, email string, admin bool) *identity.User {
	t.Helper()
	user, err := identity.RegisterLocalUser(database, name, email, "long-enough-password")
	if err != nil {
		t.Fatal(err)
	}
	if admin {
		if _, err := database.Exec(`UPDATE users SET is_admin = TRUE WHERE id = $1`, user.ID); err != nil {
			t.Fatal(err)
		}
		user.IsAdmin = true
	}
	return user
}

func connectIntegrationHTTPMCP(t *testing.T, database *sql.DB, user *identity.User) (*mcp.ClientSession, func()) {
	t.Helper()
	return connectIntegrationSearchMCP(t, database, user, nil)
}

func connectIntegrationSearchMCP(t *testing.T, database *sql.DB, user *identity.User, provider graph.Embedder) (*mcp.ClientSession, func()) {
	t.Helper()
	token, err := identity.CreateAPIToken(database, user.ID, "MCP integration")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(NewSearchHandler(database, "https://curriculum.example", provider))
	httpClient := &http.Client{Transport: bearerTransport{token: token.Token, base: http.DefaultTransport}}
	client := mcp.NewClient(&mcp.Implementation{Name: "integration-agent", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: server.URL, HTTPClient: httpClient, DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	return session, func() { _ = session.Close(); server.Close() }
}

type bearerTransport struct {
	token string
	base  http.RoundTripper
}

func (transport bearerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	clone.Header.Set("Authorization", "Bearer "+transport.token)
	return transport.base.RoundTrip(clone)
}

func connectIntegrationMCP(t *testing.T, database *sql.DB, user *identity.User) (*mcp.ClientSession, func()) {
	t.Helper()
	return connectIntegrationHTTPMCP(t, database, user)
}

func callIntegrationTool[T any](t *testing.T, session *mcp.ClientSession, name string, arguments map[string]any) toolOutput[T] {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("call %s: %v", name, err)
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var output toolOutput[T]
	if err := json.Unmarshal(encoded, &output); err != nil {
		t.Fatalf("decode %s output %s: %v", name, encoded, err)
	}
	return output
}

func recognitionChangeCount(value proposal) int {
	count := 0
	for _, change := range value.Changes {
		if change.Kind == "recognition" {
			count++
		}
	}
	return count
}

type replacementProvider struct{}

func (replacementProvider) Space() string { return "replacement" }
func (replacementProvider) Embed(context.Context, string) ([]float64, error) {
	return []float64{1, 0, 0}, nil
}

type duplicateTestProvider struct{}

func (duplicateTestProvider) Space() string { return "duplicate-test" }
func (duplicateTestProvider) Embed(context.Context, string) ([]float64, error) {
	return []float64{1, 0}, nil
}

func TestFindDuplicateUnitsWithPostgreSQL(t *testing.T) {
	db := openMCPIntegrationDatabase(t)
	user := registerMCPIntegrationUser(t, db, "Contributor", "reviewer@example.com", false)
	if _, err := db.Exec("UPDATE users SET is_contributor=TRUE WHERE id=$1", user.ID); err != nil {
		t.Fatal(err)
	}
	proposal, err := curriculum.CreateCurriculumProposal(db, user.ID, "Published units", "Review possible duplicates.")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Air quality", "Air Quality", "Atmospheric pollution"} {
		if _, err := curriculum.CreateCurriculumUnit(db, user.ID, proposal.ID, name, "Learn about the atmosphere."); err != nil {
			t.Fatal(err)
		}
	}
	if err := curriculum.SubmitCurriculumProposal(db, user.ID, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := curriculum.AcceptCurriculumProposal(db, proposal.ID); err != nil {
		t.Fatal(err)
	}
	titles, closeTitles := connectIntegrationHTTPMCP(t, db, user)
	defer closeTitles()
	first := callIntegrationTool[duplicateUnitsOutput](t, titles, "find_duplicate_units", map[string]any{})
	if !first.OK || first.Data == nil || first.Data.Indexed != 0 || first.Data.Total != 1 || len(first.Data.Pairs) != 1 || !first.Data.Pairs[0].SameTitle {
		t.Fatal(first)
	}
	provider := duplicateTestProvider{}
	for i := 0; i < 3; i++ {
		if _, err := graph.IndexUnit(t.Context(), db, provider, 0); err != nil {
			t.Fatal(err)
		}
	}
	session, closeSession := connectIntegrationSearchMCP(t, db, user, provider)
	defer closeSession()
	for offset := 0; offset < 3; offset++ {
		result := callIntegrationTool[duplicateUnitsOutput](t, session, "find_duplicate_units", map[string]any{"limit": 1, "offset": offset})
		page := result.Data
		if !result.OK || page == nil || page.Total != 3 || page.Indexed != 3 || page.Published != 3 || page.Offset != offset || page.HasMore != (offset < 2) || len(page.Pairs) != 1 {
			t.Fatalf("page %d: %+v", offset, page)
		}
		pair := page.Pairs[0]
		if pair.SameTitle != (offset == 0) || pair.Similarity != 1 || pair.First.ID == pair.Second.ID || pair.First.Name == "" || pair.Second.Name == "" {
			t.Fatal(pair)
		}
	}
}
