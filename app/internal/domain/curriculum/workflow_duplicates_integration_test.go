package curriculum

import (
	"testing"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	"universal-curriculum/internal/testutil"
)

func TestPublishedDuplicates(t *testing.T) {
	db := testutil.OpenPostgresDatabase(t, "published_duplicates")
	user, first := publishIntegrationUnit(t, db)
	draft, err := CreateCurriculumProposal(db, user, "More units", "Compare units after publication.")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"FOUNDATIONS", "Basic concepts"} {
		if _, err := CreateCurriculumUnit(db, user, draft.ID, name, "Independent explanation."); err != nil {
			t.Fatal(err)
		}
	}
	review := func(e curriculumgraph.Embedder, offset int) curriculumgraph.DuplicateReview {
		t.Helper()
		r, err := curriculumgraph.PublishedDuplicates(t.Context(), db, e, 2, offset)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	e := testEmbedder("duplicates")
	if r := review(e, 0); r.Published != 1 || r.Total != 0 || len(r.Pairs) != 0 {
		t.Fatal(r)
	}
	if _, err := submitAndAcceptCurriculumProposal(db, user, draft.ID); err != nil {
		t.Fatal(err)
	}
	if r := review(nil, 0); r.Published != 3 || r.Indexed != 0 || r.Total != 1 || len(r.Pairs) != 1 || !r.Pairs[0].SameTitle {
		t.Fatal(r)
	}
	for i := 0; i < 3; i++ {
		if _, err := curriculumgraph.IndexUnit(t.Context(), db, e, 0); err != nil {
			t.Fatal(err)
		}
	}
	r := review(e, 0)
	if r.Total != 3 || r.Indexed != 3 || len(r.Pairs) != 2 || !r.Pairs[0].SameTitle || r.Pairs[1].SameTitle {
		t.Fatal(r)
	}
	last := review(e, 2)
	if last.Total != 3 || len(last.Pairs) != 1 {
		t.Fatal(last)
	}
	seen := map[[2]int64]bool{}
	for _, pair := range append(r.Pairs, last.Pairs...) {
		key := [2]int64{pair.First.ID, pair.Second.ID}
		if key[0] >= key[1] || seen[key] || pair.Similarity < 0.99 {
			t.Fatal(pair)
		}
		seen[key] = true
	}
	if r := review(testEmbedder("different"), 0); r.Indexed != 0 || r.Total != 1 {
		t.Fatal(r)
	}
	if _, err := db.Exec("UPDATE units SET content='Changed' WHERE id=$1", first); err != nil {
		t.Fatal(err)
	}
	if r := review(e, 0); r.Indexed != 2 || r.Total != 2 {
		t.Fatal(r)
	}
}
