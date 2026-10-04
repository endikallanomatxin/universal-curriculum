package graphview

import "universal-curriculum/internal/domain/curriculum"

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
	curriculum.Unit
	Lane float64
}

type CurriculumGraphEdge struct {
	PrerequisiteID int64
	DependentID    int64
	Lane           float64
}
