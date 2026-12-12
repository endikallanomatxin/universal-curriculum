package graph

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	pgdatabase "universal-curriculum/internal/infrastructure/database"

	"github.com/lib/pq"
)

func GetCurriculumGraph(database pgdatabase.QueryExecutor) (*CurriculumGraph, error) {
	return getCurriculumGraph(database, false)
}

func GetCurriculumGraphWithContent(database pgdatabase.QueryExecutor) (*CurriculumGraph, error) {
	return getCurriculumGraph(database, true)
}

// GetCurriculumSnapshot reads the publication identity and its graph in one
// PostgreSQL statement, including when the published graph has no units.
func GetCurriculumSnapshot(database pgdatabase.QueryExecutor) (*CurriculumGraph, *int64, error) {
	return getCurriculumSnapshot(database, false)
}

func getCurriculumGraph(database pgdatabase.QueryExecutor, includeContent bool) (*CurriculumGraph, error) {
	graph, _, err := getCurriculumSnapshot(database, includeContent)
	return graph, err
}

func getCurriculumSnapshot(database pgdatabase.QueryExecutor, includeContent bool) (*CurriculumGraph, *int64, error) {
	contentColumns := "NULL::text, NULL::timestamptz, NULL::timestamptz"
	if includeContent {
		contentColumns = "unit.content, unit.created_at, unit.updated_at"
	}
	// Bound the singleton before joining. Without statistics PostgreSQL can
	// estimate millions of rows here and JIT-compile a small graph read.
	rows, err := database.Query(`
		SELECT state.proposal_id, unit.id, unit.name, ` + contentColumns + `,
		       prerequisite.id, prerequisite.name
		FROM (
			SELECT proposal_id FROM curriculum_projection_state
			WHERE singleton = TRUE LIMIT 1
		) state
		LEFT JOIN units unit ON TRUE
		LEFT JOIN unit_dependencies dependency ON dependency.unit_id = unit.id
		LEFT JOIN units prerequisite ON prerequisite.id = dependency.prerequisite_id
		ORDER BY lower(unit.name), unit.id, lower(prerequisite.name), prerequisite.id
	`)
	if err != nil {
		return nil, nil, fmt.Errorf("read curriculum snapshot: %w", err)
	}
	defer rows.Close()
	graph := &CurriculumGraph{}
	var proposalID *int64
	seen := make(map[int64]bool)
	for rows.Next() {
		var publication, unitID, prerequisiteID sql.NullInt64
		var name, content, prerequisiteName sql.NullString
		var createdAt, updatedAt sql.NullTime
		if err := rows.Scan(&publication, &unitID, &name, &content, &createdAt, &updatedAt, &prerequisiteID, &prerequisiteName); err != nil {
			return nil, nil, fmt.Errorf("scan curriculum snapshot: %w", err)
		}
		if publication.Valid && proposalID == nil {
			id := publication.Int64
			proposalID = &id
		}
		if !unitID.Valid {
			continue
		}
		if !seen[unitID.Int64] {
			seen[unitID.Int64] = true
			graph.Units = append(graph.Units, Unit{
				ID: unitID.Int64, Name: name.String, Content: content.String,
				CreatedAt: createdAt.Time, UpdatedAt: updatedAt.Time,
			})
		}
		if prerequisiteID.Valid {
			graph.Dependencies = append(graph.Dependencies, UnitDependency{
				UnitID: unitID.Int64, UnitName: name.String,
				PrerequisiteID: prerequisiteID.Int64, PrerequisiteName: prerequisiteName.String,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate curriculum snapshot: %w", err)
	}
	// Preserve the public dependency ordering when distinct units share a name.
	sort.Slice(graph.Dependencies, func(i, j int) bool {
		a, b := graph.Dependencies[i], graph.Dependencies[j]
		if strings.ToLower(a.UnitName) != strings.ToLower(b.UnitName) {
			return strings.ToLower(a.UnitName) < strings.ToLower(b.UnitName)
		}
		if strings.ToLower(a.PrerequisiteName) != strings.ToLower(b.PrerequisiteName) {
			return strings.ToLower(a.PrerequisiteName) < strings.ToLower(b.PrerequisiteName)
		}
		if a.UnitID != b.UnitID {
			return a.UnitID < b.UnitID
		}
		return a.PrerequisiteID < b.PrerequisiteID
	})
	return graph, proposalID, nil
}

func GetUnit(q pgdatabase.QueryExecutor, unitID int64) (*Unit, error) {
	var unit Unit
	err := q.QueryRow(`
		SELECT id, name, content, created_at, updated_at
		FROM units
		WHERE id = $1
	`, unitID).Scan(&unit.ID, &unit.Name, &unit.Content, &unit.CreatedAt, &unit.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get curriculum unit: %w", err)
	}
	return &unit, nil
}

func GetUnitDependencies(q pgdatabase.QueryExecutor, unitID int64) ([]UnitDependency, error) {
	rows, err := q.Query(`
		SELECT unit_id, prerequisite_id
		FROM unit_dependencies
		WHERE unit_id = $1 OR prerequisite_id = $1
		ORDER BY unit_id, prerequisite_id
	`, unitID)
	if err != nil {
		return nil, fmt.Errorf("list curriculum unit dependencies: %w", err)
	}
	defer rows.Close()
	var dependencies []UnitDependency
	for rows.Next() {
		var dependency UnitDependency
		if err := rows.Scan(&dependency.UnitID, &dependency.PrerequisiteID); err != nil {
			return nil, fmt.Errorf("scan curriculum unit dependency: %w", err)
		}
		dependencies = append(dependencies, dependency)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate curriculum unit dependencies: %w", err)
	}
	return dependencies, nil
}

func SearchCurriculumUnits(
	q pgdatabase.QueryExecutor, query string, limit, offset int,
) ([]Unit, int, error) {
	query = strings.TrimSpace(query)
	rows, err := q.Query(`
		SELECT id, name, count(*) OVER ()
		FROM units
		WHERE $1 = '' OR lower(name) LIKE '%' || lower($1) || '%'
		              OR lower(content) LIKE '%' || lower($1) || '%'
		ORDER BY lower(name), id
		LIMIT $2 OFFSET $3
	`, query, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("search curriculum units: %w", err)
	}
	defer rows.Close()
	units := make([]Unit, 0)
	var total int
	for rows.Next() {
		var unit Unit
		if err := rows.Scan(&unit.ID, &unit.Name, &total); err != nil {
			return nil, 0, fmt.Errorf("scan curriculum unit summary: %w", err)
		}
		units = append(units, unit)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate curriculum unit summaries: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, 0, fmt.Errorf("close curriculum unit summaries: %w", err)
	}
	if len(units) == 0 {
		if err := q.QueryRow(`
			SELECT count(*)
			FROM units
			WHERE $1 = '' OR lower(name) LIKE '%' || lower($1) || '%'
			              OR lower(content) LIKE '%' || lower($1) || '%'
		`, query).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("count matching curriculum units: %w", err)
		}
	}
	return units, total, nil
}

func SearchCurriculumUnitNames(
	ctx context.Context, q pgdatabase.ContextualQueryExecutor, query string, limit int,
) ([]Unit, error) {
	return searchCurriculumUnitNames(ctx, q, `
		SELECT id, name
		FROM units
		WHERE lower(name) LIKE '%' || lower($1) || '%'
		ORDER BY lower(name), id
		LIMIT $2
	`, query, limit)
}

func searchCurriculumUnitNames(
	ctx context.Context,
	q pgdatabase.ContextualQueryExecutor,
	sqlQuery string,
	query string,
	limit int,
	extra ...any,
) ([]Unit, error) {
	args := []any{query, limit}
	args = append(args, extra...)
	rows, err := q.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("search curriculum unit names: %w", err)
	}
	defer rows.Close()
	var units []Unit
	for rows.Next() {
		var unit Unit
		if err := rows.Scan(&unit.ID, &unit.Name); err != nil {
			return nil, fmt.Errorf("scan curriculum unit name search: %w", err)
		}
		units = append(units, unit)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate curriculum unit name search: %w", err)
	}
	return units, nil
}

// LoadUnitDetails fills only the requested published documents. Callers must
// hold the projection lock or read both queries in one repeatable snapshot.
func LoadUnitDetails(q pgdatabase.QueryExecutor, graph *CurriculumGraph, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.Query("SELECT id, content, created_at, updated_at FROM units WHERE id = ANY($1)", pq.Array(ids))
	if err != nil {
		return fmt.Errorf("read unit details: %w", err)
	}
	defer rows.Close()
	units := make(map[int64]*Unit, len(graph.Units))
	for i := range graph.Units {
		units[graph.Units[i].ID] = &graph.Units[i]
	}
	for rows.Next() {
		var u Unit
		if err := rows.Scan(&u.ID, &u.Content, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return fmt.Errorf("scan unit details: %w", err)
		}
		if target := units[u.ID]; target != nil {
			target.Content, target.CreatedAt, target.UpdatedAt = u.Content, u.CreatedAt, u.UpdatedAt
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate unit details: %w", err)
	}
	return nil
}
