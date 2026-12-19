package learning

import (
	"time"

	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
)

type LearningPath struct {
	Goals
	Weights       map[int64]float64
	ID            int64
	UserID        int64
	Name          string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Units         []curriculumgraph.Unit
	UnitCount     int
	Revision      int64
	Collaborative bool
	Following     bool
	CanEdit       bool
}

type LearningRecommendation struct {
	LearningPathID   int64
	LearningPathName string
	Units            []RecommendedUnit
}

type RecommendedUnit struct {
	curriculumgraph.Unit
	Reason string
}
