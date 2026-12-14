package graphview

import (
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
)

type CurriculumGraphLayout struct {
	Nodes      []CurriculumGraphNode
	Edges      []CurriculumGraphEdge
	Boundaries []CurriculumGraphBoundary
	LaneCount  int
}

type CurriculumGraphBoundary struct {
	UnitID    int64
	Direction string
	Count     int
}

type CurriculumGraphNode struct {
	curriculumgraph.Unit
	Lane int
}

type CurriculumGraphEdge struct {
	PrerequisiteID int64
	DependentID    int64
}
