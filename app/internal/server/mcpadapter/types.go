package mcpadapter

import (
	"time"
	"universal-curriculum/internal/domain/curriculum"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	learning "universal-curriculum/internal/domain/curriculum/learning"
)

type toolError struct {
	Code      string            `json:"code"`
	Message   string            `json:"message"`
	Fields    map[string]string `json:"fields,omitempty"`
	Retryable bool              `json:"retryable"`
}

type toolOutput[T any] struct {
	OK    bool       `json:"ok"`
	Data  *T         `json:"data,omitempty"`
	Error *toolError `json:"error,omitempty"`
}

type unitSummary struct {
	Weight     float64  `json:"weight,omitempty"`
	Match      string   `json:"match,omitempty"`
	Similarity *float64 `json:"similarity,omitempty"`
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	Retired    bool     `json:"retired"`
}

type unit struct {
	unitSummary
	Content         string  `json:"content"`
	PrerequisiteIDs []int64 `json:"prerequisite_ids"`
	DependentIDs    []int64 `json:"dependent_ids"`
	CreatedAt       string  `json:"created_at,omitempty"`
	UpdatedAt       string  `json:"updated_at,omitempty"`
}

type dependency struct {
	UnitID         int64 `json:"unit_id"`
	PrerequisiteID int64 `json:"prerequisite_id"`
}

type curriculumDetail struct {
	ProposalID   *int64       `json:"proposal_id,omitempty"`
	Units        []unit       `json:"units"`
	Dependencies []dependency `json:"dependencies"`
}

type curriculumOverview struct {
	ProposalID   *int64        `json:"proposal_id,omitempty"`
	Units        []unitSummary `json:"units"`
	Dependencies []dependency  `json:"dependencies"`
}

func curriculumOverviewRepresentation(graph *curriculumgraph.CurriculumGraph, proposalID *int64) curriculumOverview {
	result := curriculumOverview{
		ProposalID: proposalID, Units: make([]unitSummary, 0, len(graph.Units)),
		Dependencies: make([]dependency, 0, len(graph.Dependencies)),
	}
	for _, model := range graph.Units {
		result.Units = append(result.Units, newUnitSummary(model))
	}
	for _, model := range graph.Dependencies {
		result.Dependencies = append(result.Dependencies, dependency{
			UnitID: model.UnitID, PrerequisiteID: model.PrerequisiteID,
		})
	}
	return result
}

func unitRepresentation(model curriculumgraph.Unit, dependencies []curriculumgraph.UnitDependency) unit {
	result := unit{
		unitSummary: newUnitSummary(model), Content: model.Content,
		PrerequisiteIDs: []int64{}, DependentIDs: []int64{},
	}
	if !model.CreatedAt.IsZero() {
		result.CreatedAt = model.CreatedAt.UTC().Format(time.RFC3339)
	}
	if !model.UpdatedAt.IsZero() {
		result.UpdatedAt = model.UpdatedAt.UTC().Format(time.RFC3339)
	}
	for _, relationship := range dependencies {
		if relationship.UnitID == model.ID {
			result.PrerequisiteIDs = append(result.PrerequisiteIDs, relationship.PrerequisiteID)
		}
		if relationship.PrerequisiteID == model.ID {
			result.DependentIDs = append(result.DependentIDs, relationship.UnitID)
		}
	}
	return result
}

type learningPath struct {
	Manual   []learning.WeightedTarget `json:"manual_targets,omitempty"`
	Semantic []learning.SemanticGoal   `json:"semantic_goals,omitempty"`

	ID            int64         `json:"id"`
	Name          string        `json:"name"`
	TargetUnits   []unitSummary `json:"target_units"`
	CreatedAt     string        `json:"created_at"`
	UpdatedAt     string        `json:"updated_at"`
	Revision      int64         `json:"revision"`
	Collaborative bool          `json:"collaborative"`
	CanEdit       bool          `json:"can_edit"`
	Following     bool          `json:"following"`
}

type progress struct {
	UnitID     int64 `json:"unit_id"`
	Direct     bool  `json:"direct"`
	Recognized bool  `json:"recognized"`
	Completed  bool  `json:"completed"`
}

type recommendation struct {
	LearningPathID   int64             `json:"learning_path_id"`
	LearningPathName string            `json:"learning_path_name"`
	Units            []recommendedUnit `json:"units"`
}

type recommendedUnit struct {
	unitSummary
	Reason string `json:"reason"`
}

type proposal struct {
	ID             int64            `json:"id"`
	Title          string           `json:"title"`
	Rationale      string           `json:"rationale"`
	Status         string           `json:"status"`
	BaseProposalID *int64           `json:"base_proposal_id,omitempty"`
	AuthorIDs      []int64          `json:"author_ids"`
	AuthorName     string           `json:"author_name"`
	ChangeCount    int              `json:"change_count"`
	CreatedAt      string           `json:"created_at"`
	AcceptedAt     *string          `json:"accepted_at,omitempty"`
	SubmittedAt    *string          `json:"submitted_at,omitempty"`
	DecidedAt      *string          `json:"decided_at,omitempty"`
	Changes        []proposalChange `json:"changes,omitempty"`
}

type proposalChange struct {
	ID             int64        `json:"id"`
	Kind           string       `json:"kind"`
	UnitID         *int64       `json:"unit_id,omitempty"`
	UnitName       string       `json:"unit_name,omitempty"`
	UnitContent    string       `json:"unit_content,omitempty"`
	PrerequisiteID *int64       `json:"prerequisite_id,omitempty"`
	Recognition    *recognition `json:"recognition,omitempty"`
}

type recognition struct {
	SourceUnitIDs []int64 `json:"source_unit_ids"`
	TargetUnitIDs []int64 `json:"target_unit_ids"`
}

type rebasePlan struct {
	Status              string           `json:"status"`
	AcceptedProposalIDs []int64          `json:"accepted_proposal_ids"`
	Conflicts           []rebaseConflict `json:"conflicts"`
}

type rebaseConflict struct {
	ChangeID            int64   `json:"change_id"`
	Kind                string  `json:"kind"`
	UnitID              *int64  `json:"unit_id,omitempty"`
	AcceptedProposalIDs []int64 `json:"accepted_proposal_ids"`
}

func newUnitSummary(model curriculumgraph.Unit) unitSummary {
	return unitSummary{Match: model.Match, Similarity: model.Similarity, ID: model.ID, Name: model.Name, Retired: model.Retired}
}

func curriculumRepresentation(graph *curriculumgraph.CurriculumGraph, proposalID *int64) curriculumDetail {
	result := curriculumDetail{ProposalID: proposalID, Units: []unit{}, Dependencies: []dependency{}}
	indexes := make(map[int64]int, len(graph.Units))
	for _, model := range graph.Units {
		indexes[model.ID] = len(result.Units)
		item := unit{
			unitSummary: newUnitSummary(model), Content: model.Content,
			PrerequisiteIDs: []int64{}, DependentIDs: []int64{},
		}
		if !model.CreatedAt.IsZero() {
			item.CreatedAt = model.CreatedAt.UTC().Format(time.RFC3339)
		}
		if !model.UpdatedAt.IsZero() {
			item.UpdatedAt = model.UpdatedAt.UTC().Format(time.RFC3339)
		}
		result.Units = append(result.Units, item)
	}
	for _, model := range graph.Dependencies {
		result.Dependencies = append(result.Dependencies, dependency{
			UnitID: model.UnitID, PrerequisiteID: model.PrerequisiteID,
		})
		if index, ok := indexes[model.UnitID]; ok {
			result.Units[index].PrerequisiteIDs = append(result.Units[index].PrerequisiteIDs, model.PrerequisiteID)
		}
		if index, ok := indexes[model.PrerequisiteID]; ok {
			result.Units[index].DependentIDs = append(result.Units[index].DependentIDs, model.UnitID)
		}
	}
	return result
}

func newLearningPath(model learning.LearningPath) learningPath {
	result := learningPath{Manual: model.Manual, Semantic: model.Semantic,
		ID: model.ID, Name: model.Name, TargetUnits: make([]unitSummary, 0, len(model.Units)),
		CreatedAt: model.CreatedAt.UTC().Format(time.RFC3339), UpdatedAt: model.UpdatedAt.UTC().Format(time.RFC3339),
		Revision: model.Revision, Collaborative: model.Collaborative, CanEdit: model.CanEdit, Following: model.Following,
	}
	for _, target := range model.Units {
		item := newUnitSummary(target)
		item.Weight = model.TargetWeight(target.ID)
		result.TargetUnits = append(result.TargetUnits, item)
	}
	return result
}

func newProposal(model curriculum.CurriculumProposal, includeChanges bool) proposal {
	result := proposal{
		ID: model.ID, Title: model.Title, Rationale: model.Rationale, Status: model.Status,
		BaseProposalID: model.BaseProposalID, AuthorIDs: append([]int64{}, model.AuthorIDs...),
		AuthorName: model.AuthorName, ChangeCount: model.ChangeCount,
		CreatedAt: model.CreatedAt.UTC().Format(time.RFC3339),
	}
	if model.AcceptedAt != nil {
		formatted := model.AcceptedAt.UTC().Format(time.RFC3339)
		result.AcceptedAt = &formatted
	}
	if model.SubmittedAt != nil {
		formatted := model.SubmittedAt.UTC().Format(time.RFC3339)
		result.SubmittedAt = &formatted
	}
	if model.DecidedAt != nil {
		formatted := model.DecidedAt.UTC().Format(time.RFC3339)
		result.DecidedAt = &formatted
	}
	if !includeChanges {
		return result
	}
	result.Changes = make([]proposalChange, 0, len(model.Changes))
	result.ChangeCount = len(model.Changes)
	for _, change := range model.Changes {
		item := proposalChange{
			ID: change.ID, Kind: change.Kind, UnitName: change.UnitName,
			UnitContent: change.UnitContent, PrerequisiteID: change.PrerequisiteID,
		}
		if change.UnitID > 0 {
			id := change.UnitID
			item.UnitID = &id
		}
		if change.Recognition != nil {
			item.Recognition = &recognition{SourceUnitIDs: []int64{}, TargetUnitIDs: []int64{}}
			for _, source := range change.Recognition.Sources {
				item.Recognition.SourceUnitIDs = append(item.Recognition.SourceUnitIDs, source.ID)
			}
			for _, target := range change.Recognition.Targets {
				item.Recognition.TargetUnitIDs = append(item.Recognition.TargetUnitIDs, target.ID)
			}
		}
		result.Changes = append(result.Changes, item)
	}
	return result
}
