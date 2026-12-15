package graphview

import (
	"fmt"
	"testing"

	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
)

// Overlapping branches exercise crossing search and lane collisions.
func layeredGraph(n int64) *curriculumgraph.CurriculumGraph {
	g := &curriculumgraph.CurriculumGraph{}
	for id := int64(1); id <= n; id++ {
		g.Units = append(g.Units, curriculumgraph.Unit{ID: id, Name: fmt.Sprintf("Unit %04d", id)})
		for _, offset := range []int64{8, 9} {
			if id > offset {
				g.Dependencies = append(g.Dependencies, curriculumgraph.UnitDependency{UnitID: id, PrerequisiteID: id - offset})
			}
		}
	}
	return g
}

func BenchmarkGraphLayout(b *testing.B) {
	for _, n := range []int64{12, 30, 50, 60, 61, 100, 250, 500, 1000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			g := layeredGraph(n)
			b.ReportAllocs()
			for b.Loop() {
				if _, err := BuildCurriculumGraphLayout(g); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
