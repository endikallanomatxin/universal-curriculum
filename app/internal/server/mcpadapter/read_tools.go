package mcpadapter

import (
	"context"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	"universal-curriculum/internal/server/guidance"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type emptyInput struct{}

type searchUnitsInput struct {
	Query  string `json:"query,omitempty" jsonschema:"Search published text and optionally semantic neighbors via the configured embedding service. Omit to browse."`
	Limit  int    `json:"limit,omitempty" jsonschema:"Maximum results from 1 to 100; defaults to 25."`
	Offset int    `json:"offset,omitempty" jsonschema:"Zero-based result offset."`
}

type searchUnitsOutput struct {
	Semantic bool          `json:"semantic_search"`
	Units    []unitSummary `json:"units"`
	Total    int           `json:"total"`
	Offset   int           `json:"offset"`
	HasMore  bool          `json:"has_more"`
}

type getUnitInput struct {
	UnitID int64 `json:"unit_id" jsonschema:"Stable published curriculum unit ID."`
}

type authoringGuidanceDocument struct {
	URI     string `json:"uri"`
	Content string `json:"content"`
}

type authoringGuidance struct {
	Documents []authoringGuidanceDocument `json:"documents"`
}

func (application *adapter) addReadTools(server *mcp.Server) {
	addTool(server, "get_authoring_guidance", "Get curriculum authoring guidance",
		"Returns the canonical curriculum-unit, dependency, and writing guidance. Call before designing or modifying curriculum.",
		readOnly("Get curriculum authoring guidance"), application.getAuthoringGuidance)
	addTool(server, "get_curriculum", "Get published curriculum",
		"Returns compact unit summaries and the complete prerequisite graph. Use get_unit for content and prefer search_units when looking for a topic.",
		readOnly("Get published curriculum"), application.getCurriculum)
	addTool(server, "search_units", "Search curriculum units",
		"Searches published unit names and content. After loading get_authoring_guidance, use this to find existing and overlapping knowledge before proposing a unit.",
		readOnly("Search curriculum units"), application.searchUnits)
	addTool(server, "get_unit", "Get curriculum unit",
		"Returns one published unit with content, prerequisite IDs and dependent IDs. Inspect relevant search results to understand their scope and graph relationships.",
		readOnly("Get curriculum unit"), application.getUnit)
}

func (application *adapter) getAuthoringGuidance(
	_ context.Context, _ *mcp.CallToolRequest, _ emptyInput,
) (*mcp.CallToolResult, toolOutput[authoringGuidance], error) {
	pages := guidance.AuthoringPages()
	documents := make([]authoringGuidanceDocument, 0, len(pages))
	for _, page := range pages {
		documents = append(documents, authoringGuidanceDocument{
			URI: "curriculum://documentation/" + page.Slug, Content: page.Content,
		})
	}
	return ok(authoringGuidance{Documents: documents})
}

func (application *adapter) getCurriculum(
	_ context.Context, _ *mcp.CallToolRequest, _ emptyInput,
) (*mcp.CallToolResult, toolOutput[curriculumOverview], error) {
	graph, proposalID, err := curriculumgraph.GetCurriculumSnapshot(application.database)
	if err != nil {
		return internalFailure[curriculumOverview]("get curriculum", err)
	}
	return ok(curriculumOverviewRepresentation(graph, proposalID))
}

func (application *adapter) searchUnits(
	ctx context.Context, _ *mcp.CallToolRequest, input searchUnitsInput,
) (*mcp.CallToolResult, toolOutput[searchUnitsOutput], error) {
	if input.Limit == 0 {
		input.Limit = 25
	}
	result, err := curriculumgraph.SearchPublished(ctx, application.database, application.embedder, input.Query, input.Limit, input.Offset)
	if err != nil {
		return internalFailure[searchUnitsOutput]("search units", err)
	}
	items := make([]unitSummary, 0, len(result.Units))
	for _, model := range result.Units {
		items = append(items, newUnitSummary(model))
	}
	return ok(searchUnitsOutput{
		Semantic: result.Semantic, Units: items, Total: result.Total, Offset: input.Offset,
		HasMore: input.Offset+len(items) < result.Total,
	})
}

func (application *adapter) getUnit(
	_ context.Context, _ *mcp.CallToolRequest, input getUnitInput,
) (*mcp.CallToolResult, toolOutput[unit], error) {
	model, err := curriculumgraph.GetUnit(application.database, input.UnitID)
	if err != nil {
		return internalFailure[unit]("get unit", err)
	}
	if model == nil {
		return failed[unit]("unit_not_found", "The published curriculum unit was not found.", nil)
	}
	dependencies, err := curriculumgraph.GetUnitDependencies(application.database, input.UnitID)
	if err != nil {
		return internalFailure[unit]("get unit relationships", err)
	}
	return ok(unitRepresentation(*model, dependencies))
}

type duplicateUnitsInput struct {
	Limit  int `json:"limit,omitempty" jsonschema:"Maximum pairs from 1 to 100; defaults to 25."`
	Offset int `json:"offset,omitempty" jsonschema:"Zero-based pair offset."`
}

type duplicateUnitPair struct {
	First      unitSummary `json:"first"`
	Second     unitSummary `json:"second"`
	SameTitle  bool        `json:"same_title"`
	Similarity float64     `json:"similarity,omitempty" jsonschema:"Cosine similarity for pairs meeting the semantic threshold."`
}

type duplicateUnitsOutput struct {
	Pairs     []duplicateUnitPair `json:"pairs"`
	Published int                 `json:"published_units"`
	Indexed   int                 `json:"indexed_units"`
	Total     int                 `json:"total"`
	Offset    int                 `json:"offset"`
	HasMore   bool                `json:"has_more"`
}

func (application *adapter) findDuplicateUnits(ctx context.Context, request *mcp.CallToolRequest, input duplicateUnitsInput) (*mcp.CallToolResult, toolOutput[duplicateUnitsOutput], error) {
	if result, output, err, user := requireContributor[duplicateUnitsOutput](request); user == nil {
		return result, output, err
	}
	if input.Limit == 0 {
		input.Limit = 25
	}
	review, err := curriculumgraph.PublishedDuplicates(ctx, application.database, application.embedder, input.Limit, input.Offset)
	if err != nil {
		return internalFailure[duplicateUnitsOutput]("find duplicate units", err)
	}
	out := duplicateUnitsOutput{
		Pairs:     make([]duplicateUnitPair, 0, len(review.Pairs)),
		Published: review.Published, Indexed: review.Indexed, Total: review.Total,
		Offset: input.Offset, HasMore: input.Offset+len(review.Pairs) < review.Total,
	}
	for _, pair := range review.Pairs {
		out.Pairs = append(out.Pairs, duplicateUnitPair{
			First: newUnitSummary(pair.First), Second: newUnitSummary(pair.Second),
			SameTitle: pair.SameTitle, Similarity: pair.Similarity,
		})
	}
	return ok(out)
}
