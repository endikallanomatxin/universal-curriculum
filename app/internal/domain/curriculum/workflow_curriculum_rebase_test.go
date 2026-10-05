package curriculum

import (
	"slices"
	"testing"
	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
)

func TestCurriculumProposalRebaseFootprintIncludesRelationshipEndpoints(t *testing.T) {
	prerequisiteID := int64(2)
	tests := []struct {
		name   string
		change CurriculumProposalChange
		want   []int64
	}{
		{
			name:   "unit change",
			change: CurriculumProposalChange{Kind: "update_content", UnitID: 1},
			want:   []int64{1},
		},
		{
			name: "dependency",
			change: CurriculumProposalChange{
				Kind: "add_dependency", UnitID: 1, PrerequisiteID: &prerequisiteID,
			},
			want: []int64{1, 2},
		},
		{
			name: "recognition",
			change: CurriculumProposalChange{
				Kind: "recognition",
				Recognition: &Recognition{
					Sources: []curriculumgraph.Unit{{ID: 1}, {ID: 2}},
					Targets: []curriculumgraph.Unit{{ID: 2}, {ID: 3}},
				},
			},
			want: []int64{1, 2, 3},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := curriculumChangeUnitIDs(test.change)
			if !slices.Equal(got, test.want) {
				t.Fatalf("rebase footprint = %v, want %v", got, test.want)
			}
		})
	}
}
