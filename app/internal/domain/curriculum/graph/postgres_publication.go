package graph

import (
	"database/sql"
	"fmt"

	pgdatabase "universal-curriculum/internal/infrastructure/database"
)

// LockCurrentCurriculumProposal serializes publication against learning and draft mutations.
// Callers must hold the lock until their owning transaction completes.
func LockCurrentCurriculumProposal(q pgdatabase.QueryExecutor) (*int64, error) {
	return currentCurriculumProposalID(q, "FOR UPDATE", "lock curriculum projection")
}

// LockCurrentCurriculumProposalShared protects published-unit validation from concurrent publication.
func LockCurrentCurriculumProposalShared(q pgdatabase.QueryExecutor) (*int64, error) {
	return currentCurriculumProposalID(q, "FOR SHARE", "share curriculum projection")
}

func GetCurrentCurriculumProposalID(q pgdatabase.QueryExecutor) (*int64, error) {
	return currentCurriculumProposalID(q, "", "get curriculum projection")
}

func currentCurriculumProposalID(q pgdatabase.QueryExecutor, lock, operation string) (*int64, error) {
	var proposalID sql.NullInt64
	if err := q.QueryRow(`
		SELECT proposal_id
		FROM curriculum_projection_state
		WHERE singleton = TRUE
	` + lock).Scan(&proposalID); err != nil {
		return nil, fmt.Errorf("%s: %w", operation, err)
	}
	if !proposalID.Valid {
		return nil, nil
	}
	return &proposalID.Int64, nil
}
