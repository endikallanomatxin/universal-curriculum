package services

import (
	"database/sql"
	"testing"
	"time"

	"universal-curriculum/internal/db"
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
		if err := db.SetUnitCompleted(database, authorID, sourceID, true); err != nil {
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
	proposal, err = db.GetCurriculumProposal(database, proposal.ID)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := database.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	if _, err := db.LockCurrentCurriculumProposal(tx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.LockCurriculumProposal(tx, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AcceptSubmittedCurriculumProposal(tx, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.MaterializeCurriculumRecognitions(tx, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.MigrateLearningPathTargets(tx, proposal.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.ApplyCurriculumProposalToProjection(tx, proposal.ID, proposal.Changes); err != nil {
		t.Fatal(err)
	}
	return tx, authorID, sourceID, target.ID, proposal.ID
}

func TestProgressChangesWaitForPublication(t *testing.T) {
	for _, completed := range []bool{false, true} {
		name := "return_to_pending"
		if completed {
			name = "complete_after_publication"
		}
		t.Run(name, func(t *testing.T) {
			fixture := openPostgresIntegrationDatabase(t, "progress_publication")
			database := openConcurrentPostgresIntegrationDatabase(t, fixture)
			tx, userID, sourceID, targetID, proposalID := stagedRecognitionPublication(t, fixture, !completed)
			result := make(chan error, 1)
			go func() { result <- db.SetUnitCompleted(database, userID, sourceID, completed) }()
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
			statuses, err := db.UnitCompletionStatuses(fixture, userID)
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
