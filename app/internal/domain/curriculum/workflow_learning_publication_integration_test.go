package curriculum

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"testing"
	"time"

	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	learning "universal-curriculum/internal/domain/curriculum/learning"
	"universal-curriculum/internal/testutil"
)

// Pause publication after recognition and target migration, before committing
// the new projection, to exercise learner mutations in the vulnerable window.
func stagedRecognitionPublication(t *testing.T, database *sql.DB, completed bool) (*sql.Tx, int64, int64, int64, int64) {
	t.Helper()
	authorID, sourceID := publishIntegrationUnit(t, database)
	proposal, err := CreateCurriculumProposal(database, authorID, "Recognition target", "Publish a second learning unit.")
	if err != nil {
		t.Fatal(err)
	}
	target, err := CreateCurriculumUnit(database, authorID, proposal.ID, "Target", "Learn the target concept.")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := submitAndAcceptCurriculumProposal(database, authorID, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if completed {
		if err := learning.SetUnitCompleted(database, authorID, sourceID, true); err != nil {
			t.Fatal(err)
		}
	}
	proposal, err = CreateCurriculumProposal(database, authorID, "Recognize prior learning", "Recognize the source as the target.")
	if err != nil {
		t.Fatal(err)
	}
	if err := AddCurriculumRecognition(database, authorID, proposal.ID, []int64{sourceID}, []int64{target.ID}); err != nil {
		t.Fatal(err)
	}
	if err := SubmitCurriculumProposal(database, authorID, proposal.ID); err != nil {
		t.Fatal(err)
	}
	proposal, err = GetCurriculumProposal(database, proposal.ID)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := database.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	if _, err := curriculumgraph.LockCurrentCurriculumProposal(tx); err != nil {
		t.Fatal(err)
	}
	if _, err := LockCurriculumProposal(tx, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := AcceptSubmittedCurriculumProposal(tx, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if err := learning.MaterializeCurriculumRecognitions(tx, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if err := learning.MigrateLearningPathTargets(tx, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if err := ApplyCurriculumProposalToProjection(tx, proposal.ID, proposal.Changes); err != nil {
		t.Fatal(err)
	}
	return tx, authorID, sourceID, target.ID, proposal.ID
}

func TestLearningPathChangesCannotRestoreRetiredTargetsDuringPublication(t *testing.T) {
	fixture := testutil.OpenPostgresDatabase(t, "path_publication")
	database := testutil.OpenConcurrentPostgresDatabase(t, fixture)
	userID, sourceID := publishIntegrationUnit(t, fixture)
	path, err := learning.CreateLearningPath(fixture, userID, "Existing goal", []int64{sourceID})
	if err != nil {
		t.Fatal(err)
	}
	proposal, err := CreateCurriculumProposal(fixture, userID, "Replace source", "Migrate goals to a replacement.")
	if err != nil {
		t.Fatal(err)
	}
	target, err := CreateCurriculumUnit(fixture, userID, proposal.ID, "Replacement", "Learn the replacement concept.")
	if err != nil {
		t.Fatal(err)
	}
	if err := AddCurriculumRecognition(fixture, userID, proposal.ID, []int64{sourceID}, []int64{target.ID}); err != nil {
		t.Fatal(err)
	}
	if err := DeleteCurriculumUnit(fixture, userID, proposal.ID, sourceID); err != nil {
		t.Fatal(err)
	}
	if err := SubmitCurriculumProposal(fixture, userID, proposal.ID); err != nil {
		t.Fatal(err)
	}
	proposal, err = GetCurriculumProposal(fixture, proposal.ID)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := fixture.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := curriculumgraph.LockCurrentCurriculumProposal(tx); err != nil {
		t.Fatal(err)
	}
	if _, err := LockCurriculumProposal(tx, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := AcceptSubmittedCurriculumProposal(tx, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if err := learning.MaterializeCurriculumRecognitions(tx, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if err := learning.MigrateLearningPathTargets(tx, proposal.ID); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	go func() {
		_, err := learning.CreateLearningPath(database, userID, "Late goal", []int64{sourceID})
		results <- err
	}()
	go func() {
		results <- learning.UpdateLearningPath(database, userID, path.ID, "Stale edit", []int64{sourceID})
	}()
	select {
	case err := <-results:
		t.Fatalf("path mutation finished before publication committed: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := ApplyCurriculumProposalToProjection(tx, proposal.ID, proposal.Changes); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		select {
		case err := <-results:
			if !errors.Is(err, curriculumgraph.ErrUnitNotFound) {
				t.Fatalf("stale target mutation error = %v, want ErrUnitNotFound", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("path mutation did not resume after publication")
		}
	}
	paths, err := learning.ListLearningPaths(fixture, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || paths[0].Name != "Existing goal" || len(paths[0].Units) != 1 || paths[0].Units[0].ID != target.ID {
		t.Fatalf("migrated path was lost or overwritten: %#v", paths)
	}
}

func TestProgressChangesWaitForPublication(t *testing.T) {
	for _, completed := range []bool{false, true} {
		name := "return_to_pending"
		if completed {
			name = "complete_after_publication"
		}
		t.Run(name, func(t *testing.T) {
			fixture := testutil.OpenPostgresDatabase(t, "progress_publication")
			database := testutil.OpenConcurrentPostgresDatabase(t, fixture)
			tx, userID, sourceID, targetID, proposalID := stagedRecognitionPublication(t, fixture, !completed)
			result := make(chan error, 1)
			go func() { result <- learning.SetUnitCompleted(database, userID, sourceID, completed) }()
			select {
			case err := <-result:
				t.Fatalf("progress changed before publication committed: %v", err)
			case <-time.After(100 * time.Millisecond):
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-result:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("progress change did not resume after publication")
			}
			statuses, err := learning.UnitCompletionStatuses(fixture, userID)
			if err != nil {
				t.Fatal(err)
			}
			if statuses[sourceID].Completed() != completed || statuses[targetID].Completed() {
				t.Fatalf("unexpected progress after publication: %#v", statuses)
			}
			if completed {
				var recordedProposalID int64
				if err := fixture.QueryRow(`SELECT curriculum_proposal_id FROM unit_completions WHERE user_id = $1 AND unit_id = $2`, userID, sourceID).Scan(&recordedProposalID); err != nil {
					t.Fatal(err)
				}
				if recordedProposalID != proposalID {
					t.Fatalf("completion recorded against proposal %d, want %d", recordedProposalID, proposalID)
				}
			}
		})
	}
}

func TestReaffirmingCompletionPreservesHistoricalRecognitionEvidence(t *testing.T) {
	database := testutil.OpenPostgresDatabase(t, "reaffirm_evidence")
	tx, userID, sourceID, targetID, _ := stagedRecognitionPublication(t, database, true)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	proposal, err := CreateCurriculumProposal(database, userID, "Revise source", "Teach updated material and an unrelated concept.")
	if err != nil {
		t.Fatal(err)
	}
	if err := UpdateCurriculumUnitContent(database, userID, proposal.ID, sourceID, "Updated source content."); err != nil {
		t.Fatal(err)
	}
	unrelated, err := CreateCurriculumUnit(database, userID, proposal.ID, "Unrelated", "Learn an unrelated concept.")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := submitAndAcceptCurriculumProposal(database, userID, proposal.ID); err != nil {
		t.Fatal(err)
	}
	status, err := learning.SetUnitProgress(database, userID, sourceID, true)
	if err != nil || !status.Direct {
		t.Fatalf("reaffirm source = %#v, err = %v", status, err)
	}
	for _, completed := range []bool{true, false} {
		if _, err := learning.SetUnitProgress(database, userID, unrelated.ID, completed); err != nil {
			t.Fatal(err)
		}
	}
	assertTarget := func(want bool) {
		t.Helper()
		statuses, err := learning.UnitCompletionStatuses(database, userID)
		if err != nil || statuses[targetID].Recognized != want {
			t.Fatalf("target recognition = %#v, want %v, err = %v", statuses[targetID], want, err)
		}
	}
	assertTarget(true)
	if err := learning.RebuildUserCurriculumRecognitions(database, userID); err != nil {
		t.Fatal(err)
	}
	assertTarget(true)
	if _, err := learning.SetUnitProgress(database, userID, sourceID, false); err != nil {
		t.Fatal(err)
	}
	assertTarget(false)
	if _, err := learning.SetUnitProgress(database, userID, sourceID, true); err != nil {
		t.Fatal(err)
	}
	if err := learning.RebuildUserCurriculumRecognitions(database, userID); err != nil {
		t.Fatal(err)
	}
	assertTarget(false)
}

func TestCompletingUnitRetiredDuringPublicationReturnsNotFound(t *testing.T) {
	fixture := testutil.OpenPostgresDatabase(t, "completion_retirement")
	database := testutil.OpenConcurrentPostgresDatabase(t, fixture)
	userID, unitID := publishIntegrationUnit(t, fixture)
	proposal, err := CreateCurriculumProposal(fixture, userID, "Retire unit", "Remove obsolete material.")
	if err != nil {
		t.Fatal(err)
	}
	if err := DeleteCurriculumUnit(fixture, userID, proposal.ID, unitID); err != nil {
		t.Fatal(err)
	}
	if err := SubmitCurriculumProposal(fixture, userID, proposal.ID); err != nil {
		t.Fatal(err)
	}
	proposal, err = GetCurriculumProposal(fixture, proposal.ID)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := fixture.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := curriculumgraph.LockCurrentCurriculumProposal(tx); err != nil {
		t.Fatal(err)
	}
	if _, err := LockCurriculumProposal(tx, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := AcceptSubmittedCurriculumProposal(tx, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if err := ApplyCurriculumProposalToProjection(tx, proposal.ID, proposal.Changes); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		_, err := learning.SetUnitProgress(database, userID, unitID, true)
		result <- err
	}()
	select {
	case err := <-result:
		t.Fatalf("completion finished before publication: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if !errors.Is(err, curriculumgraph.ErrUnitNotFound) {
			t.Fatalf("completion of retired unit error = %v, want ErrUnitNotFound", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("completion did not resume after publication")
	}
	statuses, err := learning.UnitCompletionStatuses(fixture, userID)
	if err != nil || statuses[unitID].Completed() {
		t.Fatalf("retired unit acquired completion: %#v, err = %v", statuses, err)
	}
	if _, err := learning.SetUnitProgress(database, userID, unitID, true); !errors.Is(err, curriculumgraph.ErrUnitNotFound) {
		t.Fatalf("already retired unit completion error = %v", err)
	}
}

func TestBulkProgress(t *testing.T) {
	db := testutil.OpenPostgresDatabase(t, "bulk_progress")
	user, root := publishIntegrationUnit(t, db)
	p, err := CreateCurriculumProposal(db, user, "Learning sequence", "Add prerequisites.")
	if err != nil {
		t.Fatal(err)
	}
	ids := []int64{root}
	for _, name := range []string{"Left", "Right", "Target", "Independent"} {
		u, err := CreateCurriculumUnit(db, user, p.ID, name, "Learn "+name+".")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, u.ID)
	}
	for _, edge := range [][2]int{{1, 0}, {2, 0}, {3, 1}, {3, 2}} {
		if err := AddUnitDependency(db, user, p.ID, ids[edge[0]], ids[edge[1]]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := submitAndAcceptCurriculumProposal(db, user, p.ID); err != nil {
		t.Fatal(err)
	}
	graph, err := curriculumgraph.GetCurriculumGraph(db)
	if err != nil {
		t.Fatal(err)
	}
	statuses := func() map[int64]learning.UnitCompletionStatus {
		s, err := learning.UnitCompletionStatuses(db, user)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	target := ids[3]
	index := curriculumgraph.IndexCurriculumGraph(graph)
	initial := learning.PlanProgress(index, statuses(), target, true)
	if len(initial.Units) != 4 {
		t.Fatal(initial)
	}
	for _, id := range []int64{ids[1], ids[2], ids[4]} {
		if err := learning.SetUnitCompleted(db, user, id, true); err != nil {
			t.Fatal(err)
		}
	}
	if err := learning.ApplyProgressPlan(db, user, target, true, initial.Token); !errors.Is(err, learning.ErrProgressChanged) {
		t.Fatal(err)
	}
	plan := learning.PlanProgress(index, statuses(), target, true)
	if len(plan.Units) != 2 {
		t.Fatal(plan)
	}
	if err := learning.ApplyProgressPlan(db, user, target, true, plan.Token); err != nil {
		t.Fatal(err)
	}
	reset := learning.PlanProgress(index, statuses(), root, false)
	if len(reset.Units) != 4 {
		t.Fatal(reset)
	}
	if err := learning.ApplyProgressPlan(db, user, root, false, reset.Token); err != nil {
		t.Fatal(err)
	}
	if got := statuses(); len(got) != 1 || !got[ids[4]].Direct {
		t.Fatal(got)
	}
}

func TestLiveSemanticTargets(t *testing.T) {
	db := testutil.OpenPostgresDatabase(t, "live_goals")
	user, id := publishIntegrationUnit(t, db)
	p, err := learning.CreatePathWithGoals(db, user, "Live", nil, learning.Goals{Manual: []learning.WeightedTarget{{UnitID: id, Weight: 0.1}}, Semantic: []learning.SemanticGoal{{Description: "Example", Threshold: 0.5, Gain: 0.5}}})
	if err != nil {
		t.Fatal(err)
	}
	check := func(w float64) {
		t.Helper()
		paths, err := learning.ListLearningPaths(db, user)
		if err != nil || len(paths) != 1 || len(paths[0].Semantic) != 1 || len(paths[0].Manual) != 1 || math.Abs(paths[0].Weights[id]-w) > 1e-6 {
			t.Fatalf("expected %v, got %+v %v", w, paths, err)
		}
	}
	check(0.1)
	e := testEmbedder("local")
	if _, err = learning.IndexGoal(t.Context(), db, e, 0); err != nil {
		t.Fatal(err)
	}
	if _, err = curriculumgraph.IndexUnit(t.Context(), db, testEmbedder("other"), 0); err != nil {
		t.Fatal(err)
	}
	check(0.1)
	if _, err = curriculumgraph.IndexUnit(t.Context(), db, e, 0); err != nil {
		t.Fatal(err)
	}
	check(0.3)
	result, err := curriculumgraph.SearchPublished(t.Context(), db, e, "Example", 10, 0)
	if err != nil || !result.Semantic || result.Total != 1 || len(result.Units) != 1 || result.Units[0].Match != "semantic" || result.Units[0].Similarity == nil || math.Abs(*result.Units[0].Similarity-0.8) > 1e-6 {
		t.Fatalf("hybrid hits %+v error %v", result, err)
	}
	if indexed, err := curriculumgraph.IndexUnit(t.Context(), db, e, 0); err != nil || indexed != 0 {
		t.Fatalf("unchanged unit reindexed: %d %v", indexed, err)
	}
	if _, err := db.Exec("UPDATE units SET content=content || ' updated' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	check(0.1)
	if indexed, err := curriculumgraph.IndexUnit(t.Context(), db, e, 0); err != nil || indexed != id {
		t.Fatal(indexed, err)
	}
	check(0.3)
	limit := 0.9
	goals := learning.Goals{Manual: []learning.WeightedTarget{{UnitID: id, Weight: 0.1}}, Semantic: []learning.SemanticGoal{{Description: "Example", Threshold: 0.5, Saturation: &limit, Gain: 0.5}}}
	if err = learning.UpdatePathWithGoals(db, user, p.ID, "Live", nil, goals); err != nil {
		t.Fatal(err)
	}
	check(0.375)
	limit = *result.Units[0].Similarity
	if err = learning.UpdatePathWithGoals(db, user, p.ID, "Live", nil, goals); err != nil {
		t.Fatal(err)
	}
	check(0.5)
	goals = learning.Goals{Semantic: []learning.SemanticGoal{{Description: "Example", Threshold: *result.Units[0].Similarity, Gain: 1}}}
	if err = learning.UpdatePathWithGoals(db, user, p.ID, "Live", nil, goals); err != nil {
		t.Fatal(err)
	}
	current, err := learning.GetLearningPath(db, user, p.ID)
	if err != nil || current == nil || len(current.Units) != 0 {
		t.Fatalf("match exactly at threshold: %+v %v", current, err)
	}
	if indexed, err := learning.IndexGoal(t.Context(), db, e, 0); err != nil || indexed != 0 {
		t.Fatalf("threshold edit reindexed: %d %v", indexed, err)
	}
}

type testEmbedder string

func (e testEmbedder) Space() string { return string(e) }
func (e testEmbedder) Embed(_ context.Context, text string) ([]float64, error) {
	if text == "Example" {
		return []float64{2, 0}, nil
	}
	return []float64{4, 3}, nil
}

type searchEmbedder struct{ testEmbedder }

func (searchEmbedder) Embed(_ context.Context, text string) ([]float64, error) {
	// Query vectors point along the first axis so its coordinate is the cosine.
	switch text {
	case "offline":
		return nil, errors.New("provider unavailable")
	case "Foundations\nLearn the foundations.":
		return []float64{0.49, math.Sqrt(1 - 0.49*0.49)}, nil
	case "Air\nLearn about air.":
		return []float64{0.42, math.Sqrt(1 - 0.42*0.42)}, nil
	default:
		return []float64{1, 0}, nil
	}
}

func TestPublishedSearchOrderingAndFallback(t *testing.T) {
	db := testutil.OpenPostgresDatabase(t, "hybrid_search")
	author, _ := publishIntegrationUnit(t, db)
	proposal, err := CreateCurriculumProposal(db, author, "More units", "Compare title, text and semantic matches.")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Air", "Air sensors", "Clean air", "Atmosphere"} {
		if _, err := CreateCurriculumUnit(db, author, proposal.ID, name, "Learn about air."); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := submitAndAcceptCurriculumProposal(db, author, proposal.ID); err != nil {
		t.Fatal(err)
	}
	e := searchEmbedder{testEmbedder("local")}
	if _, err := curriculumgraph.IndexUnit(t.Context(), db, e, 0); err != nil {
		t.Fatal(err)
	}
	search := func(provider curriculumgraph.Embedder, query string, offset int) curriculumgraph.PublishedSearch {
		t.Helper()
		r, err := curriculumgraph.SearchPublished(t.Context(), db, provider, query, 3, offset)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, provider := range []curriculumgraph.Embedder{nil, e} {
		r := search(provider, "air", 0)
		if len(r.Units) != 3 || r.Units[0].Name != "Air" || r.Units[1].Name != "Air sensors" || r.Units[2].Name != "Clean air" {
			t.Fatal(r)
		}
	}
	if r := search(e, "air", 3); r.Total != 5 || len(r.Units) != 2 || r.Units[0].Match != "content" || r.Units[1].Match != "semantic" {
		t.Fatal(r)
	}
	if r := search(nil, "air", 3); r.Semantic || r.Total != 4 || len(r.Units) != 1 || r.Units[0].Match != "content" {
		t.Fatal(r)
	}
	if r := search(nil, "%", 0); r.Total != 0 {
		t.Fatal(r)
	}
	if r := search(e, "air", 6); !r.Semantic || r.Total != 5 || len(r.Units) != 0 {
		t.Fatal(r)
	}

	if r := search(e, "offline", 0); r.Semantic || r.Total != 0 {
		t.Fatal(r)
	}
	if _, err := curriculumgraph.IndexUnit(t.Context(), db, e, 0); err != nil {
		t.Fatal(err)
	}
	if r := search(e, "related", 0); r.Total != 1 || len(r.Units) != 1 || r.Units[0].Name != "Foundations" {
		t.Fatal(r)
	}
	if _, err := curriculumgraph.IndexUnit(t.Context(), db, e, 0); err != nil {
		t.Fatal(err)
	}
	if r := search(e, "related", 0); r.Total != 1 || len(r.Units) != 1 || r.Units[0].Name != "Air sensors" {
		t.Fatal(r)
	}
}
