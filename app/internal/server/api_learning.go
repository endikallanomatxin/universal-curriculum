package server

import (
	"errors"
	"log"
	"net/http"
	"time"
	"universal-curriculum/internal/domain/curriculum"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	learning "universal-curriculum/internal/domain/curriculum/learning"
)

type apiLearningPath struct {
	Manual   []learning.WeightedTarget `json:"manual_targets,omitempty"`
	Semantic []learning.SemanticGoal   `json:"semantic_goals,omitempty"`

	ID            int64            `json:"id"`
	Name          string           `json:"name"`
	TargetUnits   []apiUnitSummary `json:"target_units"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
	Revision      int64            `json:"revision"`
	Collaborative bool             `json:"collaborative"`
	CanEdit       bool             `json:"can_edit"`
	Following     bool             `json:"following"`
}

type apiLearningPathInput struct {
	Name          string  `json:"name"`
	TargetUnitIDs []int64 `json:"target_unit_ids,omitempty"`
	Revision      *int64  `json:"revision,omitempty"`
	Manual        []struct {
		UnitID int64    `json:"unit_id"`
		Weight *float64 `json:"weight"`
	} `json:"manual_targets,omitempty"`
	Semantic []struct {
		Description string   `json:"description"`
		Threshold   *float64 `json:"threshold"`
		Saturation  *float64 `json:"saturation,omitempty"`
		Gain        *float64 `json:"gain"`
	} `json:"semantic_goals,omitempty"`
}

// Zero is meaningful for each numeric control. Reject missing fields before
// constructing a replacement definition.
func (input apiLearningPathInput) goals() (learning.Goals, error) {
	var result learning.Goals
	if input.TargetUnitIDs != nil || len(input.Manual)+len(input.Semantic) == 0 {
		if err := validateAPIIDs(input.TargetUnitIDs, "target_unit_ids"); err != nil {
			return result, err
		}
	}
	for _, manual := range input.Manual {
		if manual.Weight == nil {
			return result, errors.New("manual targets require a weight")
		}
		result.Manual = append(result.Manual, learning.WeightedTarget{UnitID: manual.UnitID, Weight: *manual.Weight})
	}
	for _, semantic := range input.Semantic {
		if semantic.Threshold == nil || semantic.Gain == nil {
			return result, errors.New("semantic goals require threshold and gain")
		}
		result.Semantic = append(result.Semantic, learning.SemanticGoal{Description: semantic.Description, Threshold: *semantic.Threshold, Saturation: semantic.Saturation, Gain: *semantic.Gain})
	}
	return result, nil
}

type apiProgress struct {
	UnitID     int64 `json:"unit_id"`
	Direct     bool  `json:"direct"`
	Recognized bool  `json:"recognized"`
	Completed  bool  `json:"completed"`
}

type apiRecommendation struct {
	LearningPathID   int64                `json:"learning_path_id"`
	LearningPathName string               `json:"learning_path_name"`
	Units            []apiRecommendedUnit `json:"units"`
}

type apiRecommendedUnit struct {
	apiUnitSummary
	Reason string `json:"reason"`
}

func (server *Server) apiListLearningPaths(writer http.ResponseWriter, request *http.Request) {
	if err := validateAPIQuery(request); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_query", err.Error(), nil)
		return
	}
	user := apiUser(request)
	paths, err := learning.ListLearningPaths(server.Database, user.ID)
	if err != nil {
		log.Printf("API list learning paths: %v", err)
		writeAPIInternalError(writer)
		return
	}
	resources := make([]apiLearningPath, 0, len(paths))
	for _, path := range paths {
		resources = append(resources, newAPILearningPath(path))
	}
	writeAPIJSON(writer, http.StatusOK, struct {
		LearningPaths []apiLearningPath `json:"learning_paths"`
	}{resources})
}

func (server *Server) apiCreateLearningPath(writer http.ResponseWriter, request *http.Request) {
	if err := validateAPIQuery(request); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_query", err.Error(), nil)
		return
	}
	var input apiLearningPathInput
	if err := decodeAPIJSON(writer, request, &input); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_json", err.Error(), nil)
		return
	}
	goals, err := input.goals()
	if err != nil {
		writeAPIError(writer, http.StatusBadRequest, "validation_failed", err.Error(), nil)
		return
	}
	user := apiUser(request)
	path, err := learning.CreatePathWithGoals(server.Database, user.ID, input.Name, input.TargetUnitIDs, goals)
	if err != nil {
		server.writeAPILearningPathError(writer, err)
		return
	}
	path, err = learning.GetLearningPath(server.Database, user.ID, path.ID)
	if err != nil {
		log.Printf("API reload created learning path: %v", err)
		writeAPIInternalError(writer)
		return
	}
	writeAPIJSON(writer, http.StatusCreated, newAPILearningPath(*path))
}

func (server *Server) apiGetLearningPath(writer http.ResponseWriter, request *http.Request) {
	if err := validateAPIQuery(request); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_query", err.Error(), nil)
		return
	}
	pathID, ok := apiLearningPathID(writer, request)
	if !ok {
		return
	}
	path, err := learning.GetLearningPath(server.Database, apiUser(request).ID, pathID)
	if err != nil {
		log.Printf("API get learning path: %v", err)
		writeAPIInternalError(writer)
		return
	}
	if path == nil {
		writeAPIError(writer, http.StatusNotFound, "learning_path_not_found", "The learning path was not found.", nil)
		return
	}
	writeAPIJSON(writer, http.StatusOK, newAPILearningPath(*path))
}

func (server *Server) apiUpdateLearningPath(writer http.ResponseWriter, request *http.Request) {
	if err := validateAPIQuery(request); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_query", err.Error(), nil)
		return
	}
	pathID, ok := apiLearningPathID(writer, request)
	if !ok {
		return
	}
	var input apiLearningPathInput
	if err := decodeAPIJSON(writer, request, &input); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_json", err.Error(), nil)
		return
	}
	goals, err := input.goals()
	if err != nil {
		writeAPIError(writer, http.StatusBadRequest, "validation_failed", err.Error(), nil)
		return
	}
	user := apiUser(request)
	var revisions []int64
	if input.Revision != nil {
		if *input.Revision <= 0 {
			writeAPIError(writer, http.StatusBadRequest, "validation_failed", "The revision must be positive.", nil)
			return
		}
		revisions = append(revisions, *input.Revision)
	}
	if err := learning.UpdatePathWithGoals(server.Database, user.ID, pathID, input.Name, input.TargetUnitIDs, goals, revisions...); err != nil {
		server.writeAPILearningPathError(writer, err)
		return
	}
	path, err := learning.GetLearningPath(server.Database, user.ID, pathID)
	if err != nil {
		log.Printf("API reload updated learning path: %v", err)
		writeAPIInternalError(writer)
		return
	}
	if path == nil {
		server.writeAPILearningPathError(writer, learning.ErrLearningPathNotFound)
		return
	}
	writeAPIJSON(writer, http.StatusOK, newAPILearningPath(*path))
}

func (server *Server) apiDeleteLearningPath(writer http.ResponseWriter, request *http.Request) {
	if err := validateAPIQuery(request); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_query", err.Error(), nil)
		return
	}
	pathID, ok := apiLearningPathID(writer, request)
	if !ok {
		return
	}
	deleted, err := learning.DeleteLearningPath(server.Database, apiUser(request).ID, pathID)
	if err != nil {
		log.Printf("API delete learning path: %v", err)
		writeAPIInternalError(writer)
		return
	}
	if !deleted {
		writeAPIError(writer, http.StatusNotFound, "learning_path_not_found", "The learning path was not found.", nil)
		return
	}
	writeAPIJSON(writer, http.StatusNoContent, nil)
}

func (server *Server) apiListRecommendations(writer http.ResponseWriter, request *http.Request) {
	if err := validateAPIQuery(request); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_query", err.Error(), nil)
		return
	}
	user := apiUser(request)
	recommendationModels, err := learning.LearningRecommendations(server.Database, user.ID)
	if err != nil {
		log.Printf("API load learning recommendations: %v", err)
		writeAPIInternalError(writer)
		return
	}
	recommendations := make([]apiRecommendation, 0, len(recommendationModels))
	for _, model := range recommendationModels {
		recommendation := apiRecommendation{
			LearningPathID: model.LearningPathID, LearningPathName: model.LearningPathName,
			Units: make([]apiRecommendedUnit, 0, len(model.Units)),
		}
		for _, unit := range model.Units {
			recommendation.Units = append(recommendation.Units, apiRecommendedUnit{
				apiUnitSummary: apiUnitSummary{ID: unit.ID, Name: unit.Name, Retired: unit.Retired},
				Reason:         unit.Reason,
			})
		}
		recommendations = append(recommendations, recommendation)
	}
	writeAPIJSON(writer, http.StatusOK, struct {
		Recommendations []apiRecommendation `json:"recommendations"`
	}{recommendations})
}

func (server *Server) apiGetProgress(writer http.ResponseWriter, request *http.Request) {
	if err := validateAPIQuery(request); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_query", err.Error(), nil)
		return
	}
	statuses, err := learning.UnitCompletionStatuses(server.Database, apiUser(request).ID)
	if err != nil {
		log.Printf("API get progress: %v", err)
		writeAPIInternalError(writer)
		return
	}
	progress := make([]apiProgress, 0, len(statuses))
	for unitID, status := range statuses {
		progress = append(progress, newAPIProgress(unitID, status))
	}
	sortAPIProgress(progress)
	writeAPIJSON(writer, http.StatusOK, struct {
		Progress []apiProgress `json:"progress"`
	}{progress})
}

func (server *Server) apiSetProgress(writer http.ResponseWriter, request *http.Request) {
	if err := validateAPIQuery(request); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_query", err.Error(), nil)
		return
	}
	unitID, err := apiPathID(request, "unitId")
	if err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_id", "unitId must be a positive integer.", nil)
		return
	}
	var input struct {
		Completed *bool `json:"completed"`
	}
	if err := decodeAPIJSON(writer, request, &input); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_json", err.Error(), nil)
		return
	}
	if input.Completed == nil {
		writeAPIError(writer, http.StatusBadRequest, "validation_failed", "completed is required", map[string]string{"completed": "is required"})
		return
	}
	user := apiUser(request)
	status, err := learning.SetUnitProgress(server.Database, user.ID, unitID, *input.Completed)
	if errors.Is(err, curriculumgraph.ErrUnitNotFound) {
		writeAPIError(writer, http.StatusNotFound, "unit_not_found", "The curriculum unit was not found.", nil)
		return
	}
	if err != nil {
		log.Printf("API set progress: %v", err)
		writeAPIInternalError(writer)
		return
	}
	writeAPIJSON(writer, http.StatusOK, newAPIProgress(unitID, status))
}

func newAPILearningPath(path learning.LearningPath) apiLearningPath {
	resource := apiLearningPath{Manual: path.Manual, Semantic: path.Semantic,
		ID: path.ID, Name: path.Name, TargetUnits: make([]apiUnitSummary, 0, len(path.Units)),
		CreatedAt: path.CreatedAt, UpdatedAt: path.UpdatedAt,
		Revision: path.Revision, Collaborative: path.Collaborative, CanEdit: path.CanEdit, Following: path.Following,
	}
	for _, unit := range path.Units {
		resource.TargetUnits = append(resource.TargetUnits, apiUnitSummary{Weight: path.TargetWeight(unit.ID),
			ID: unit.ID, Name: unit.Name, Retired: unit.Retired,
		})
	}
	return resource
}

func newAPIProgress(unitID int64, status learning.UnitCompletionStatus) apiProgress {
	return apiProgress{
		UnitID: unitID, Direct: status.Direct, Recognized: status.Recognized,
		Completed: status.Completed(),
	}
}

func apiLearningPathID(writer http.ResponseWriter, request *http.Request) (int64, bool) {
	pathID, err := apiPathID(request, "pathId")
	if err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_id", "pathId must be a positive integer.", nil)
		return 0, false
	}
	return pathID, true
}

func validateAPIIDs(ids []int64, field string) error {
	if len(ids) == 0 {
		return errors.New(field + " must contain at least one unit ID")
	}
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return errors.New(field + " must contain only positive integers")
		}
		if seen[id] {
			return errors.New(field + " must not contain duplicate IDs")
		}
		seen[id] = true
	}
	return nil
}

func sortAPIProgress(progress []apiProgress) {
	for index := 1; index < len(progress); index++ {
		for current := index; current > 0 && progress[current].UnitID < progress[current-1].UnitID; current-- {
			progress[current], progress[current-1] = progress[current-1], progress[current]
		}
	}
}

func (server *Server) writeAPILearningPathError(writer http.ResponseWriter, err error) {
	if errors.Is(err, learning.ErrInvalidGoals) {
		writeAPIError(writer, http.StatusBadRequest, "validation_failed", err.Error(), nil)
		return
	}
	switch curriculum.ClassifyDomainError(err) {
	case curriculum.DomainErrorLearningPathConflict:
		writeAPIError(writer, http.StatusConflict, "learning_path_conflict", "Reload the path and supply its current revision before saving.", nil)
	case curriculum.DomainErrorLearningPathNotFound:
		writeAPIError(writer, http.StatusNotFound, "learning_path_not_found", "The learning path was not found.", nil)
	case curriculum.DomainErrorLearningPathNameRequired:
		writeAPIError(writer, http.StatusBadRequest, "validation_failed", "The request is invalid.", map[string]string{"name": "is required"})
	case curriculum.DomainErrorLearningPathNameTooLong:
		writeAPIError(writer, http.StatusBadRequest, "validation_failed", "The request is invalid.", map[string]string{"name": "must not exceed 200 characters"})
	case curriculum.DomainErrorLearningPathUnitsRequired:
		writeAPIError(writer, http.StatusBadRequest, "validation_failed", "The request is invalid.", map[string]string{"target_unit_ids": "must contain at least one current unit"})
	case curriculum.DomainErrorUnitNotFound:
		writeAPIError(writer, http.StatusBadRequest, "validation_failed", "The request is invalid.", map[string]string{"target_unit_ids": "contains a unit that does not exist"})
	default:
		log.Printf("API save learning path: %v", err)
		writeAPIInternalError(writer)
	}
}
