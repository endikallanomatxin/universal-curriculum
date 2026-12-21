package server

import (
	"sync"
	"sync/atomic"

	"universal-curriculum/internal/domain/curriculum/graph"
	"universal-curriculum/internal/server/graphview"
)

// One immutable publication per server. Never store progress, path membership,
// priorities or request-specific layout here.
type publishedGraphCache struct {
	current atomic.Pointer[publishedGraph]
	refresh sync.Mutex
}

type publishedGraph struct {
	proposalID *int64
	full       *graph.CurriculumGraphIndex
	reduced    func() *graph.CurriculumGraphIndex
}

func (p *publishedGraph) matches(id *int64) bool {
	if id == nil || p.proposalID == nil {
		return id == p.proposalID
	}
	return *id == *p.proposalID
}

func (server *Server) publishedGraph() (*publishedGraph, error) {
	cache := &server.publication
	for {
		current := cache.current.Load()
		if current != nil {
			id, err := graph.GetCurrentCurriculumProposalID(server.Database)
			if err != nil {
				return nil, err
			}
			if current.matches(id) {
				return current, nil
			}
		}

		cache.refresh.Lock()
		if cache.current.Load() != current {
			cache.refresh.Unlock()
			continue
		}
		defer cache.refresh.Unlock()
		// Publication may have advanced since the check. Only the identity
		// returned together with the graph can label this snapshot.
		full, id, err := graph.GetCurriculumSnapshot(server.Database)
		if err != nil {
			return nil, err
		}
		next := &publishedGraph{proposalID: id, full: graph.IndexCurriculumGraph(full)}
		next.reduced = sync.OnceValue(func() *graph.CurriculumGraphIndex {
			reduced := graphview.SimplifyLearningGraph(full)
			if reduced == full {
				return next.full
			}
			return graph.IndexCurriculumGraph(reduced)
		})
		cache.current.Store(next)
		return next, nil
	}
}
