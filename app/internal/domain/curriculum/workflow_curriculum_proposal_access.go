package curriculum

import (
	"context"
	"database/sql"
	"errors"

	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	pgdatabase "universal-curriculum/internal/infrastructure/database"
)

// GetVisibleCurriculumProposal returns a proposal when it is public or the
// requesting user is one of its authors. Private drafts are indistinguishable
// from missing proposals to avoid exposing their existence.
func GetVisibleCurriculumProposal(database pgdatabase.QueryExecutor, userID int64, isAdmin bool, proposalID int64) (*CurriculumProposal, error) {
	proposal, err := GetCurriculumProposal(database, proposalID)
	if err != nil {
		return nil, err
	}
	if proposal == nil || proposal.Status != "accepted" && proposal.Status != "submitted" && !isAdmin && !proposal.HasAuthor(userID) {
		return nil, ErrProposalNotFound
	}
	return proposal, nil
}

// GetEditableCurriculumProposal returns an authored draft. Other proposal
// states and drafts owned by someone else follow the same not-found semantics
// as visibility checks.
func GetEditableCurriculumProposal(database *sql.DB, userID, proposalID int64) (*CurriculumProposal, error) {
	proposal, err := GetVisibleCurriculumProposal(database, userID, false, proposalID)
	if err != nil {
		return nil, err
	}
	if proposal.Status != "draft" || !proposal.HasAuthor(userID) {
		return nil, ErrProposalNotFound
	}
	return proposal, nil
}

// ProposalSnapshot keeps the visible proposal and its rebase assessment on
// the same publication, even when another contributor publishes during a read.
type ProposalSnapshot struct {
	Graph             *curriculumgraph.CurriculumGraph
	CurrentProposalID *int64
	Proposal          *CurriculumProposal
	Rebase            *CurriculumProposalRebasePlan
}

func ReadProposalSnapshot(ctx context.Context, db *sql.DB, userID int64, isAdmin bool, proposalID int64) (*ProposalSnapshot, error) {
	var snapshot ProposalSnapshot
	if proposalID == 0 {
		var err error
		snapshot.Graph, snapshot.CurrentProposalID, err = curriculumgraph.GetCurriculumSnapshot(pgdatabase.WithContext(ctx, db))
		return &snapshot, err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	q := pgdatabase.WithContext(ctx, tx)
	proposal, err := GetVisibleCurriculumProposal(q, userID, isAdmin, proposalID)
	if err != nil && !errors.Is(err, ErrProposalNotFound) {
		return nil, err
	}
	snapshot.Proposal = proposal
	snapshot.Graph, snapshot.CurrentProposalID, err = curriculumgraph.GetCurriculumSnapshot(q)
	if err != nil {
		return nil, err
	}
	if proposal != nil && proposal.Status == "draft" {
		snapshot.Rebase, err = planCurriculumProposalRebase(ctx, tx, proposal, snapshot.CurrentProposalID, snapshot.Graph)
		if err != nil {
			return nil, err
		}
	}
	return &snapshot, nil
}
