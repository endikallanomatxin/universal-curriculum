package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
	learning "universal-curriculum/internal/domain/curriculum/learning"
	"universal-curriculum/internal/server/views"
)

func TestAboutPageIsPublicAndUsesShellNavigation(t *testing.T) {
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(workingDirectory) })

	templates, err := views.LoadTemplates()
	if err != nil {
		t.Fatal(err)
	}
	server := &Server{Templates: templates}
	request := httptest.NewRequest(http.MethodGet, "/about", nil)
	response := httptest.NewRecorder()

	server.routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	for _, fragment := range []string{
		`<title>About · Universal Curriculum</title>`,
		`<h1 id="about-title">About</h1>`,
		`Universal Curriculum is a platform for the collaborative development of a free, publicly accessible curriculum.`,
		`href="/about/case"`,
		`href="/about/proposal"`,
		`href="/about/documentation"`,
		`href="/about/releases"`,
		`href="/about/roadmap"`,
		`Current version · v0.4.2`,
		`href="/license"`,
		`href="/about" aria-current="page"`,
		`hx-get="/about"`,
	} {
		if !strings.Contains(response.Body.String(), fragment) {
			t.Errorf("rendered About page does not contain %q", fragment)
		}
	}
}

func TestDocumentationPagesUseCanonicalContentAndNestedPanels(t *testing.T) {
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(workingDirectory) })

	templates, err := views.LoadTemplates()
	if err != nil {
		t.Fatal(err)
	}
	server := &Server{Templates: templates}

	index := httptest.NewRecorder()
	server.routes().ServeHTTP(index, httptest.NewRequest(http.MethodGet, "/about/documentation", nil))
	if index.Code != http.StatusOK {
		t.Fatalf("documentation status = %d", index.Code)
	}
	for _, fragment := range []string{`<h1 id="about-title">About</h1>`, `<h1 id="about-content-index-title">Documentation</h1>`, `href="/about/documentation/curriculum-units"`, `href="/about/documentation/mcp-api"`} {
		if !strings.Contains(index.Body.String(), fragment) {
			t.Errorf("documentation index does not contain %q", fragment)
		}
	}

	page := httptest.NewRecorder()
	server.routes().ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/about/documentation/writing-content", nil))
	if page.Code != http.StatusOK {
		t.Fatalf("documentation page status = %d", page.Code)
	}
	for _, fragment := range []string{`<h1 id="about-content-page-title">Writing content</h1>`, `Content supports Markdown`, `$...$`, `$$...$$`} {
		if !strings.Contains(page.Body.String(), fragment) {
			t.Errorf("documentation page does not contain %q", fragment)
		}
	}

	missing := httptest.NewRecorder()
	server.routes().ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/about/documentation/unknown", nil))
	if missing.Code != http.StatusNotFound {
		t.Errorf("unknown documentation status = %d, want %d", missing.Code, http.StatusNotFound)
	}
}

func TestReleaseAndRoadmapPagesUseSharedContentPanels(t *testing.T) {
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(workingDirectory) })

	templates, err := views.LoadTemplates()
	if err != nil {
		t.Fatal(err)
	}
	server := &Server{Templates: templates}
	for _, test := range []struct {
		path      string
		fragments []string
	}{
		{path: "/about/releases", fragments: []string{
			`<h1 id="about-content-index-title">Releases</h1>`, `id="release-0-3-0"`,
			`<time datetime="2026-08-14">14 August 2026</time>`,
			`Open curriculum development to selected contributors`,
			`id="release-0-2-8"`, `Strengthen curriculum workflows`,
		}},
		{path: "/about/roadmap", fragments: []string{
			`<h1 id="about-content-index-title">Roadmap</h1>`, `id="release-0-5-0"`,
			`Let contributors publish submitted curriculum proposals`,
			`id="release-0-6-0"`, `Add asset support to the platform.`,
		}},
	} {
		response := httptest.NewRecorder()
		server.routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d", test.path, response.Code)
		}
		for _, fragment := range test.fragments {
			if !strings.Contains(response.Body.String(), fragment) {
				t.Errorf("GET %s response does not contain %q", test.path, fragment)
			}
		}
	}
}

func TestAboutDocumentsArePublic(t *testing.T) {
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(workingDirectory) })

	templates, err := views.LoadTemplates()
	if err != nil {
		t.Fatal(err)
	}
	server := &Server{Templates: templates}
	for _, test := range []struct {
		path      string
		fragments []string
	}{
		{path: "/about/case", fragments: []string{`<title>The case for a shared curriculum · Universal Curriculum</title>`, `Access to information is not access to education`, `Educational work does not accumulate as much as it could`, `Learning should not be shaped around certification`, `Qualifications lack a common reference`, `Education in a time of accelerating technological change`}},
		{path: "/about/proposal", fragments: []string{`<title>The approach · Universal Curriculum</title>`, `Curriculum structure`, `Stewardship`}},
		{path: "/license", fragments: []string{`<title>License · Universal Curriculum</title>`, `Unless otherwise stated`, `provided that you give appropriate credit`, `creativecommons.org/licenses/by-sa/4.0/`, `is not covered by this license`}},
	} {
		response := httptest.NewRecorder()
		server.routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
		if response.Code != http.StatusOK {
			t.Errorf("GET %s status = %d, want %d", test.path, response.Code, http.StatusOK)
		}
		for _, fragment := range test.fragments {
			if !strings.Contains(response.Body.String(), fragment) {
				t.Errorf("GET %s response does not contain %q", test.path, fragment)
			}
		}
	}
}

func TestOldManifestURLRedirectsToCase(t *testing.T) {
	response := httptest.NewRecorder()
	(&Server{}).routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/about/manifest", nil))

	if response.Code != http.StatusPermanentRedirect {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusPermanentRedirect)
	}
	if location := response.Header().Get("Location"); location != "/about/case" {
		t.Fatalf("Location = %q, want /about/case", location)
	}
}

func TestHomeLearningRecommendationsListAvailableUnitsForIncompletePaths(t *testing.T) {
	graph := &curriculumgraph.CurriculumGraph{
		Units: []curriculumgraph.Unit{
			{ID: 1, Name: "Foundations"},
			{ID: 2, Name: "Algebra"},
			{ID: 3, Name: "Completed target"},
		},
		Dependencies: []curriculumgraph.UnitDependency{{UnitID: 2, PrerequisiteID: 1}},
	}
	paths := []learning.LearningPath{
		{ID: 7, Name: "Mathematics", Units: []curriculumgraph.Unit{{ID: 2}}},
		{ID: 8, Name: "Finished", Units: []curriculumgraph.Unit{{ID: 3}}},
	}

	recommendations := newHomeLearningRecommendations(paths, graph, map[int64]bool{3: true})

	if len(recommendations) != 1 {
		t.Fatalf("recommendations = %#v, want one incomplete path", recommendations)
	}
	recommendation := recommendations[0]
	if recommendation.ID != 7 || recommendation.PendingCount != 2 ||
		recommendation.URL != "/learn?path=7" || len(recommendation.NextUnits) != 1 {
		t.Fatalf("unexpected path recommendation: %#v", recommendation)
	}
	next := recommendation.NextUnits[0]
	if next.ID != 1 || next.URL != "/learn?path=7&unit=1&content=1" {
		t.Fatalf("unexpected next unit: %#v", next)
	}
}
