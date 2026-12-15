package curriculum

import (
	"database/sql"
	"errors"
	"fmt"

	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
)

func AddCurriculumRecognition(
	database *sql.DB,
	authorID, proposalID int64,
	sourceUnitIDs, targetUnitIDs []int64,
) error {
	return addCurriculumRecognition(database, authorID, proposalID, sourceUnitIDs, targetUnitIDs, false)
}

func addCurriculumRecognition(
	database *sql.DB,
	authorID, proposalID int64,
	sourceUnitIDs, targetUnitIDs []int64,
	idempotent bool,
) error {
	sourceUnitIDs = uniquePositiveIDs(sourceUnitIDs)
	targetUnitIDs = uniquePositiveIDs(targetUnitIDs)
	if len(sourceUnitIDs) == 0 {
		return ErrRecognitionSourcesRequired
	}
	if len(targetUnitIDs) == 0 {
		return ErrRecognitionTargetsRequired
	}
	tx, proposal, err := beginDraftMutation(database, authorID, proposalID)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if idempotent {
		for _, change := range proposal.Changes {
			if sameRecognitionUnitIDs(change.Recognition, sourceUnitIDs, targetUnitIDs) {
				return tx.Commit()
			}
		}
	}
	base, err := curriculumgraph.GetCurriculumGraph(tx)
	if err != nil {
		return err
	}
	result := CurriculumGraphWithProposal(base, proposal)
	recognition := &Recognition{}
	for _, unitID := range sourceUnitIDs {
		unit := base.Unit(unitID)
		if unit == nil {
			return curriculumgraph.ErrUnitNotFound
		}
		recognition.Sources = append(recognition.Sources, *unit)
	}
	for _, unitID := range targetUnitIDs {
		unit := result.Unit(unitID)
		if unit == nil {
			return curriculumgraph.ErrUnitNotFound
		}
		recognition.Targets = append(recognition.Targets, *unit)
	}
	if err := AddDraftCurriculumProposalChange(tx, proposalID, authorID, &CurriculumProposalChange{
		Kind: "recognition", Recognition: recognition,
	}); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrProposalNotFound
		}
		return err
	}
	if err := commitDraftEdit(tx, proposalID); err != nil {
		return fmt.Errorf("commit curriculum recognition: %w", err)
	}
	return nil
}

// EnsureCurriculumRecognition adds a recognition only when the draft does not
// already contain the same source and target sets. It gives retrying adapters
// an idempotent application operation without changing the lower-level add
// semantics used by the web and REST interfaces.
func EnsureCurriculumRecognition(
	database *sql.DB,
	authorID, proposalID int64,
	sourceUnitIDs, targetUnitIDs []int64,
) error {
	sources := uniquePositiveIDs(sourceUnitIDs)
	targets := uniquePositiveIDs(targetUnitIDs)
	if len(sources) == 0 {
		return ErrRecognitionSourcesRequired
	}
	if len(targets) == 0 {
		return ErrRecognitionTargetsRequired
	}
	return addCurriculumRecognition(database, authorID, proposalID, sources, targets, true)
}

func sameRecognitionUnitIDs(recognition *Recognition, sourceIDs, targetIDs []int64) bool {
	if recognition == nil || len(recognition.Sources) != len(sourceIDs) || len(recognition.Targets) != len(targetIDs) {
		return false
	}
	sources := make(map[int64]bool, len(sourceIDs))
	for _, id := range sourceIDs {
		sources[id] = true
	}
	for _, unit := range recognition.Sources {
		if !sources[unit.ID] {
			return false
		}
	}
	targets := make(map[int64]bool, len(targetIDs))
	for _, id := range targetIDs {
		targets[id] = true
	}
	for _, unit := range recognition.Targets {
		if !targets[unit.ID] {
			return false
		}
	}
	return true
}

func uniquePositiveIDs(ids []int64) []int64 {
	unique := make([]int64, 0, len(ids))
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
	}
	return unique
}

func recognitionContainsUnit(
	recognition *Recognition,
	unitID int64,
	includeSources, includeTargets bool,
) bool {
	if recognition == nil {
		return false
	}
	if includeSources {
		for _, source := range recognition.Sources {
			if source.ID == unitID {
				return true
			}
		}
	}
	if includeTargets {
		for _, target := range recognition.Targets {
			if target.ID == unitID {
				return true
			}
		}
	}
	return false
}
