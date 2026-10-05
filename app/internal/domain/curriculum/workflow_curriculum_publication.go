package curriculum

import (
	"database/sql"
	"fmt"

	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	learning "universal-curriculum/internal/domain/curriculum/learning"
)

func SubmitCurriculumProposal(
	database *sql.DB,
	authorID, proposalID int64,
) error {
	tx, proposal, err := beginDraftMutation(database, authorID, proposalID)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if len(proposal.Changes) == 0 {
		return ErrProposalEmpty
	}
	graph, err := curriculumgraph.GetCurriculumGraphWithContent(tx)
	if err != nil {
		return err
	}
	if err := validateCurriculumProposal(graph, proposal); err != nil {
		return err
	}
	ok, err := SubmitDraftCurriculumProposal(tx, proposalID, authorID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrProposalNotFound
	}
	return tx.Commit()
}

func AcceptCurriculumProposal(database *sql.DB, proposalID int64) (CurriculumProposalRebaseSummary, error) {
	var summary CurriculumProposalRebaseSummary
	tx, err := beginCurriculumProposal(database)
	if err != nil {
		return summary, err
	}
	defer tx.Rollback()
	currentProposalID, err := curriculumgraph.LockCurrentCurriculumProposal(tx)
	if err != nil {
		return summary, err
	}
	locked, err := LockCurriculumProposal(tx, proposalID)
	if err != nil {
		return summary, err
	}
	if !locked {
		return summary, ErrProposalNotFound
	}
	proposal, err := GetCurriculumProposal(tx, proposalID)
	if err != nil {
		return summary, err
	}
	if proposal == nil || proposal.Status != "submitted" {
		return summary, ErrProposalNotFound
	}
	if !sameOptionalID(proposal.BaseProposalID, currentProposalID) {
		return summary, ErrProposalOutdated
	}
	ok, err := AcceptSubmittedCurriculumProposal(tx, proposalID)
	if err != nil {
		return summary, err
	}
	if !ok {
		return summary, ErrProposalNotFound
	}
	if err := learning.MaterializeCurriculumRecognitions(tx, proposalID); err != nil {
		return summary, err
	}
	if err := learning.MigrateLearningPathTargets(tx, proposalID); err != nil {
		return summary, err
	}
	if err := ApplyCurriculumProposalToProjection(tx, proposalID, proposal.Changes); err != nil {
		return summary, err
	}
	if err := tx.Commit(); err != nil {
		return summary, fmt.Errorf("commit curriculum proposal publication: %w", err)
	}
	return summary, nil
}

func RejectCurriculumProposal(database *sql.DB, proposalID int64) error {
	tx, err := beginCurriculumProposal(database)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	locked, err := LockCurriculumProposal(tx, proposalID)
	if err != nil {
		return err
	}
	if !locked {
		return ErrProposalNotFound
	}
	ok, err := RejectSubmittedCurriculumProposal(tx, proposalID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrProposalNotFound
	}
	return tx.Commit()
}
