package server

import (
	"sync"
	"testing"

	"universal-curriculum/internal/domain/curriculum"
)

func TestPublishedGraphRefreshesBothViewsAfterPublication(t *testing.T) {
	db := openAPIIntegrationDatabase(t)
	server := &Server{Database: db}
	empty, err := server.publishedGraph()
	if err != nil {
		t.Fatal(err)
	}
	if empty.proposalID != nil || len(empty.reduced().Snapshot().Units) != 0 {
		t.Fatal("expected an empty initial publication")
	}
	owner, base := createCurriculumModificationFixture(t, db)
	first, err := server.publishedGraph()
	if err != nil {
		t.Fatal(err)
	}
	if !first.reduced().HasUnit(base.ID) {
		t.Fatal("initial publication was not detected")
	}

	proposal, err := curriculum.CreateCurriculumProposal(db, owner.ID, "Extend curriculum", "Add a redundant prerequisite.")
	if err != nil {
		t.Fatal(err)
	}
	middle, err := curriculum.CreateCurriculumUnit(db, owner.ID, proposal.ID, "Intermediate", "Intermediate material.")
	if err != nil {
		t.Fatal(err)
	}
	end, err := curriculum.CreateCurriculumUnit(db, owner.ID, proposal.ID, "Advanced", "Advanced material.")
	if err != nil {
		t.Fatal(err)
	}
	for _, edge := range [][2]int64{{middle.ID, base.ID}, {end.ID, middle.ID}, {end.ID, base.ID}} {
		if err := curriculum.AddUnitDependency(db, owner.ID, proposal.ID, edge[0], edge[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := curriculum.SubmitCurriculumProposal(db, owner.ID, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if draft, err := server.publishedGraph(); err != nil || draft != first {
		t.Fatalf("unpublished changes invalidated the cache: %v", err)
	}
	if _, err := curriculum.AcceptCurriculumProposal(db, proposal.ID); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			current, err := server.publishedGraph()
			if err != nil {
				t.Error(err)
				return
			}
			reduced := current.reduced()
			if current.proposalID == nil || *current.proposalID != proposal.ID || !current.full.HasDependency(end.ID, base.ID) ||
				reduced.HasDependency(end.ID, base.ID) || !reduced.HasDependency(end.ID, middle.ID) || !reduced.HasDependency(middle.ID, base.ID) {
				t.Error("inconsistent published and reduced views")
			}
			if reduced != server.publication.current.Load().reduced() {
				t.Error("concurrent readers did not share the reduced index")
			}
		})
	}
	wg.Wait()
	if first.full.HasUnit(end.ID) || first.reduced().HasUnit(end.ID) {
		t.Fatal("previous snapshot mutated during refresh")
	}
}
