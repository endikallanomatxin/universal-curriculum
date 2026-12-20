package learning

import (
	"errors"
	"fmt"
	"strings"

	pgdatabase "universal-curriculum/internal/infrastructure/database"

	"github.com/lib/pq"
)

var ErrInvalidGoals = errors.New("use unique published targets, weights and gains in [0,1], 0 <= threshold < saturation <= 1 and distinct descriptions of 1–2000 characters")

type SemanticGoal struct {
	Description string   `json:"description"`
	Threshold   float64  `json:"threshold"`
	Saturation  *float64 `json:"saturation,omitempty"`
	Gain        float64  `json:"gain"`
}

// Omitted saturation preserves the original scale for existing clients.
func (g SemanticGoal) SaturationLimit() float64 {
	if g.Saturation == nil {
		return 1
	}
	return *g.Saturation
}

type WeightedTarget struct {
	UnitID int64   `json:"unit_id"`
	Weight float64 `json:"weight"`
}

type Goals struct {
	Manual   []WeightedTarget `json:"manual_targets,omitempty"`
	Semantic []SemanticGoal   `json:"semantic_goals,omitempty"`
}

func (g Goals) validate(ids []int64) ([]int64, map[int64]float64, error) {
	weights := map[int64]float64{}
	for _, id := range ids {
		if id > 0 {
			weights[id] = 1
		}
	}
	for _, t := range g.Manual {
		if _, exists := weights[t.UnitID]; exists || t.UnitID <= 0 || !(t.Weight >= 0 && t.Weight <= 1) {
			return nil, nil, ErrInvalidGoals
		}
		weights[t.UnitID] = t.Weight
		if t.Weight > 0 {
			ids = append(ids, t.UnitID)
		}
	}
	seen := map[string]bool{}
	for i, goal := range g.Semantic {
		d := strings.TrimSpace(goal.Description)
		if d == "" || len([]rune(d)) > 2000 || seen[d] || !(goal.Threshold >= 0 && goal.Threshold < goal.SaturationLimit() && goal.SaturationLimit() <= 1 && goal.Gain >= 0 && goal.Gain <= 1) {
			return nil, nil, ErrInvalidGoals
		}
		seen[d] = true
		g.Semantic[i].Description = d
	}
	return ids, weights, nil
}

func (path *LearningPath) addTarget(id int64, weight, manual float64) {
	if path.Weights == nil {
		path.Weights = map[int64]float64{}
	}
	path.Weights[id] = weight
	if manual > 0 {
		path.Manual = append(path.Manual, WeightedTarget{id, manual})
	}
}

// Hydrate only editable definitions. Public links and followers see resolved targets.
func loadGoals(q pgdatabase.QueryExecutor, paths []LearningPath) error {
	ids := []int64{}
	byID := map[int64]*LearningPath{}
	for i := range paths {
		p := &paths[i]
		if p.CanEdit {
			ids = append(ids, p.ID)
			byID[p.ID] = p
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.Query("SELECT path_id,description,threshold,gain,saturation FROM learning_path_goals WHERE path_id=ANY($1) ORDER BY id", pq.Array(ids))
	if err != nil {
		return fmt.Errorf("load semantic goals: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var g SemanticGoal
		if err := rows.Scan(&id, &g.Description, &g.Threshold, &g.Gain, &g.Saturation); err != nil {
			return err
		}
		p := byID[id]
		p.Semantic = append(p.Semantic, g)
	}
	return rows.Err()
}

func replaceGoals(q pgdatabase.QueryExecutor, id int64, ids []int64, weights map[int64]float64, goals []SemanticGoal) error {
	if _, err := q.Exec("DELETE FROM learning_path_units WHERE path_id=$1", id); err != nil {
		return fmt.Errorf("clear targets: %w", err)
	}
	for _, unit := range ids {
		if _, err := q.Exec("INSERT INTO learning_path_units(path_id,unit_id,weight) VALUES ($1,$2,$3)", id, unit, weights[unit]); err != nil {
			return fmt.Errorf("save target: %w", err)
		}
	}
	names := []string{}
	for _, g := range goals {
		names = append(names, g.Description)
		if _, err := q.Exec(`INSERT INTO learning_path_goals(path_id,description,threshold,gain,saturation) VALUES ($1,$2,$3,$4,$5)
 ON CONFLICT(path_id,description) DO UPDATE SET threshold=excluded.threshold,gain=excluded.gain,saturation=excluded.saturation`, id, g.Description, g.Threshold, g.Gain, g.SaturationLimit()); err != nil {
			return fmt.Errorf("save semantic goal: %w", err)
		}
	}
	if _, err := q.Exec("DELETE FROM learning_path_goals WHERE path_id=$1 AND NOT(description=ANY($2))", id, pq.Array(names)); err != nil {
		return fmt.Errorf("clear semantic goals: %w", err)
	}
	return nil
}

func (path LearningPath) TargetWeight(id int64) float64 {
	if w, ok := path.Weights[id]; ok {
		return w
	}
	return 1
}
