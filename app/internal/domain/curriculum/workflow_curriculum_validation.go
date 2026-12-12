package curriculum

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
)

var ErrProposalInvalid = errors.New("curriculum proposal is invalid")

type ProposalValidationError struct {
	ChangeID int64
	Reason   string
}

func (err *ProposalValidationError) Error() string {
	if err.ChangeID == 0 {
		return "proposal is invalid: " + err.Reason
	}
	return fmt.Sprintf("proposal change %d is invalid: %s", err.ChangeID, err.Reason)
}

func (err *ProposalValidationError) Unwrap() error {
	return ErrProposalInvalid
}

type curriculumDependencyKey struct {
	unitID         int64
	prerequisiteID int64
}

type curriculumProposalValidationState struct {
	units               map[int64]curriculumgraph.Unit
	dependents          map[int64]map[int64]bool
	createdUnits        map[int64]bool
	renamedUnits        map[int64]bool
	contentUpdatedUnits map[int64]bool
	deletedUnits        map[int64]bool
	changedDependencies map[curriculumDependencyKey]bool
	baseUnits           map[int64]bool
	recognitions        map[string]bool
}

func validateCurriculumProposal(base *curriculumgraph.CurriculumGraph, proposal *CurriculumProposal) error {
	return validateProposalGraph(base, proposal, true)
}

// Rebase reads only documents needed for comparisons. Submission still
// verifies the complete base, including all published documents.
func validateRebaseCandidate(base *curriculumgraph.CurriculumGraph, proposal *CurriculumProposal) error {
	return validateProposalGraph(base, proposal, false)
}

func validateProposalGraph(base *curriculumgraph.CurriculumGraph, proposal *CurriculumProposal, fullContent bool) error {
	if base == nil {
		return invalidProposal("the base curriculum is unavailable")
	}
	if proposal == nil || len(proposal.Changes) == 0 {
		return ErrProposalEmpty
	}
	state := &curriculumProposalValidationState{
		units:               make(map[int64]curriculumgraph.Unit, len(base.Units)),
		dependents:          make(map[int64]map[int64]bool, len(base.Units)),
		createdUnits:        make(map[int64]bool),
		renamedUnits:        make(map[int64]bool),
		contentUpdatedUnits: make(map[int64]bool),
		deletedUnits:        make(map[int64]bool),
		changedDependencies: make(map[curriculumDependencyKey]bool),
		baseUnits:           make(map[int64]bool, len(base.Units)),
		recognitions:        make(map[string]bool),
	}
	for _, unit := range base.Units {
		if unit.ID <= 0 || !validCurriculumText(unit.Name) || (fullContent && !validCurriculumText(unit.Content)) {
			return invalidProposal("the base curriculum contains an invalid unit")
		}
		if _, exists := state.units[unit.ID]; exists {
			return invalidProposal("the base curriculum contains duplicate unit identities")
		}
		state.units[unit.ID] = unit
		state.baseUnits[unit.ID] = true
	}
	for _, dependency := range base.Dependencies {
		key := curriculumDependencyKey{dependency.UnitID, dependency.PrerequisiteID}
		if dependency.UnitID == dependency.PrerequisiteID {
			return invalidProposal("the base curriculum contains a self-dependency")
		}
		if _, exists := state.units[dependency.UnitID]; !exists {
			return invalidProposal("the base curriculum contains a dependency with a missing unit")
		}
		if _, exists := state.units[dependency.PrerequisiteID]; !exists {
			return invalidProposal("the base curriculum contains a dependency with a missing prerequisite")
		}
		if state.dependents[key.prerequisiteID][key.unitID] {
			return invalidProposal("the base curriculum contains a duplicate dependency")
		}
		state.link(key)
	}
	if state.hasCycle() {
		return invalidProposal("the base curriculum contains a dependency cycle")
	}

	seenChangeIDs := make(map[int64]bool, len(proposal.Changes))
	var recognitions []CurriculumProposalChange
	for _, change := range canonicalCurriculumProposalChanges(proposal.Changes) {
		if change.ID <= 0 || seenChangeIDs[change.ID] {
			return invalidChange(change, "change identities are not unique")
		}
		seenChangeIDs[change.ID] = true
		if change.Kind == "recognition" {
			recognitions = append(recognitions, change)
			continue
		}
		if err := state.apply(change); err != nil {
			return err
		}
	}
	for _, change := range recognitions {
		if err := state.validateRecognition(change); err != nil {
			return err
		}
	}
	return nil
}

func canonicalCurriculumProposalChanges(
	changes []CurriculumProposalChange,
) []CurriculumProposalChange {
	ordered := make([]CurriculumProposalChange, 0, len(changes))
	for _, index := range canonicalCurriculumProposalChangeIndexes(changes) {
		ordered = append(ordered, changes[index])
	}
	return ordered
}

func canonicalCurriculumProposalChangeIndexes(changes []CurriculumProposalChange) []int {
	indexes := make([]int, len(changes))
	for index := range changes {
		indexes[index] = index
	}
	sort.SliceStable(indexes, func(i, j int) bool {
		left, right := changes[indexes[i]], changes[indexes[j]]
		leftRank, rightRank := curriculumProposalChangeRank(left.Kind), curriculumProposalChangeRank(right.Kind)
		if leftRank != rightRank {
			return leftRank < rightRank
		}
		if left.UnitID != right.UnitID {
			return left.UnitID < right.UnitID
		}
		leftPrerequisite, rightPrerequisite := int64(0), int64(0)
		if left.PrerequisiteID != nil {
			leftPrerequisite = *left.PrerequisiteID
		}
		if right.PrerequisiteID != nil {
			rightPrerequisite = *right.PrerequisiteID
		}
		if leftPrerequisite != rightPrerequisite {
			return leftPrerequisite < rightPrerequisite
		}
		return left.ID < right.ID
	})
	return indexes
}

func curriculumProposalChangeRank(kind string) int {
	switch kind {
	case "create_unit":
		return 1
	case "rename_unit", "update_content":
		return 2
	case "remove_dependency":
		return 3
	case "add_dependency":
		return 4
	case "recognition":
		return 5
	case "delete_unit":
		return 6
	default:
		return 7
	}
}

func (state *curriculumProposalValidationState) apply(change CurriculumProposalChange) error {
	switch change.Kind {
	case "create_unit":
		return state.createUnit(change)
	case "rename_unit":
		return state.renameUnit(change)
	case "update_content":
		return state.updateUnitContent(change)
	case "delete_unit":
		return state.deleteUnit(change)
	case "add_dependency":
		return state.addDependency(change)
	case "remove_dependency":
		return state.removeDependency(change)
	default:
		return invalidChange(change, fmt.Sprintf("unsupported change kind %q", change.Kind))
	}
}

func (state *curriculumProposalValidationState) validateRecognition(
	change CurriculumProposalChange,
) error {
	recognition := change.Recognition
	if recognition == nil {
		return invalidChange(change, "the recognition detail is missing")
	}
	if len(recognition.Sources) == 0 {
		return invalidChange(change, "the recognition has no source units")
	}
	if len(recognition.Targets) == 0 {
		return invalidChange(change, "the recognition has no target units")
	}
	sourceIDs := make([]int64, 0, len(recognition.Sources))
	seenSources := make(map[int64]bool, len(recognition.Sources))
	for _, source := range recognition.Sources {
		if source.ID <= 0 || seenSources[source.ID] {
			return invalidChange(change, "the recognition contains an invalid or duplicate source")
		}
		if !state.baseUnits[source.ID] {
			return invalidChange(change, "a recognition source is not present in the base curriculum")
		}
		seenSources[source.ID] = true
		sourceIDs = append(sourceIDs, source.ID)
	}
	targetIDs := make([]int64, 0, len(recognition.Targets))
	seenTargets := make(map[int64]bool, len(recognition.Targets))
	for _, target := range recognition.Targets {
		if target.ID <= 0 || seenTargets[target.ID] {
			return invalidChange(change, "the recognition contains an invalid or duplicate target")
		}
		if _, exists := state.units[target.ID]; !exists {
			return invalidChange(change, "a recognition target is not present in the resulting curriculum")
		}
		seenTargets[target.ID] = true
		targetIDs = append(targetIDs, target.ID)
	}
	sort.Slice(sourceIDs, func(i, j int) bool { return sourceIDs[i] < sourceIDs[j] })
	sort.Slice(targetIDs, func(i, j int) bool { return targetIDs[i] < targetIDs[j] })
	key := fmt.Sprintf("%v->%v", sourceIDs, targetIDs)
	if state.recognitions[key] {
		return invalidChange(change, "the same recognition is declared more than once")
	}
	state.recognitions[key] = true
	return nil
}

func (state *curriculumProposalValidationState) createUnit(change CurriculumProposalChange) error {
	if change.UnitID != change.ID {
		return invalidChange(change, "a unit creation must use the creation change as its identity")
	}
	if !validCurriculumText(change.UnitName) {
		return invalidChange(change, "the unit name is empty or not normalized")
	}
	if !validCurriculumText(change.UnitContent) {
		return invalidChange(change, "the unit content is empty or not normalized")
	}
	if _, exists := state.units[change.UnitID]; exists || state.createdUnits[change.UnitID] {
		return invalidChange(change, "the unit identity already exists")
	}
	state.units[change.UnitID] = curriculumgraph.Unit{
		ID: change.UnitID, Name: change.UnitName, Content: change.UnitContent,
	}
	state.createdUnits[change.UnitID] = true
	return nil
}

func (state *curriculumProposalValidationState) renameUnit(change CurriculumProposalChange) error {
	unit, exists := state.units[change.UnitID]
	if !exists {
		return invalidChange(change, "the unit to rename does not exist")
	}
	if state.renamedUnits[change.UnitID] {
		return invalidChange(change, "the same unit is renamed more than once")
	}
	if !validCurriculumText(change.UnitName) {
		return invalidChange(change, "the unit name is empty or not normalized")
	}
	if change.UnitName == unit.Name {
		return invalidChange(change, "the rename has no effect")
	}
	unit.Name = change.UnitName
	state.units[change.UnitID] = unit
	state.renamedUnits[change.UnitID] = true
	return nil
}

func (state *curriculumProposalValidationState) updateUnitContent(change CurriculumProposalChange) error {
	unit, exists := state.units[change.UnitID]
	if !exists {
		return invalidChange(change, "the unit to update does not exist")
	}
	if state.contentUpdatedUnits[change.UnitID] {
		return invalidChange(change, "the same unit content is updated more than once")
	}
	if !validCurriculumText(change.UnitContent) {
		return invalidChange(change, "the unit content is empty or not normalized")
	}
	if !validCurriculumText(unit.Content) {
		return invalidProposal("the base curriculum contains an invalid unit")
	}
	if change.UnitContent == unit.Content {
		return invalidChange(change, "the content update has no effect")
	}
	unit.Content = change.UnitContent
	state.units[change.UnitID] = unit
	state.contentUpdatedUnits[change.UnitID] = true
	return nil
}

func (state *curriculumProposalValidationState) deleteUnit(change CurriculumProposalChange) error {
	if state.deletedUnits[change.UnitID] {
		return invalidChange(change, "the same unit is deleted more than once")
	}
	_, exists := state.units[change.UnitID]
	if !exists {
		return invalidChange(change, "the unit to delete does not exist")
	}
	if state.createdUnits[change.UnitID] {
		return invalidChange(change, "a unit created and deleted by the same proposal must be omitted")
	}
	if state.renamedUnits[change.UnitID] || state.contentUpdatedUnits[change.UnitID] {
		return invalidChange(change, "changes superseded by the unit deletion must be omitted")
	}
	if len(state.dependents[change.UnitID]) != 0 {
		return invalidChange(change, "another unit still depends on the unit being deleted")
	}
	for prerequisiteID, dependents := range state.dependents {
		if dependents[change.UnitID] {
			if state.changedDependencies[curriculumDependencyKey{change.UnitID, prerequisiteID}] {
				return invalidChange(change, "dependency changes superseded by the unit deletion must be omitted")
			}
			delete(dependents, change.UnitID)
		}
	}
	delete(state.units, change.UnitID)
	state.deletedUnits[change.UnitID] = true
	return nil
}

func (state *curriculumProposalValidationState) addDependency(change CurriculumProposalChange) error {
	key, err := state.validateDependencyChange(change)
	if err != nil {
		return err
	}
	if state.dependents[key.prerequisiteID][key.unitID] {
		return invalidChange(change, "the dependency already exists")
	}
	if state.dependencyCreatesCycle(key) {
		return invalidChange(change, "the dependency creates a cycle")
	}
	state.link(key)
	state.changedDependencies[key] = true
	return nil
}

func (state *curriculumProposalValidationState) removeDependency(change CurriculumProposalChange) error {
	key, err := state.validateDependencyChange(change)
	if err != nil {
		return err
	}
	if !state.dependents[key.prerequisiteID][key.unitID] {
		return invalidChange(change, "the dependency does not exist")
	}
	delete(state.dependents[key.prerequisiteID], key.unitID)
	state.changedDependencies[key] = true
	return nil
}

func (state *curriculumProposalValidationState) validateDependencyChange(change CurriculumProposalChange) (curriculumDependencyKey, error) {
	if change.PrerequisiteID == nil {
		return curriculumDependencyKey{}, invalidChange(change, "the dependency has no prerequisite")
	}
	key := curriculumDependencyKey{change.UnitID, *change.PrerequisiteID}
	if key.unitID == key.prerequisiteID {
		return curriculumDependencyKey{}, invalidChange(change, "a unit cannot depend on itself")
	}
	if _, exists := state.units[key.unitID]; !exists {
		return curriculumDependencyKey{}, invalidChange(change, "the dependent unit does not exist")
	}
	if _, exists := state.units[key.prerequisiteID]; !exists {
		return curriculumDependencyKey{}, invalidChange(change, "the prerequisite unit does not exist")
	}
	if state.changedDependencies[key] {
		return curriculumDependencyKey{}, invalidChange(change, "the same dependency is changed more than once")
	}
	return key, nil
}

func (state *curriculumProposalValidationState) link(key curriculumDependencyKey) {
	if state.dependents[key.prerequisiteID] == nil {
		state.dependents[key.prerequisiteID] = make(map[int64]bool)
	}
	state.dependents[key.prerequisiteID][key.unitID] = true
}

// Check the whole base in one topological pass. Proposed edges are checked
// individually so a cycle can still be attributed to the change that closes it.
func (state *curriculumProposalValidationState) hasCycle() bool {
	remaining := make(map[int64]int, len(state.units))
	for _, dependents := range state.dependents {
		for id := range dependents {
			remaining[id]++
		}
	}
	var ready []int64
	for id := range state.units {
		if remaining[id] == 0 {
			ready = append(ready, id)
		}
	}
	for i := 0; i < len(ready); i++ {
		for id := range state.dependents[ready[i]] {
			remaining[id]--
			if remaining[id] == 0 {
				ready = append(ready, id)
			}
		}
	}
	return len(ready) != len(state.units)
}

func (state *curriculumProposalValidationState) dependencyCreatesCycle(candidate curriculumDependencyKey) bool {
	pending := []int64{candidate.unitID}
	visited := make(map[int64]bool)
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if current == candidate.prerequisiteID {
			return true
		}
		if visited[current] {
			continue
		}
		visited[current] = true
		for id := range state.dependents[current] {
			pending = append(pending, id)
		}
	}
	return false
}

func validCurriculumText(value string) bool {
	return value != "" && value == strings.TrimSpace(value)
}

func invalidProposal(reason string) error {
	return &ProposalValidationError{Reason: reason}
}

func invalidChange(change CurriculumProposalChange, reason string) error {
	return &ProposalValidationError{ChangeID: change.ID, Reason: reason}
}
