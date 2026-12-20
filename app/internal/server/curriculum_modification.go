package server

import (
	"errors"
	"log"
	"math"
	"net/http"
	"strconv"
	"time"

	"universal-curriculum/internal/domain/curriculum"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	learning "universal-curriculum/internal/domain/curriculum/learning"
	"universal-curriculum/internal/platform/identity"
	"universal-curriculum/internal/server/graphview"
)

const (
	curriculumProposalHistoryPageSize = 10
	curriculumProposalListPageSize    = 25
	curriculumUnitSearchLimit         = 20
)

var errInvalidProposalListLimit = errors.New("invalid proposal list limit")

func (server *Server) curriculumModification(writer http.ResponseWriter, request *http.Request) {
	server.renderCurriculumModification(writer, request, http.StatusOK, "")
}

func (server *Server) curriculumModificationUnitSearch(writer http.ResponseWriter, request *http.Request) {
	userID, _ := SessionUserID(request)
	proposalID, err := parsePositiveID(request.URL.Query().Get("proposal_id"))
	if err != nil {
		http.Error(writer, "Invalid curriculum proposal", http.StatusBadRequest)
		return
	}
	proposal, err := curriculum.GetEditableCurriculumProposal(server.Database, userID, proposalID)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, curriculum.ErrProposalNotFound) {
			status = http.StatusNotFound
		}
		http.Error(writer, "Unable to search curriculum units", status)
		return
	}
	scope := request.URL.Query().Get("scope")
	units, err := curriculum.SearchCurriculumProposalUnits(
		request.Context(), server.Database, proposal, scope,
		request.URL.Query().Get("q"), curriculumUnitSearchLimit,
	)
	if errors.Is(err, curriculum.ErrCurriculumUnitSearchScope) {
		http.Error(writer, "Invalid curriculum unit search scope", http.StatusBadRequest)
		return
	}
	if err != nil {
		log.Printf("search curriculum modification units: %v", err)
		http.Error(writer, "Unable to search curriculum units", http.StatusInternalServerError)
		return
	}
	if scope == curriculum.CurriculumUnitSearchDependency {
		if unitValue := request.URL.Query().Get("unit_id"); unitValue != "" {
			unitID, parseErr := parsePositiveID(unitValue)
			if parseErr != nil {
				http.Error(writer, "Invalid curriculum unit", http.StatusBadRequest)
				return
			}
			filtered := units[:0]
			for _, unit := range units {
				if unit.ID != unitID {
					filtered = append(filtered, unit)
				}
			}
			units = filtered
		}
	}
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := server.Templates.ExecuteTemplate(writer, "curriculum-modification-unit-search-results", units); err != nil {
		log.Printf("render curriculum unit search: %v", err)
	}
}

func (server *Server) renderCurriculumModification(writer http.ResponseWriter, request *http.Request, status int, message string) {
	started := time.Now()
	showProposalHistory := request.URL.Query().Get("history") == "1"
	userID, _ := SessionUserID(request)
	user, err := identity.GetUserByID(server.Database, userID)
	if err != nil || user == nil {
		log.Printf("load curriculum editor: %v", err)
		http.Error(writer, "Unable to load curriculum editor", http.StatusInternalServerError)
		return
	}
	proposalID, _ := parsePositiveID(request.URL.Query().Get("proposal"))
	if status == http.StatusOK && request.Header.Get("X-Proposal-Refresh") != "" {
		activity, err := curriculum.ReadProposalActivity(request.Context(), server.Database, userID, proposalID, user.IsAdmin)
		if err != nil {
			log.Printf("check proposal activity: %v", err)
			http.Error(writer, "Unable to check proposals", http.StatusInternalServerError)
			return
		}
		writer.Header().Set("Cache-Control", "private, no-store")
		writer.Header().Set("X-Proposal-Version", activity.Version)
		writer.Header().Set("X-Proposal-Activity", strconv.FormatInt(activity.LatestMicros, 10))
		if request.Header.Get("X-Proposal-Version") == activity.Version {
			writer.WriteHeader(http.StatusNoContent)
			return
		}
		previous, parseErr := strconv.ParseInt(request.Header.Get("X-Proposal-Activity"), 10, 64)
		target := proposalID
		if proposalID != 0 && !activity.SelectedVisible {
			target = 0
		}
		if request.Header.Get("X-Proposal-Refresh") == "list" && parseErr == nil && activity.LatestMicros > previous {
			target = activity.LatestID
		}
		if target != proposalID {
			request = request.Clone(request.Context())
			request.URL.RawQuery = ""
			if target != 0 {
				request.URL.RawQuery = "proposal=" + strconv.FormatInt(target, 10)
			}
			writer.Header().Set("X-Proposal-Location", request.URL.RequestURI())
			proposalID = target
			showProposalHistory = false
		}
	}
	snapshotStart := time.Now()
	query := request.URL.Query()
	listOnly := proposalID == 0 && query.Get("review-proposal") == "" && query.Get("unit") == "" && query.Get("content") == ""
	snapshot := &curriculum.ProposalSnapshot{Graph: &curriculumgraph.CurriculumGraph{}}
	if listOnly {
		snapshot.CurrentProposalID, err = curriculumgraph.GetCurrentCurriculumProposalID(server.Database)
	} else {
		snapshot, err = curriculum.ReadProposalSnapshot(request.Context(), server.Database, userID, user.IsAdmin, proposalID)
	}
	if err != nil {
		log.Printf("load curriculum proposal snapshot: %v", err)
		http.Error(writer, "Unable to load curriculum", http.StatusInternalServerError)
		return
	}
	progressStart := time.Now()
	var completionStatuses map[int64]learning.UnitCompletionStatus
	if !listOnly {
		completionStatuses, err = learning.UnitCompletionStatuses(server.Database, userID)
	}
	if err != nil {
		log.Printf("load curriculum completion indicators: %v", err)
		http.Error(writer, "Unable to load progress", http.StatusInternalServerError)
		return
	}
	graphStart := time.Now()
	activeProposal, rebasePlan := snapshot.Proposal, snapshot.Rebase
	proposalBaseGraph := snapshot.Graph
	if rebasePlan != nil {
		if rebasePlan.NeedsReview() {
			proposalBaseGraph, err = curriculum.CurriculumGraphAtProposal(request.Context(), server.Database, activeProposal.BaseProposalID)
			if err != nil {
				log.Printf("load proposal base curriculum: %v", err)
				http.Error(writer, "Unable to load proposal base curriculum", http.StatusInternalServerError)
				return
			}
		}
		curriculum.PopulateCurriculumProposalPreviousState(proposalBaseGraph, activeProposal)
	} else if activeProposal != nil {
		proposalBaseGraph, err = curriculum.CurriculumGraphAtProposal(request.Context(), server.Database, activeProposal.BaseProposalID)
		if err != nil {
			log.Printf("load proposal base curriculum: %v", err)
			http.Error(writer, "Unable to load curriculum proposal base", http.StatusInternalServerError)
			return
		}
		curriculum.PopulateCurriculumProposalPreviousState(proposalBaseGraph, activeProposal)
	}
	var reviewedProposal *curriculum.CurriculumProposal
	var reviewedBaseGraph, reviewedWorkingGraph *curriculumgraph.CurriculumGraph
	if reviewedValue := request.URL.Query().Get("review-proposal"); reviewedValue != "" {
		reviewedID, parseErr := parsePositiveID(reviewedValue)
		if parseErr != nil {
			http.Error(writer, "Invalid curriculum proposal", http.StatusBadRequest)
			return
		}
		if showProposalHistory {
			reviewedProposal, err = curriculum.GetCurriculumProposal(server.Database, reviewedID)
			if err != nil {
				log.Printf("load accepted curriculum proposal: %v", err)
				http.Error(writer, "Unable to load accepted curriculum proposal", http.StatusInternalServerError)
				return
			}
			if reviewedProposal != nil && reviewedProposal.Status != "accepted" {
				reviewedProposal = nil
			}
		} else {
			reviewedProposal = visibleRebaseProposal(rebasePlan, reviewedID)
		}
		if reviewedProposal == nil {
			http.Error(writer, "Accepted curriculum proposal not found", http.StatusNotFound)
			return
		}
		reviewedGraph, graphErr := curriculum.CurriculumGraphAtProposal(request.Context(), server.Database, &reviewedProposal.ID)
		if graphErr != nil {
			log.Printf("load related proposal curriculum: %v", graphErr)
			http.Error(writer, "Unable to load related curriculum proposal", http.StatusInternalServerError)
			return
		}
		applyCurriculumChangeLabels(reviewedProposal, reviewedGraph)
		if showProposalHistory {
			reviewedBaseGraph, err = curriculum.CurriculumGraphAtProposal(request.Context(), server.Database, reviewedProposal.BaseProposalID)
			if err != nil {
				log.Printf("load accepted proposal base curriculum: %v", err)
				http.Error(writer, "Unable to load accepted proposal base", http.StatusInternalServerError)
				return
			}
			reviewedWorkingGraph = reviewedGraph
		}
	}
	workingGraph := curriculumGraphWithProposal(proposalBaseGraph, activeProposal)
	graphProposal := activeProposal
	if reviewedWorkingGraph != nil {
		proposalBaseGraph = reviewedBaseGraph
		workingGraph = reviewedWorkingGraph
		graphProposal = reviewedProposal
	}
	applyCurriculumChangeLabels(graphProposal, workingGraph)
	var layout *graphview.CurriculumGraphLayout
	var focusedUnit *curriculumgraph.Unit
	if !listOnly {
		visualGraph := curriculumGraphWithRemovedDependencies(workingGraph, proposalBaseGraph, graphProposal)
		// An external edit can remove the open draft unit. Fall back to the
		// overview without turning subsequent checks into repeated 404s.
		if request.Header.Get("X-Proposal-Refresh") != "" {
			for _, key := range []string{"unit", "content"} {
				id, err := parsePositiveID(query.Get(key))
				if err == nil && visualGraph.Unit(id) == nil && proposalBaseGraph.Unit(id) == nil {
					query.Del("unit")
					query.Del("content")
					request = request.Clone(request.Context())
					request.URL.RawQuery = query.Encode()
					writer.Header().Set("X-Proposal-Location", request.URL.RequestURI())
					break
				}
			}
		}
		var focusID *int64
		if unitValue := request.URL.Query().Get("unit"); unitValue != "" {
			unitID, parseErr := parsePositiveID(unitValue)
			if parseErr != nil {
				http.Error(writer, "Invalid curriculum unit", http.StatusBadRequest)
				return
			}
			focusID = &unitID
		}
		visibleGraph, focus, boundaries, err := graphview.CurriculumProposalNeighborhood(visualGraph, graphProposal, focusID)
		if errors.Is(err, graphview.ErrCurriculumUnitNotFound) {
			http.Error(writer, "Curriculum unit not found", http.StatusNotFound)
			return
		}
		if err != nil {
			log.Printf("build curriculum modification neighborhood: %v", err)
			http.Error(writer, "Unable to navigate curriculum", http.StatusInternalServerError)
			return
		}
		layoutHints := curriculumLayoutHints(request)
		layoutHints.AnchorID = focusID
		if visualGraph == workingGraph {
			layout, err = graphview.BuildCurriculumGraphLayoutWithHints(visibleGraph, layoutHints)
		} else {
			layout, err = graphview.BuildProposalLayout(visibleGraph, workingGraph, layoutHints)
		}
		if err != nil {
			log.Printf("layout curriculum graph: %v", err)
			http.Error(writer, "Unable to lay out curriculum", http.StatusInternalServerError)
			return
		}
		focusedUnit = focus
		layout.Boundaries = boundaries
		positionIsolatedCreatedUnits(layout, graphProposal)
	}
	listsStart := time.Now()
	draftProposals, err := curriculum.ListDraftCurriculumProposalsByAuthor(server.Database, userID)
	if err != nil {
		log.Printf("load draft curriculum proposals: %v", err)
		http.Error(writer, "Unable to load draft curriculum proposals", http.StatusInternalServerError)
		return
	}
	draftViews := curriculumProposalCards(draftProposals)
	for index := range draftProposals {
		status := curriculum.ProposalRebaseOutdated
		if sameCurriculumProposalID(draftProposals[index].BaseProposalID, snapshot.CurrentProposalID) {
			status = curriculum.ProposalRebaseCurrent
		}
		if activeProposal != nil && activeProposal.ID == draftProposals[index].ID && rebasePlan != nil {
			status = rebasePlan.Status
		}
		draftViews[index].RebaseStatus = status
	}
	activeLimit, err := growingProposalLimit(request, "active-limit")
	if err != nil {
		http.Error(writer, "Invalid active proposal limit", http.StatusBadRequest)
		return
	}
	activeProposals, activeTotal, err := curriculum.ListSubmittedCurriculumProposals(server.Database, userID, activeLimit, 0)
	if err != nil {
		log.Printf("load active proposals: %v", err)
		http.Error(writer, "Unable to load active proposals", http.StatusInternalServerError)
		return
	}
	reviewedLimit, err := growingProposalLimit(request, "reviewed-limit")
	if err != nil {
		http.Error(writer, "Invalid reviewed proposal limit", http.StatusBadRequest)
		return
	}
	reviewedProposals, reviewedTotal, err := curriculum.ListProposalDecisionsByAuthor(server.Database, userID, reviewedLimit)
	if err != nil {
		log.Printf("load reviewed proposals: %v", err)
		http.Error(writer, "Unable to load reviewed proposals", http.StatusInternalServerError)
		return
	}
	historyLimit := curriculumProposalHistoryPageSize
	if value := request.URL.Query().Get("history-limit"); value != "" {
		parsed, parseErr := strconv.Atoi(value)
		if parseErr != nil || parsed < curriculumProposalHistoryPageSize {
			http.Error(writer, "Invalid proposal history limit", http.StatusBadRequest)
			return
		}
		historyLimit = parsed
	}
	var history []curriculumProposalHistoryView
	var rootDrafts []curriculumProposalCardView
	historyHasMore := false
	if showProposalHistory {
		accepted, total, listErr := curriculum.ListAcceptedCurriculumProposals(server.Database, historyLimit, 0)
		if listErr != nil {
			log.Printf("load curriculum proposal history: %v", listErr)
			http.Error(writer, "Unable to load curriculum proposal history", http.StatusInternalServerError)
			return
		}
		history, rootDrafts = curriculumProposalHistory(accepted, draftViews)
		historyHasMore = len(accepted) < total
	}
	cards := curriculumProposalCards(activeProposals)
	ownCount := 0
	expandOthers := activeLimit > curriculumProposalListPageSize
	for i := range cards {
		card := &cards[i]
		card.Selected = activeProposal != nil && activeProposal.ID == card.ID
		card.Limit = activeLimit
		if card.HasAuthor(userID) {
			ownCount++
		} else if card.Selected {
			expandOthers = true
		}
	}
	data := curriculumModificationPageData{
		userPageData: userPageData{
			User: user, CSRFToken: sessionCSRFToken(request), CurrentSection: "curriculum-modification",
		},
		Graph:                   layout,
		FocusedUnit:             focusedUnit,
		DraftProposals:          draftViews,
		Decisions:               decisionHistory(reviewedProposals, reviewedTotal, reviewedLimit, activeProposal, time.Now()),
		ActiveProposals:         cards[:ownCount],
		OtherActiveProposals:    cards[ownCount:],
		OtherActiveTotal:        activeTotal - ownCount,
		OtherActiveExpanded:     expandOthers,
		ActiveProposalMore:      len(activeProposals) < activeTotal,
		ActiveProposalNext:      activeLimit + curriculumProposalListPageSize,
		ActiveProposal:          activeProposal,
		ProposalRebase:          rebasePlan,
		RebaseTimeline:          curriculumRebaseTimeline(rebasePlan, activeProposal),
		ReviewedProposal:        reviewedProposal,
		ProposalHistory:         history,
		RootDraftProposals:      rootDrafts,
		ShowProposalHistory:     showProposalHistory,
		ProposalHistoryMore:     historyHasMore,
		ProposalHistoryLimit:    historyLimit,
		ProposalHistoryNext:     historyLimit + curriculumProposalHistoryPageSize,
		CanEditProposal:         activeProposal != nil && activeProposal.Status == "draft" && (rebasePlan == nil || !rebasePlan.NeedsReview()),
		ViewingAcceptedProposal: reviewedWorkingGraph != nil,
		Error:                   message,
	}
	if raw := query.Get("duplicates"); raw != "" && listOnly && !showProposalHistory {
		page, parseErr := strconv.Atoi(raw)
		if parseErr != nil || page < 1 || page > math.MaxInt/curriculumProposalListPageSize {
			http.Error(writer, "Invalid duplicate review page", http.StatusBadRequest)
			return
		}
		review, reviewErr := curriculumgraph.PublishedDuplicates(request.Context(), server.Database, server.Config.Embedder, curriculumProposalListPageSize, (page-1)*curriculumProposalListPageSize)
		data.Duplicates = &duplicateReviewView{DuplicateReview: review, Previous: page - 1, Failed: reviewErr != nil}
		if reviewErr != nil {
			log.Printf("review curriculum duplicates: %v", reviewErr)
		} else if page*curriculumProposalListPageSize < review.Total {
			data.Duplicates.Next = page + 1
		}
	}
	viewStart := time.Now()
	data.PublishWarning = curriculumRecognitionPublishWarning(activeProposal)
	if contentValue := request.URL.Query().Get("content"); contentValue != "" {
		contentID, parseErr := parsePositiveID(contentValue)
		if parseErr != nil {
			http.Error(writer, "Invalid curriculum unit", http.StatusBadRequest)
			return
		}
		resolved, previous, historical, resolveErr := curriculum.CurriculumProposalUnit(
			request.Context(), server.Database, graphProposal, contentID,
		)
		if resolveErr != nil {
			log.Printf("load curriculum unit content: %v", resolveErr)
			http.Error(writer, "Unable to load curriculum unit content", http.StatusInternalServerError)
			return
		}
		if resolved == nil {
			http.Error(writer, "Curriculum unit not found", http.StatusNotFound)
			return
		}
		relations := workingGraph
		if workingGraph.Unit(contentID) == nil {
			relations = proposalBaseGraph
		}
		data.ContentUnit = &curriculumUnitView{Unit: *resolved, Historical: historical}
		data.ContentUnit.Prerequisites, data.ContentUnit.Dependents = curriculumUnitRelations(relations, contentID)
		applyUnitContentDiff(data.ContentUnit, graphProposal)
		if data.ContentUnit.HasContentDiff && previous != nil {
			data.ContentUnit.PreviousContent = previous.Content
		}
	}
	graphQuery := ""
	if activeProposal != nil {
		graphQuery = "proposal=" + strconv.FormatInt(activeProposal.ID, 10)
	} else if reviewedWorkingGraph != nil {
		graphQuery = "history=1&history-limit=" + strconv.Itoa(historyLimit) +
			"&review-proposal=" + strconv.FormatInt(reviewedProposal.ID, 10)
	}
	data.GraphURL = "/curriculum-modification"
	if graphQuery != "" {
		data.GraphURL += "?" + graphQuery
	}
	unitURL := func(unitID int64) string {
		target := data.GraphURL
		if graphQuery == "" {
			target += "?"
		} else {
			target += "&"
		}
		return target + "unit=" + strconv.FormatInt(unitID, 10)
	}
	if data.ContentUnit != nil {
		data.UnitContentCloseURL = unitURL(data.ContentUnit.ID)
	}
	if !listOnly {
		navigateURL, contentURL := curriculumUnitURLs(unitURL, data.ContentUnit != nil)
		data.GraphView = newCurriculumGraphView(
			"curriculum-modification",
			"Arrows go from each prerequisite to the units that depend on it. Select a unit to navigate, or use its document action to open the content.",
			layout,
			focusedUnit,
			nil,
			completionStatuses,
			true,
			navigateURL,
			contentURL,
		)
		applyProposalGraphStates(&data.GraphView, graphProposal)
		data.GraphSearch = newUnitNavigationSearchView(
			"curriculum-graph-search-results",
			"Find a unit in the curriculum",
			workingGraph.Units,
			navigateURL,
		)
	}
	renderStart := time.Now()
	server.renderStatus(writer, status, "curriculum-modification.html", data)
	if elapsed := time.Since(started); elapsed >= 500*time.Millisecond {
		log.Printf("slow curriculum editor total=%v user=%v snapshot=%v progress=%v graph=%v lists=%v view=%v render=%v units=%d dependencies=%d",
			elapsed, snapshotStart.Sub(started), progressStart.Sub(snapshotStart), graphStart.Sub(progressStart),
			listsStart.Sub(graphStart), viewStart.Sub(listsStart), renderStart.Sub(viewStart), time.Since(renderStart),
			len(workingGraph.Units), len(workingGraph.Dependencies))
	}
}

func sameCurriculumProposalID(left, right *int64) bool {
	return left == nil && right == nil || left != nil && right != nil && *left == *right
}

func growingProposalLimit(request *http.Request, name string) (int, error) {
	limit := curriculumProposalListPageSize
	if value := request.URL.Query().Get(name); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < curriculumProposalListPageSize {
			return 0, errInvalidProposalListLimit
		}
		limit = parsed
	}
	return limit, nil
}
