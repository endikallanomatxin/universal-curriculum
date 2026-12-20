package server

import (
	"log"
	"net/http"
	"strings"
	"time"
	"universal-curriculum/internal/domain/curriculum"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
)

type apiUnitSummary struct {
	Weight     float64  `json:"weight,omitempty"`
	Match      string   `json:"match,omitempty"`
	Similarity *float64 `json:"similarity,omitempty"`
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	Retired    bool     `json:"retired"`
}

type apiUnit struct {
	apiUnitSummary
	Content         string    `json:"content"`
	PrerequisiteIDs []int64   `json:"prerequisite_ids"`
	DependentIDs    []int64   `json:"dependent_ids"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type apiDependency struct {
	UnitID         int64 `json:"unit_id"`
	PrerequisiteID int64 `json:"prerequisite_id"`
}

func (server *Server) apiGetCurriculum(writer http.ResponseWriter, request *http.Request) {
	if err := validateAPIQuery(request); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_query", err.Error(), nil)
		return
	}
	graph, proposalID, err := curriculumgraph.GetCurriculumSnapshot(server.Database)
	if err != nil {
		log.Printf("API get curriculum: %v", err)
		writeAPIInternalError(writer)
		return
	}
	units, dependencies := apiCurriculumOverviewResources(graph)
	writeAPIJSON(writer, http.StatusOK, struct {
		ProposalID   *int64           `json:"proposal_id"`
		Units        []apiUnitSummary `json:"units"`
		Dependencies []apiDependency  `json:"dependencies"`
	}{proposalID, units, dependencies})
}

func (server *Server) apiListUnits(writer http.ResponseWriter, request *http.Request) {
	if err := validateAPIQuery(request, "query", "limit", "offset"); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_query", err.Error(), nil)
		return
	}
	limit, offset, err := apiPagination(request)
	if err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_query", err.Error(), nil)
		return
	}
	query := strings.TrimSpace(request.URL.Query().Get("query"))
	if len([]rune(query)) > 200 {
		writeAPIError(writer, http.StatusBadRequest, "invalid_query", "query must not exceed 200 characters", nil)
		return
	}
	result, err := curriculumgraph.SearchPublished(request.Context(), server.Database, server.Config.Embedder, query, limit, offset)
	if err != nil {
		log.Printf("API list units: %v", err)
		writeAPIInternalError(writer)
		return
	}
	pageUnits := make([]apiUnitSummary, 0, len(result.Units))
	for _, unit := range result.Units {
		pageUnits = append(pageUnits, apiUnitSummary{ID: unit.ID, Name: unit.Name, Retired: unit.Retired, Match: unit.Match, Similarity: unit.Similarity})
	}
	writeAPIJSON(writer, http.StatusOK, struct {
		Semantic bool             `json:"semantic_search"`
		Units    []apiUnitSummary `json:"units"`
		Page     apiPage          `json:"page"`
	}{result.Semantic, pageUnits, apiPageFor(limit, offset, len(pageUnits), result.Total)})
}

func (server *Server) apiGetUnit(writer http.ResponseWriter, request *http.Request) {
	if err := validateAPIQuery(request); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_query", err.Error(), nil)
		return
	}
	unitID, err := apiPathID(request, "unitId")
	if err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_id", "unitId must be a positive integer.", nil)
		return
	}
	unit, err := curriculumgraph.GetUnit(server.Database, unitID)
	if err != nil {
		log.Printf("API get unit: %v", err)
		writeAPIInternalError(writer)
		return
	}
	if unit == nil {
		writeAPIError(writer, http.StatusNotFound, "unit_not_found", "The curriculum unit was not found.", nil)
		return
	}
	dependencies, err := curriculumgraph.GetUnitDependencies(server.Database, unitID)
	if err != nil {
		log.Printf("API get unit relationships: %v", err)
		writeAPIInternalError(writer)
		return
	}
	writeAPIJSON(writer, http.StatusOK, apiUnitResource(*unit, dependencies))
}

func (server *Server) apiListAcceptedProposals(writer http.ResponseWriter, request *http.Request) {
	if err := validateAPIQuery(request, "limit", "offset"); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_query", err.Error(), nil)
		return
	}
	limit, offset, err := apiPagination(request)
	if err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_query", err.Error(), nil)
		return
	}
	proposals, total, err := curriculum.ListAcceptedCurriculumProposals(server.Database, limit, offset)
	if err != nil {
		log.Printf("API list accepted proposals: %v", err)
		writeAPIInternalError(writer)
		return
	}
	resources := make([]apiProposal, 0, len(proposals))
	for _, proposal := range proposals {
		resources = append(resources, newAPIProposal(proposal, false))
	}
	writeAPIJSON(writer, http.StatusOK, struct {
		Proposals []apiProposal `json:"proposals"`
		Page      apiPage       `json:"page"`
	}{resources, apiPageFor(limit, offset, len(resources), total)})
}

func (server *Server) apiGetAcceptedProposal(writer http.ResponseWriter, request *http.Request) {
	if err := validateAPIQuery(request); err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_query", err.Error(), nil)
		return
	}
	proposalID, err := apiPathID(request, "proposalId")
	if err != nil {
		writeAPIError(writer, http.StatusBadRequest, "invalid_id", "proposalId must be a positive integer.", nil)
		return
	}
	proposal, err := curriculum.GetCurriculumProposal(server.Database, proposalID)
	if err != nil {
		log.Printf("API get accepted proposal: %v", err)
		writeAPIInternalError(writer)
		return
	}
	if proposal == nil || proposal.Status != "accepted" {
		writeAPIError(writer, http.StatusNotFound, "proposal_not_found", "The accepted proposal was not found.", nil)
		return
	}
	writeAPIJSON(writer, http.StatusOK, newAPIProposal(*proposal, true))
}

func apiCurriculumOverviewResources(graph *curriculumgraph.CurriculumGraph) ([]apiUnitSummary, []apiDependency) {
	units := make([]apiUnitSummary, 0, len(graph.Units))
	for _, unit := range graph.Units {
		units = append(units, apiUnitSummary{ID: unit.ID, Name: unit.Name, Retired: unit.Retired})
	}
	dependencies := make([]apiDependency, 0, len(graph.Dependencies))
	for _, dependency := range graph.Dependencies {
		dependencies = append(dependencies, apiDependency{
			UnitID: dependency.UnitID, PrerequisiteID: dependency.PrerequisiteID,
		})
	}
	return units, dependencies
}

func apiUnitResource(unit curriculumgraph.Unit, dependencies []curriculumgraph.UnitDependency) apiUnit {
	result := apiUnit{
		apiUnitSummary: apiUnitSummary{ID: unit.ID, Name: unit.Name, Retired: unit.Retired},
		Content:        unit.Content, PrerequisiteIDs: []int64{}, DependentIDs: []int64{},
		CreatedAt: unit.CreatedAt, UpdatedAt: unit.UpdatedAt,
	}
	for _, relationship := range dependencies {
		if relationship.UnitID == unit.ID {
			result.PrerequisiteIDs = append(result.PrerequisiteIDs, relationship.PrerequisiteID)
		}
		if relationship.PrerequisiteID == unit.ID {
			result.DependentIDs = append(result.DependentIDs, relationship.UnitID)
		}
	}
	return result
}
