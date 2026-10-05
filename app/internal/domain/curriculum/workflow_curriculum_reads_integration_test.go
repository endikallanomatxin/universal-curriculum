package curriculum

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	"universal-curriculum/internal/testutil"
)

type publishingCurriculumReader struct {
	*sql.DB
	publish func() error
}

func (reader *publishingCurriculumReader) Query(query string, args ...any) (*sql.Rows, error) {
	rows, err := reader.DB.Query(query, args...)
	if err == nil && reader.publish != nil {
		publish := reader.publish
		reader.publish = nil
		if err := publish(); err != nil {
			rows.Close()
			return nil, err
		}
	}
	return rows, err
}

func TestCurriculumSnapshotRemainsCoherentAcrossPublication(t *testing.T) {
	fixture := testutil.OpenPostgresDatabase(t, "curriculum_snapshot")
	database := testutil.OpenConcurrentPostgresDatabase(t, fixture)
	graph, publicationID, err := curriculumgraph.GetCurriculumSnapshot(database)
	if err != nil || publicationID != nil || len(graph.Units) != 0 || len(graph.Dependencies) != 0 {
		t.Fatalf("initial snapshot = %#v, publication = %v, err = %v", graph, publicationID, err)
	}
	authorID, sourceID := publishIntegrationUnit(t, fixture)
	oldID, err := curriculumgraph.GetCurrentCurriculumProposalID(database)
	if err != nil {
		t.Fatal(err)
	}
	proposal, err := CreateCurriculumProposal(database, authorID, "Extend snapshot", "Add a dependent unit while a reader is active.")
	if err != nil {
		t.Fatal(err)
	}
	target, err := CreateCurriculumUnit(database, authorID, proposal.ID, "Dependent", "Learn after the source.")
	if err != nil {
		t.Fatal(err)
	}
	if err := AddUnitDependency(database, authorID, proposal.ID, target.ID, sourceID); err != nil {
		t.Fatal(err)
	}
	if err := SubmitCurriculumProposal(database, authorID, proposal.ID); err != nil {
		t.Fatal(err)
	}
	reader := &publishingCurriculumReader{DB: database, publish: func() error {
		_, err := AcceptCurriculumProposal(database, proposal.ID)
		return err
	}}
	graph, publicationID, err = curriculumgraph.GetCurriculumSnapshot(reader)
	if err != nil || !sameOptionalID(publicationID, oldID) || len(graph.Units) != 1 || len(graph.Dependencies) != 0 {
		t.Fatalf("interrupted snapshot = %#v, publication = %v, err = %v", graph, publicationID, err)
	}
	graph, publicationID, err = curriculumgraph.GetCurriculumSnapshot(database)
	if err != nil || publicationID == nil || *publicationID != proposal.ID || len(graph.Units) != 2 || !graph.HasDependency(target.ID, sourceID) {
		t.Fatalf("published snapshot = %#v, publication = %v, err = %v", graph, publicationID, err)
	}
}

func TestCurriculumProposalUnitResolvesFocusedHistoricalContent(t *testing.T) {
	database := testutil.OpenPostgresDatabase(t, "focused_unit_history")
	var authorID int64
	if err := database.QueryRow(`INSERT INTO users (full_name, is_admin) VALUES ('History Editor', TRUE) RETURNING id`).Scan(&authorID); err != nil {
		t.Fatal(err)
	}
	base, err := CreateCurriculumProposal(database, authorID, "Base", "Create the original unit.")
	if err != nil {
		t.Fatal(err)
	}
	unit, err := CreateCurriculumUnit(database, authorID, base.ID, "Memoization", "Original content.")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := submitAndAcceptCurriculumProposal(database, authorID, base.ID); err != nil {
		t.Fatal(err)
	}

	revision, err := CreateCurriculumProposal(database, authorID, "Revision", "Revise and extend the curriculum.")
	if err != nil {
		t.Fatal(err)
	}
	if err := UpdateCurriculumUnitContent(database, authorID, revision.ID, unit.ID, "Revised content."); err != nil {
		t.Fatal(err)
	}
	created, err := CreateCurriculumUnit(database, authorID, revision.ID, "Cache keys", "Created in the revision.")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := submitAndAcceptCurriculumProposal(database, authorID, revision.ID); err != nil {
		t.Fatal(err)
	}
	revision, err = GetCurriculumProposal(database, revision.ID)
	if err != nil {
		t.Fatal(err)
	}

	later, err := CreateCurriculumProposal(database, authorID, "Later", "Change the current projection again.")
	if err != nil {
		t.Fatal(err)
	}
	if err := UpdateCurriculumUnitContent(database, authorID, later.ID, unit.ID, "Current content."); err != nil {
		t.Fatal(err)
	}
	if _, err := submitAndAcceptCurriculumProposal(database, authorID, later.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`ALTER TABLE units RENAME COLUMN content TO unavailable_content`); err != nil {
		t.Fatal(err)
	}

	resolved, previous, historical, err := CurriculumProposalUnit(context.Background(), database, revision, unit.ID)
	if err != nil || resolved == nil || resolved.Content != "Revised content." || previous == nil || previous.Content != "Original content." || historical {
		t.Fatalf("historical revised unit = %#v previous=%#v historical=%v err=%v", resolved, previous, historical, err)
	}
	resolved, previous, historical, err = CurriculumProposalUnit(context.Background(), database, revision, created.ID)
	if err != nil || resolved == nil || resolved.Content != "Created in the revision." || previous != nil || historical {
		t.Fatalf("historical created unit = %#v previous=%#v historical=%v err=%v", resolved, previous, historical, err)
	}
}

func TestSearchCurriculumProposalUnitsUsesBaseAndWorkingStates(t *testing.T) {
	database := testutil.OpenPostgresDatabase(t, "proposal_unit_search")
	var authorID int64
	if err := database.QueryRow(`INSERT INTO users (full_name, is_admin) VALUES ('Search Editor', TRUE) RETURNING id`).Scan(&authorID); err != nil {
		t.Fatal(err)
	}
	base, err := CreateCurriculumProposal(database, authorID, "Search base", "Create searchable units.")
	if err != nil {
		t.Fatal(err)
	}
	deleted, err := CreateCurriculumUnit(database, authorID, base.ID, "Shared old concept", "Old.")
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := CreateCurriculumUnit(database, authorID, base.ID, "Shared original name", "Original.")
	if err != nil {
		t.Fatal(err)
	}
	for index := 0; index < 25; index++ {
		if _, err := CreateCurriculumUnit(database, authorID, base.ID, fmt.Sprintf("Bounded match %02d", index), "Content."); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := submitAndAcceptCurriculumProposal(database, authorID, base.ID); err != nil {
		t.Fatal(err)
	}
	draft, err := CreateCurriculumProposal(database, authorID, "Working search", "Change search membership.")
	if err != nil {
		t.Fatal(err)
	}
	if err := DeleteCurriculumUnit(database, authorID, draft.ID, deleted.ID); err != nil {
		t.Fatal(err)
	}
	if err := UpdateCurriculumUnit(database, authorID, draft.ID, renamed.ID, "Shared renamed concept"); err != nil {
		t.Fatal(err)
	}
	created, err := CreateCurriculumUnit(database, authorID, draft.ID, "Shared created concept", "Created.")
	if err != nil {
		t.Fatal(err)
	}
	draft, err = GetCurriculumProposal(database, draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	historical, previous, isHistorical, err := CurriculumProposalUnit(context.Background(), database, draft, deleted.ID)
	if err != nil || historical == nil || historical.Content != "Old." || previous == nil || !isHistorical {
		t.Fatalf("deleted proposal unit = %#v previous=%#v historical=%v err=%v", historical, previous, isHistorical, err)
	}

	sources, err := SearchCurriculumProposalUnits(context.Background(), database, draft, CurriculumUnitSearchRecognitionSource, "shared", 20)
	if err != nil || !unitIDsContain(sources, deleted.ID) || !unitIDsContain(sources, renamed.ID) || unitIDsContain(sources, created.ID) {
		t.Fatalf("recognition sources = %#v err=%v", sources, err)
	}
	targets, err := SearchCurriculumProposalUnits(context.Background(), database, draft, CurriculumUnitSearchRecognitionTarget, "shared", 20)
	if err != nil || unitIDsContain(targets, deleted.ID) || !unitIDsContain(targets, renamed.ID) || !unitIDsContain(targets, created.ID) {
		t.Fatalf("recognition targets = %#v err=%v", targets, err)
	}
	dependencies, err := SearchCurriculumProposalUnits(context.Background(), database, draft, CurriculumUnitSearchDependency, "shared", 20)
	if err != nil || unitIDsContain(dependencies, deleted.ID) || !unitIDsContain(dependencies, created.ID) {
		t.Fatalf("dependency candidates = %#v err=%v", dependencies, err)
	}
	bounded, err := SearchCurriculumProposalUnits(context.Background(), database, draft, CurriculumUnitSearchDependency, "bounded", 20)
	if err != nil || len(bounded) != 20 {
		t.Fatalf("bounded search count = %d err=%v", len(bounded), err)
	}
	empty, err := SearchCurriculumProposalUnits(context.Background(), database, draft, CurriculumUnitSearchDependency, "", 20)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty search = %#v err=%v", empty, err)
	}
}

func unitIDsContain(units []curriculumgraph.Unit, id int64) bool {
	for _, unit := range units {
		if unit.ID == id {
			return true
		}
	}
	return false
}

func TestSearchCurriculumProposalUnitsHonorsContextCancellation(t *testing.T) {
	fixtureDatabase := testutil.OpenPostgresDatabase(t, "proposal_search_context")
	database := testutil.OpenConcurrentPostgresDatabase(t, fixtureDatabase)
	var authorID int64
	if err := database.QueryRow(`INSERT INTO users (full_name) VALUES ('Cancelable Searcher') RETURNING id`).Scan(&authorID); err != nil {
		t.Fatal(err)
	}
	proposal, err := CreateCurriculumProposal(database, authorID, "Cancelable search", "Stop abandoned picker searches.")
	if err != nil {
		t.Fatal(err)
	}
	held, err := database.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer held.Rollback()
	if _, err := held.Exec(`LOCK TABLE units IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err = SearchCurriculumProposalUnits(ctx, database, proposal, CurriculumUnitSearchDependency, "unit", 20)
	if err == nil || ctx.Err() != context.DeadlineExceeded {
		t.Fatalf("canceled proposal search error = %v context=%v", err, ctx.Err())
	}
}
