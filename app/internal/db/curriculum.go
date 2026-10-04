package db

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"universal-curriculum/internal/models"
)

type curriculumExecutor interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

type contextualCurriculumExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type curriculumExecutorWithContext struct {
	context context.Context
	q       contextualCurriculumExecutor
}

// WithContext binds existing database operations to the lifecycle of a caller.
func WithContext(ctx context.Context, q contextualCurriculumExecutor) curriculumExecutor {
	return curriculumExecutorWithContext{context: ctx, q: q}
}

func (q curriculumExecutorWithContext) Exec(query string, args ...any) (sql.Result, error) {
	return q.q.ExecContext(q.context, query, args...)
}

func (q curriculumExecutorWithContext) Query(query string, args ...any) (*sql.Rows, error) {
	return q.q.QueryContext(q.context, query, args...)
}

func (q curriculumExecutorWithContext) QueryRow(query string, args ...any) *sql.Row {
	return q.q.QueryRowContext(q.context, query, args...)
}

func GetCurriculumGraph(database curriculumExecutor) (*models.CurriculumGraph, error) {
	return getCurriculumGraph(database, false)
}

func GetCurriculumGraphWithContent(database curriculumExecutor) (*models.CurriculumGraph, error) {
	return getCurriculumGraph(database, true)
}

// GetCurriculumSnapshot reads the publication identity and its graph in one
// PostgreSQL statement, including when the published graph has no units.
func GetCurriculumSnapshot(database curriculumExecutor) (*models.CurriculumGraph, *int64, error) {
	return getCurriculumSnapshot(database, false)
}

func getCurriculumGraph(database curriculumExecutor, includeContent bool) (*models.CurriculumGraph, error) {
	graph, _, err := getCurriculumSnapshot(database, includeContent)
	return graph, err
}

func getCurriculumSnapshot(database curriculumExecutor, includeContent bool) (*models.CurriculumGraph, *int64, error) {
	contentColumns := "NULL::text, NULL::timestamptz, NULL::timestamptz"
	if includeContent {
		contentColumns = "unit.content, unit.created_at, unit.updated_at"
	}
	rows, err := database.Query(`
		SELECT state.proposal_id, unit.id, unit.name, ` + contentColumns + `,
		       prerequisite.id, prerequisite.name
		FROM curriculum_projection_state state
		LEFT JOIN units unit ON TRUE
		LEFT JOIN unit_dependencies dependency ON dependency.unit_id = unit.id
		LEFT JOIN units prerequisite ON prerequisite.id = dependency.prerequisite_id
		WHERE state.singleton = TRUE
		ORDER BY lower(unit.name), unit.id, lower(prerequisite.name), prerequisite.id
	`)
	if err != nil {
		return nil, nil, fmt.Errorf("read curriculum snapshot: %w", err)
	}
	defer rows.Close()
	graph := &models.CurriculumGraph{}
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
			graph.Units = append(graph.Units, models.Unit{
				ID: unitID.Int64, Name: name.String, Content: content.String,
				CreatedAt: createdAt.Time, UpdatedAt: updatedAt.Time,
			})
		}
		if prerequisiteID.Valid {
			graph.Dependencies = append(graph.Dependencies, models.UnitDependency{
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

func GetUnit(q curriculumExecutor, unitID int64) (*models.Unit, error) {
	var unit models.Unit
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

func GetUnitDependencies(q curriculumExecutor, unitID int64) ([]models.UnitDependency, error) {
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
	var dependencies []models.UnitDependency
	for rows.Next() {
		var dependency models.UnitDependency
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
	q curriculumExecutor, query string, limit, offset int,
) ([]models.Unit, int, error) {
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
	units := make([]models.Unit, 0)
	var total int
	for rows.Next() {
		var unit models.Unit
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
	ctx context.Context, q contextualCurriculumExecutor, query string, limit int,
) ([]models.Unit, error) {
	return searchCurriculumUnitNames(ctx, q, `
		SELECT id, name
		FROM units
		WHERE lower(name) LIKE '%' || lower($1) || '%'
		ORDER BY lower(name), id
		LIMIT $2
	`, query, limit)
}

func SearchDraftCurriculumUnitNames(
	ctx context.Context, q contextualCurriculumExecutor, proposalID int64, query string, limit int,
) ([]models.Unit, error) {
	return searchCurriculumUnitNames(ctx, q, `
		WITH candidates AS (
			SELECT unit.id,
			       COALESCE(rename.unit_name, unit.name) AS name
			FROM units unit
			LEFT JOIN curriculum_proposal_change_details rename
			  ON rename.proposal_id = $3
			 AND rename.kind = 'rename_unit'
			 AND rename.unit_id = unit.id
			WHERE NOT EXISTS (
				SELECT 1
				FROM curriculum_proposal_change_details deletion
				WHERE deletion.proposal_id = $3
				  AND deletion.kind = 'delete_unit'
				  AND deletion.unit_id = unit.id
			)
			UNION ALL
			SELECT creation.unit_id, creation.unit_name
			FROM curriculum_proposal_change_details creation
			WHERE creation.proposal_id = $3
			  AND creation.kind = 'create_unit'
		)
		SELECT id, name
		FROM candidates
		WHERE strpos(lower(name), lower($1)) > 0
		ORDER BY lower(name), id
		LIMIT $2
	`, query, limit, proposalID)
}

func searchCurriculumUnitNames(
	ctx context.Context,
	q contextualCurriculumExecutor,
	sqlQuery string,
	query string,
	limit int,
	extra ...any,
) ([]models.Unit, error) {
	args := []any{query, limit}
	args = append(args, extra...)
	rows, err := q.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("search curriculum unit names: %w", err)
	}
	defer rows.Close()
	var units []models.Unit
	for rows.Next() {
		var unit models.Unit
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
