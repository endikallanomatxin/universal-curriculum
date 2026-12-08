package learning

import (
	"database/sql"

	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
)

// LearningRecommendations applies the platform's curriculum and recorded
// progress rules for every learning path owned by the user.
func LearningRecommendations(database *sql.DB, userID int64) ([]LearningRecommendation, error) {
	paths, err := ListLearningPaths(database, userID)
	if err != nil {
		return nil, err
	}
	graph, err := curriculumgraph.GetCurriculumGraph(database)
	if err != nil {
		return nil, err
	}
	completed, err := CompletedUnitIDs(database, userID)
	if err != nil {
		return nil, err
	}
	recommendations := make([]LearningRecommendation, 0, len(paths))
	for _, path := range paths {
		targetIDs := make([]int64, 0, len(path.Units))
		targets := make(map[int64]bool, len(path.Units))
		for _, unit := range path.Units {
			targets[unit.ID] = true
			targetIDs = append(targetIDs, unit.ID)
		}
		available, pending := PrioritizedLearningPathUnits(CurriculumPathSubgraph(graph, targetIDs), targets, completed)
		if pending == 0 || len(available) == 0 {
			continue
		}
		recommendation := LearningRecommendation{
			LearningPathID: path.ID, LearningPathName: path.Name,
			Units: make([]RecommendedUnit, 0, len(available)),
		}
		for _, unit := range available {
			recommendation.Units = append(recommendation.Units, RecommendedUnit{
				Unit: unit.Unit, Reason: unit.Reason(),
			})
		}
		recommendations = append(recommendations, recommendation)
	}
	return recommendations, nil
}

// SetUnitProgress records or removes a direct completion and returns the
// resulting authoritative status, including recognition-derived completion.
func SetUnitProgress(
	database *sql.DB, userID, unitID int64, completed bool,
) (UnitCompletionStatus, error) {
	// Completing validates the published unit inside the locked mutation.
	// The browser/API pending operation keeps its existing current-unit scope;
	// persistence can still remove historical evidence during recovery workflows.
	if !completed {
		unit, err := curriculumgraph.GetUnit(database, unitID)
		if err != nil {
			return UnitCompletionStatus{}, err
		}
		if unit == nil {
			return UnitCompletionStatus{}, curriculumgraph.ErrUnitNotFound
		}
	}
	if err := SetUnitCompleted(database, userID, unitID, completed); err != nil {
		return UnitCompletionStatus{}, err
	}
	statuses, err := UnitCompletionStatuses(database, userID)
	if err != nil {
		return UnitCompletionStatus{}, err
	}
	return statuses[unitID], nil
}
