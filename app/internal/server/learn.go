package server

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"universal-curriculum/internal/domain/curriculum"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	learning "universal-curriculum/internal/domain/curriculum/learning"
	"universal-curriculum/internal/server/graphview"
)

type learnPageData struct {
	GoalScores        map[string]map[int64]float64
	EmbeddingsEnabled bool
	userPageData
	Graph                *graphview.CurriculumGraphLayout
	GraphView            curriculumGraphView
	GraphSearch          unitNavigationSearchView
	FocusedUnit          *curriculumgraph.Unit
	ContentUnit          *curriculumgraph.Unit
	Paths                []learning.LearningPath
	PathInvitation       *pathInvitationView
	PathSharing          *learningPathSharingView
	ShareToken           string
	RetiredSharedTargets int
	CanCopyPath          bool
	SelectedPath         *learning.LearningPath
	EditingPath          *learning.LearningPath
	AllUnits             []curriculumgraph.Unit
	NavigableUnits       []curriculumgraph.Unit
	TargetUnitIDs        map[int64]bool
	CompletedUnitIDs     map[int64]bool
	CompletionStatuses   map[int64]learning.UnitCompletionStatus
	ContentCompletion    *unitCompletionView
	PathSaveStatus       learningPathSaveStatusView
	ExploreAll           bool
	CombinePaths         bool
	ShowGraph            bool
	ShowPathEditor       bool
	FullPath             bool
	TargetsOnly          bool
	Frontier             bool
	AvailableCount       int
	ShownAvailableCount  int
	PendingCount         int
	OverviewURL          string
	FullGraphURL         string
	ShowRedundant        bool
	Neighborhood         graphview.NeighborhoodOptions
	GraphOptions         string
	GraphFields          url.Values
	GraphDefaultsURL     string
	RefreshGraphURL      string
	GraphURL             string
}

type learningPathSaveStatusView struct {
	Revision  int64
	ReviewURL string
	Error     string
}

func (server *Server) learn(writer http.ResponseWriter, request *http.Request) {
	shareToken := request.URL.Query().Get("share")
	if shareToken != "" {
		writer.Header().Set("Referrer-Policy", "no-referrer")
		writer.Header().Set("Cache-Control", "private, no-store")
		writer.Header().Set("X-Robots-Tag", "noindex")
	}
	page, err := server.loadUserPageData(request, "learn")
	if err != nil {
		log.Printf("load learn user: %v", err)
		http.Error(writer, "Unable to load user", http.StatusInternalServerError)
		return
	}
	publication, err := server.publishedGraph()
	if err != nil {
		log.Printf("load learn curriculum: %v", err)
		http.Error(writer, "Unable to load curriculum", http.StatusInternalServerError)
		return
	}
	query := request.URL.Query()
	data := learnPageData{
		Neighborhood:      learnNeighborhood(query),
		ShowRedundant:     query.Get("dependencies") == "all" || (query.Has("settings") && !query.Has("dependencies")),
		EmbeddingsEnabled: server.Config.Embedder != nil,
		userPageData:      page,
		AllUnits:          publication.full.Snapshot().Units,
	}
	userID, authenticated := SessionUserID(request)
	if authenticated {
		data.Paths, err = learning.ListLearningPaths(server.Database, userID)
		if err != nil {
			log.Printf("list learning paths: %v", err)
			http.Error(writer, "Unable to load learning paths", http.StatusInternalServerError)
			return
		}
		data.CompletionStatuses, err = learning.UnitCompletionStatuses(server.Database, userID)
		if err != nil {
			log.Printf("list completed units: %v", err)
			http.Error(writer, "Unable to load progress", http.StatusInternalServerError)
			return
		}
		data.CompletedUnitIDs = completedUnitIDsFromStatuses(data.CompletionStatuses)
	}

	if editValue := request.URL.Query().Get("edit"); editValue != "" && shareToken == "" {
		if !authenticated {
			http.Redirect(writer, request, "/auth/login?next="+url.QueryEscape(request.URL.RequestURI()), http.StatusSeeOther)
			return
		}
		data.ShowPathEditor = true
		if editValue != "new" {
			pathID, parseErr := strconv.ParseInt(editValue, 10, 64)
			if parseErr != nil || pathID <= 0 {
				http.Error(writer, "Learning path not found", http.StatusNotFound)
				return
			}
			for index := range data.Paths {
				if data.Paths[index].ID == pathID {
					data.EditingPath = &data.Paths[index]
					break
				}
			}
			if data.EditingPath == nil {
				http.Error(writer, "Learning path not found", http.StatusNotFound)
				return
			}
			if data.EditingPath.CanEdit && len(data.EditingPath.Semantic) > 0 {
				writer.Header().Set("Cache-Control", "private, no-store")
				data.GoalScores, err = learning.EditorSimilarities(request.Context(), server.Database, userID, pathID)
				if err != nil {
					log.Printf("load target matches: %v", err)
					http.Error(writer, "Unable to load target matches", http.StatusInternalServerError)
					return
				}
			}
			if data.EditingPath.UserID != userID {
				data.CanCopyPath = len(data.EditingPath.Semantic) > 0
				for _, unit := range data.EditingPath.Units {
					if unit.Retired {
						data.RetiredSharedTargets++
					} else {
						data.CanCopyPath = true
					}
				}
			}
			data.PathSharing, err = server.learningPathSharing(userID, pathID)
			if err != nil {
				log.Printf("load path sharing settings: %v", err)
				http.Error(writer, "Unable to load sharing settings", http.StatusInternalServerError)
				return
			}
			if data.PathSharing == nil {
				http.Error(writer, "Learning path not found", http.StatusNotFound)
				return
			}
			if data.PathSharing.URL != "" || len(data.PathSharing.Invitations) > 0 {
				writer.Header().Set("Cache-Control", "private, no-store")
			}
		}
		server.render(writer, "learn.html", data)
		return
	}

	pathValue := request.URL.Query().Get("path")
	var visibleGraph *curriculumgraph.CurriculumGraph
	switch {
	case shareToken != "":
		data.SelectedPath, err = learning.GetSharedLearningPath(server.Database, shareToken)
		data.ShareToken = shareToken
	case pathValue == "":
		server.render(writer, "learn.html", data)
		return
	case pathValue == "all":
		data.ExploreAll, data.ShowGraph = true, true
		visibleGraph = publication.full.Snapshot()
	case pathValue == "mine":
		if !authenticated || len(data.Paths) == 0 {
			http.Error(writer, "Learning paths not found", http.StatusNotFound)
			return
		}
		targetIDs, targetUnitIDs := combinedLearningPathTargets(data.Paths)
		data.CombinePaths, data.ShowGraph = true, true
		data.TargetUnitIDs = targetUnitIDs
		visibleGraph = learning.CurriculumPathFromIndex(publication.full, targetIDs)
	default:
		pathID, parseErr := strconv.ParseInt(pathValue, 10, 64)
		if parseErr != nil || pathID <= 0 || !authenticated {
			http.Error(writer, "Learning path not found", http.StatusNotFound)
			return
		}
		data.SelectedPath, err = learning.GetLearningPath(server.Database, userID, pathID)
	}
	if shareToken != "" || visibleGraph == nil {
		if err != nil {
			log.Printf("get learning path: %v", err)
			http.Error(writer, "Unable to load learning path", http.StatusInternalServerError)
			return
		}
		if data.SelectedPath == nil {
			http.Error(writer, "Learning path not found", http.StatusNotFound)
			return
		}
		if shareToken != "" {
			for _, path := range data.Paths {
				if path.ID == data.SelectedPath.ID {
					data.SelectedPath.Following = path.Following
					data.SelectedPath.CanEdit = path.CanEdit
					break
				}
			}
		}
		data.CanCopyPath = (!authenticated || data.SelectedPath.UserID != userID) && !data.SelectedPath.CanEdit
		targetIDs := make([]int64, 0, len(data.SelectedPath.Units))
		data.TargetUnitIDs = make(map[int64]bool)
		for _, unit := range data.SelectedPath.Units {
			if unit.Retired && (shareToken != "" || data.CanCopyPath) {
				data.RetiredSharedTargets++
			}
			targetIDs = append(targetIDs, unit.ID)
			data.TargetUnitIDs[unit.ID] = true
		}
		visibleGraph = learning.CurriculumPathFromIndex(publication.full, targetIDs)
		data.ShowGraph = true
	}
	weights := map[int64]float64{}
	if data.CombinePaths {
		for _, path := range data.Paths {
			for id, w := range path.Weights {
				weights[id] = max(weights[id], w)
			}
		}
	} else if data.SelectedPath != nil {
		weights = data.SelectedPath.Weights
	}
	var priorities learning.PathPriorities
	if len(weights) > 0 {
		priorities = learning.CalculatePathPriorities(visibleGraph, weights, data.CompletedUnitIDs)
	}
	view := request.URL.Query().Get("view")
	data.FullPath = view == "full"
	data.TargetsOnly = view == "targets" && !data.ExploreAll
	var boundaries []graphview.CurriculumGraphBoundary
	if data.TargetsOnly {
		visibleGraph, boundaries = graphview.LearningTargetGraph(visibleGraph, data.TargetUnitIDs)
	}
	data.NavigableUnits = visibleGraph.Units

	var focusID *int64
	if rawID := request.URL.Query().Get("unit"); rawID != "" {
		id, parseErr := strconv.ParseInt(rawID, 10, 64)
		if parseErr != nil || id <= 0 {
			http.Error(writer, "Invalid curriculum unit", http.StatusBadRequest)
			return
		}
		focusID = &id
	}
	if rawID := request.URL.Query().Get("content"); rawID != "" {
		contentID, parseErr := strconv.ParseInt(rawID, 10, 64)
		if parseErr != nil || contentID <= 0 {
			http.Error(writer, "Invalid curriculum unit", http.StatusBadRequest)
			return
		}
		for _, unit := range visibleGraph.Units {
			if unit.ID == contentID {
				data.ContentUnit, err = curriculumgraph.GetUnit(server.Database, contentID)
				if err != nil {
					log.Printf("load curriculum unit content: %v", err)
					http.Error(writer, "Unable to load curriculum unit", http.StatusInternalServerError)
					return
				}
				break
			}
		}
		if data.ContentUnit == nil {
			http.Error(writer, "Curriculum unit not found in this learning path", http.StatusNotFound)
			return
		}
		if authenticated {
			view := newUnitCompletionView(publication.full, data.CompletionStatuses, data.ContentUnit.ID, page.CSRFToken, request.URL.RequestURI())
			data.ContentCompletion = &view
		}
	}
	data.Frontier = focusID == nil && !data.FullPath && !data.TargetsOnly
	var index *curriculumgraph.CurriculumGraphIndex
	if data.TargetsOnly {
		// A targets-only view may omit an intermediate prerequisite.
		if !data.ShowRedundant {
			visibleGraph = graphview.SimplifyLearningGraph(visibleGraph)
		}
	} else {
		index = publication.full
		if !data.Frontier && !data.ShowRedundant {
			index = publication.reduced()
		}
		if data.ExploreAll {
			visibleGraph = index.Snapshot()
		} else {
			if index != publication.full {
				visibleGraph = graphview.ReducedPath(visibleGraph, index)
			}
			if data.Frontier || focusID != nil {
				index = curriculumgraph.IndexCurriculumGraph(visibleGraph)
			}
		}
	}
	if focusID != nil && data.TargetsOnly {
		data.FocusedUnit = visibleGraph.Unit(*focusID)
		if data.FocusedUnit == nil {
			http.Error(writer, "Target unit not found", http.StatusNotFound)
			return
		}
	} else if focusID != nil {
		data.Neighborhood.Priorities = priorities.ByUnit
		visibleGraph, data.FocusedUnit, boundaries, err = data.Neighborhood.Select(index, *focusID)
		if errors.Is(err, graphview.ErrCurriculumUnitNotFound) {
			http.Error(writer, "Curriculum unit not found", http.StatusNotFound)
			return
		}
		if err != nil {
			log.Printf("build curriculum neighborhood: %v", err)
			http.Error(writer, "Unable to navigate curriculum", http.StatusInternalServerError)
			return
		}
	}
	layoutHints := curriculumLayoutHints(request)
	if data.Frontier {
		frontier := graphview.LearningFrontier(index, data.CompletedUnitIDs, priorities)
		visibleGraph, boundaries = frontier.Graph, frontier.Boundaries
		data.AvailableCount, data.ShownAvailableCount, data.PendingCount = frontier.Available, frontier.Shown, frontier.Pending
		if len(data.TargetUnitIDs) > 0 {
			layoutHints.Order = make(map[int64]int, frontier.Shown)
			for position, unit := range visibleGraph.Units {
				layoutHints.Order[unit.ID] = position
			}
		}
	}
	layoutHints.AnchorID = focusID
	layoutHints.Priorities = priorities.ByUnit
	data.Graph, err = graphview.BuildCurriculumGraphLayoutWithHints(visibleGraph, layoutHints)
	if err != nil {
		log.Printf("lay out learn curriculum: %v", err)
		http.Error(writer, "Unable to lay out curriculum", http.StatusInternalServerError)
		return
	}
	data.Graph.Boundaries = boundaries
	pathQuery := "all"
	if data.CombinePaths {
		pathQuery = "mine"
	} else if data.SelectedPath != nil {
		pathQuery = strconv.FormatInt(data.SelectedPath.ID, 10)
	}
	fields := url.Values{}
	if shareToken != "" {
		fields.Set("share", shareToken)
	} else {
		fields.Set("path", pathQuery)
	}
	data.OverviewURL = "/learn?" + fields.Encode()
	for _, key := range []string{"unit", "content", "view"} {
		if value := query.Get(key); value != "" {
			fields.Set(key, value)
		}
	}
	data.GraphDefaultsURL = "/learn?" + fields.Encode()
	options := url.Values{}
	defaults := graphview.DefaultNeighborhood()
	n := data.Neighborhood
	if !n.SharedConnections {
		options.Set("shared", "off")
	}
	if n.MaxVisible != defaults.MaxVisible {
		options.Set("limit", strconv.Itoa(n.MaxVisible))
	}
	if data.FocusedUnit == nil || data.TargetsOnly {
		for key := range options {
			fields.Set(key, options.Get(key))
		}
	}
	data.GraphFields = fields
	if data.ShowRedundant {
		options.Set("dependencies", "all")
	}
	if len(options) > 0 {
		data.GraphOptions = "&" + options.Encode()
	}
	data.OverviewURL += data.GraphOptions
	data.FullGraphURL = data.OverviewURL + "&view=full"
	data.GraphURL = data.OverviewURL
	if data.FullPath {
		data.GraphURL += "&view=full"
	} else if data.TargetsOnly {
		data.GraphURL += "&view=targets"
	}
	data.RefreshGraphURL = request.URL.RequestURI()
	if focusID != nil {
		data.GraphURL += "&unit=" + strconv.FormatInt(*focusID, 10)
	}
	unitURL := func(unitID int64) string {
		value := strconv.FormatInt(unitID, 10)
		base := data.OverviewURL
		if data.FullPath {
			base += "&view=full"
		} else if data.TargetsOnly {
			base += "&view=targets"
		}
		return base + "&unit=" + value
	}
	navigateURL, contentURL := curriculumUnitURLs(unitURL, data.ContentUnit != nil)
	data.GraphView = newCurriculumGraphView(
		"learn-curriculum",
		"Arrows go from each prerequisite to the units that depend on it. Hover or focus a unit to highlight its path.",
		data.Graph,
		data.FocusedUnit,
		weights,
		data.CompletionStatuses,
		authenticated,
		navigateURL,
		contentURL,
	)

	data.GraphSearch = newUnitNavigationSearchView(
		"learn-graph-search-results",
		"Find a unit in this graph",
		data.NavigableUnits,
		navigateURL,
	)
	data.GraphSearch.Hybrid = data.EmbeddingsEnabled
	server.render(writer, "learn.html", data)
}

func learnNeighborhood(query url.Values) graphview.NeighborhoodOptions {
	n := graphview.DefaultNeighborhood()
	if value, err := strconv.Atoi(query.Get("limit")); err == nil && value >= 1 && value <= 30 {
		n.MaxVisible = value
	}
	if query.Get("settings") == "local" {
		n.SharedConnections = query.Has("shared")
	} else {
		n.SharedConnections = query.Get("shared") != "off"
	}
	return n
}

func combinedLearningPathTargets(paths []learning.LearningPath) ([]int64, map[int64]bool) {
	var ids []int64
	targets := make(map[int64]bool)
	for _, path := range paths {
		for _, unit := range path.Units {
			if targets[unit.ID] {
				continue
			}
			targets[unit.ID] = true
			ids = append(ids, unit.ID)
		}
	}
	return ids, targets
}

func newUnitCompletionView(index *curriculumgraph.CurriculumGraphIndex, statuses map[int64]learning.UnitCompletionStatus, id int64, csrf, returnURL string) unitCompletionView {
	status := statuses[id]
	return unitCompletionView{
		UnitID:       id,
		CSRFToken:    csrf,
		ReturnURL:    returnURL,
		Completed:    status.Completed(),
		Recognized:   status.Recognized && !status.Direct,
		CompletePlan: learning.PlanProgress(index, statuses, id, true),
		PendingPlan:  learning.PlanProgress(index, statuses, id, false),
	}
}

func (server *Server) setUnitCompletion(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, 1<<20)
	if err := request.ParseForm(); err != nil {
		http.Error(writer, "Invalid form", http.StatusBadRequest)
		return
	}
	if !ValidCSRFToken(request, request.FormValue("csrf_token")) {
		http.Error(writer, "Invalid CSRF token", http.StatusForbidden)
		return
	}
	unitID, err := strconv.ParseInt(request.PathValue("id"), 10, 64)
	if err != nil || unitID <= 0 {
		http.Error(writer, "Invalid curriculum unit", http.StatusBadRequest)
		return
	}
	userID, _ := SessionUserID(request)
	value := request.PostForm.Get("completed")
	switch {
	case value == "true" || value == "false":
		err = learning.SetPublishedUnitCompleted(server.Database, userID, unitID, value == "true")
	case strings.HasPrefix(value, "prerequisites:"):
		err = learning.ApplyProgressPlan(server.Database, userID, unitID, true, strings.TrimPrefix(value, "prerequisites:"))
	case strings.HasPrefix(value, "dependents:"):
		err = learning.ApplyProgressPlan(server.Database, userID, unitID, false, strings.TrimPrefix(value, "dependents:"))
	default:
		http.Error(writer, "Invalid completion value", http.StatusBadRequest)
		return
	}
	stale := errors.Is(err, learning.ErrProgressChanged)
	if errors.Is(err, curriculumgraph.ErrUnitNotFound) {
		http.Error(writer, "Curriculum unit not found", http.StatusNotFound)
		return
	}
	if err != nil && !stale {
		log.Printf("set unit completion: %v", err)
		http.Error(writer, "Unable to update progress", http.StatusInternalServerError)
		return
	}
	fallback := "/learn?path=all&unit=" + strconv.FormatInt(unitID, 10) + "&content=" + strconv.FormatInt(unitID, 10)
	returnURL := safeRedirectPath(request.FormValue("return_to"), fallback)
	if request.Header.Get("HX-Request") == "true" {
		publication, err := server.publishedGraph()
		if err != nil {
			http.Error(writer, "Unable to load curriculum", http.StatusInternalServerError)
			return
		}
		unit := publication.full.Unit(unitID)
		if unit == nil {
			http.Error(writer, "Curriculum unit not found", http.StatusNotFound)
			return
		}
		statuses, err := learning.UnitCompletionStatuses(server.Database, userID)
		if err != nil {
			http.Error(writer, "Unable to load progress", http.StatusInternalServerError)
			return
		}
		view := newUnitCompletionView(publication.full, statuses, unitID, sessionCSRFToken(request), returnURL)
		view.Stale = stale
		writer.Header().Set("HX-Trigger-After-Swap", "learning-progress-changed")
		server.render(writer, "unit-completion-update", unitCompletionUpdateView{
			Completion: view,
			Anchor: curriculumGraphNodeView{
				CurriculumGraphNode: graphview.CurriculumGraphNode{Unit: *unit},
				IsCompleted:         view.Completed,
				IsRecognized:        view.Recognized,
				HasProgress:         true,
				IsOOB:               true,
			},
		})
		return
	}
	if stale {
		http.Error(writer, "The selection changed. Reload the page and try again.", http.StatusConflict)
		return
	}
	http.Redirect(writer, request, returnURL, http.StatusSeeOther)
}

func completedUnitIDsFromStatuses(
	statuses map[int64]learning.UnitCompletionStatus,
) map[int64]bool {
	ids := make(map[int64]bool, len(statuses))
	for unitID, status := range statuses {
		if status.Completed() {
			ids[unitID] = true
		}
	}
	return ids
}

func (server *Server) createLearningPath(writer http.ResponseWriter, request *http.Request) {
	if !server.parseLearningPathMutation(writer, request) {
		return
	}
	userID, _ := SessionUserID(request)
	goals, err := parsePathGoals(request.PostForm)
	if err != nil {
		http.Error(writer, learningPathError(err), http.StatusBadRequest)
		return
	}
	path, err := learning.CreatePathWithGoals(
		server.Database, userID, request.FormValue("name"),
		nil, goals,
	)
	if err != nil {
		http.Error(writer, learningPathError(err), http.StatusBadRequest)
		return
	}
	http.Redirect(writer, request, "/learn?path="+strconv.FormatInt(path.ID, 10), http.StatusSeeOther)
}

func (server *Server) updateLearningPath(writer http.ResponseWriter, request *http.Request) {
	if !server.parseLearningPathMutation(writer, request) {
		return
	}
	pathID, err := parsePositiveID(request.PathValue("id"))
	if err != nil {
		http.Error(writer, "Invalid learning path", http.StatusBadRequest)
		return
	}
	userID, _ := SessionUserID(request)
	var revisions []int64
	if value := request.FormValue("revision"); value != "" {
		revision, parseErr := parsePositiveID(value)
		if parseErr != nil {
			http.Error(writer, "Invalid learning path revision", http.StatusBadRequest)
			return
		}
		revisions = append(revisions, revision)
	}
	goals, err := parsePathGoals(request.PostForm)
	if err == nil {
		err = learning.UpdatePathWithGoals(
			server.Database, userID, pathID, request.FormValue("name"),
			nil, goals, revisions...,
		)
	}
	if err != nil {
		if request.Header.Get("HX-Request") == "true" {
			status := learningPathSaveStatusView{Error: learningPathError(err)}
			if errors.Is(err, learning.ErrLearningPathConflict) {
				status.Error = "This path changed while you were editing. Autosave paused."
				status.ReviewURL = "/learn?edit=" + strconv.FormatInt(pathID, 10)
			}
			server.render(writer, "learning-path-save-status", status)
			return
		}
		status := http.StatusBadRequest
		if errors.Is(err, learning.ErrLearningPathConflict) {
			status = http.StatusConflict
		} else if errors.Is(err, learning.ErrLearningPathNotFound) {
			status = http.StatusNotFound
		}
		http.Error(writer, learningPathError(err), status)
		return
	}
	if request.Header.Get("HX-Request") == "true" {
		status := learningPathSaveStatusView{}
		if len(revisions) > 0 {
			// The guarded transaction increments exactly the submitted revision.
			status.Revision = revisions[0] + 1
		}
		server.render(writer, "learning-path-save-status", status)
		return
	}
	http.Redirect(writer, request, "/learn?path="+strconv.FormatInt(pathID, 10), http.StatusSeeOther)
}

func (server *Server) deleteLearningPath(writer http.ResponseWriter, request *http.Request) {
	if !server.parseLearningPathMutation(writer, request) {
		return
	}
	pathID, err := parsePositiveID(request.PathValue("id"))
	if err != nil {
		http.Error(writer, "Invalid learning path", http.StatusBadRequest)
		return
	}
	userID, _ := SessionUserID(request)
	ok, err := learning.DeleteLearningPath(server.Database, userID, pathID)
	if err != nil {
		log.Printf("delete learning path: %v", err)
		http.Error(writer, "Unable to delete learning path", http.StatusInternalServerError)
		return
	}
	if !ok {
		http.Error(writer, "Learning path not found", http.StatusNotFound)
		return
	}
	http.Redirect(writer, request, "/learn", http.StatusSeeOther)
}

func (server *Server) parseLearningPathMutation(writer http.ResponseWriter, request *http.Request) bool {
	request.Body = http.MaxBytesReader(writer, request.Body, 1<<20)
	if err := request.ParseForm(); err != nil {
		http.Error(writer, "Invalid form", http.StatusBadRequest)
		return false
	}
	if !ValidCSRFToken(request, request.FormValue("csrf_token")) {
		http.Error(writer, "Invalid CSRF token", http.StatusForbidden)
		return false
	}
	return true
}

func parseLearningPathUnitIDs(values []string) []int64 {
	ids := make([]int64, 0, len(values))
	for _, value := range values {
		if id, err := strconv.ParseInt(value, 10, 64); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

func parsePathGoals(form url.Values) (learning.Goals, error) {
	var goals learning.Goals
	for _, id := range parseLearningPathUnitIDs(form["unit_ids"]) {
		weight := 1.0
		key := "weight_" + strconv.FormatInt(id, 10)
		if form.Has(key) {
			var err error
			weight, err = strconv.ParseFloat(form.Get(key), 64)
			if err != nil {
				return goals, learning.ErrInvalidGoals
			}
		}
		goals.Manual = append(goals.Manual, learning.WeightedTarget{UnitID: id, Weight: weight})
	}
	texts := form["description"]
	if form.Has("saturation") && len(texts) != len(form["saturation"]) || len(texts) != len(form["threshold"]) || len(texts) != len(form["gain"]) {
		return goals, learning.ErrInvalidGoals
	}
	for i, text := range texts {
		threshold, err := strconv.ParseFloat(form["threshold"][i], 64)
		gain, gainErr := strconv.ParseFloat(form["gain"][i], 64)
		if err != nil || gainErr != nil {
			return goals, learning.ErrInvalidGoals
		}
		goal := learning.SemanticGoal{Description: text, Threshold: threshold, Gain: gain}
		if form.Has("saturation") {
			limit, err := strconv.ParseFloat(form["saturation"][i], 64)
			if err != nil {
				return goals, learning.ErrInvalidGoals
			}
			goal.Saturation = &limit
		}
		goals.Semantic = append(goals.Semantic, goal)
	}
	return goals, nil
}

func learningPathError(err error) string {
	if errors.Is(err, learning.ErrInvalidGoals) {
		return "Use unique descriptions and weights from 0 to 1. Saturation must be greater than threshold and at most 1."
	}

	if errors.Is(err, learning.ErrLearningPathConflict) {
		return "This path has changed. Reopen the editor to review the latest targets before saving."
	}
	switch curriculum.ClassifyDomainError(err) {
	case curriculum.DomainErrorLearningPathNameRequired:
		return "A learning path name is required."
	case curriculum.DomainErrorLearningPathNameTooLong:
		return "A learning path name cannot exceed 200 characters."
	case curriculum.DomainErrorLearningPathUnitsRequired:
		return "Select a target unit or add a semantic goal."
	case curriculum.DomainErrorUnitNotFound:
		return "A selected unit no longer exists."
	case curriculum.DomainErrorLearningPathNotFound:
		return "Learning path not found."
	default:
		return "Unable to save the learning path."
	}
}

func curriculumLayoutHints(request *http.Request) graphview.CurriculumGraphLayoutHints {
	hints := graphview.CurriculumGraphLayoutHints{
		Order: make(map[int64]int),
	}
	for index, rawID := range strings.Split(request.URL.Query().Get("layout_order"), ",") {
		if index >= 200 || rawID == "" {
			break
		}
		if id, err := strconv.ParseInt(rawID, 10, 64); err == nil && id > 0 {
			hints.Order[id] = index
		}
	}
	return hints
}

func (server *Server) previewLearningGoal(w http.ResponseWriter, r *http.Request) {
	if !server.parseLearningPathMutation(w, r) {
		return
	}
	text := strings.TrimSpace(r.PostForm.Get("description"))
	if text == "" || len([]rune(text)) > 2000 {
		http.Error(w, "Enter a description of 1–2000 characters.", http.StatusBadRequest)
		return
	}
	if server.Config.Embedder == nil {
		http.Error(w, "Indexing is offline.", http.StatusServiceUnavailable)
		return
	}
	scores, err := curriculumgraph.GoalSimilarities(r.Context(), server.Database, server.Config.Embedder, text)
	if err != nil {
		http.Error(w, "Preview unavailable.", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(scores); err != nil {
		log.Printf("encode goal preview: %v", err)
	}
}
