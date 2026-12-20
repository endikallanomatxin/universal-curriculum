package learning

import (
	"database/sql"
	"errors"
	"fmt"

	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"

	pgdatabase "universal-curriculum/internal/infrastructure/database"
)

func ListLearningPaths(database *sql.DB, userID int64) ([]LearningPath, error) {
	rows, err := database.Query(`
		SELECT path.id, path.user_id, path.name,
		       path.created_at, path.updated_at, path.revision,
		       EXISTS (SELECT 1 FROM learning_path_collaborators c WHERE c.path_id = path.id AND c.accepted_at IS NOT NULL),
		       access.editable, access.following,
		       path_unit.unit_id, COALESCE(unit.name, creation.name),
		       unit.id IS NULL, COALESCE(path_unit.weight, 0), COALESCE(path_unit.manual_weight, 0)
		FROM learning_paths path
		LEFT JOIN LATERAL (
            SELECT * FROM learning_targets WHERE path_id = path.id
        ) path_unit ON true
		LEFT JOIN units unit ON unit.id = path_unit.unit_id
		LEFT JOIN curriculum_unit_creations creation ON creation.change_id = path_unit.unit_id
		CROSS JOIN LATERAL (
			SELECT path.user_id = $1 OR EXISTS (
				SELECT 1 FROM learning_path_collaborators c WHERE c.path_id = path.id AND c.user_id = $1
			) AS editable, EXISTS (
				SELECT 1 FROM learning_path_followers f WHERE f.path_id = path.id AND f.user_id = $1
			) AS following
		) access
		WHERE access.editable OR access.following
		ORDER BY path.updated_at DESC, lower(path.name), path.id,
		         lower(COALESCE(unit.name, creation.name)), path_unit.unit_id
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list learning paths: %w", err)
	}
	defer rows.Close()
	var paths []LearningPath
	pathIndexes := make(map[int64]int)
	for rows.Next() {
		var path LearningPath
		var unitID sql.NullInt64
		var unitName sql.NullString
		var weight, manual float64
		var unitRetired sql.NullBool
		if err := rows.Scan(
			&path.ID, &path.UserID, &path.Name,
			&path.CreatedAt, &path.UpdatedAt, &path.Revision, &path.Collaborative, &path.CanEdit, &path.Following,
			&unitID, &unitName, &unitRetired, &weight, &manual,
		); err != nil {
			return nil, fmt.Errorf("scan learning path: %w", err)
		}
		index, exists := pathIndexes[path.ID]
		if !exists {
			index = len(paths)
			pathIndexes[path.ID] = index
			paths = append(paths, path)
		}
		if unitID.Valid {
			paths[index].Units = append(paths[index].Units, curriculumgraph.Unit{
				ID:      unitID.Int64,
				Name:    unitName.String,
				Retired: unitRetired.Bool,
			})
			paths[index].addTarget(unitID.Int64, weight, manual)
			paths[index].UnitCount++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return paths, loadGoals(database, paths)
}

func GetLearningPath(q pgdatabase.QueryExecutor, userID, pathID int64) (*LearningPath, error) {
	return readLearningPath(q, q.QueryRow(`
		SELECT path.id, path.user_id, path.name, path.created_at, path.updated_at, path.revision,
		       EXISTS (SELECT 1 FROM learning_path_collaborators c WHERE c.path_id = path.id AND c.accepted_at IS NOT NULL), access.editable, access.following
		FROM learning_paths path
		CROSS JOIN LATERAL (
			SELECT path.user_id = $2 OR EXISTS (
				SELECT 1 FROM learning_path_collaborators c WHERE c.path_id = path.id AND c.user_id = $2
			) AS editable, EXISTS (
				SELECT 1 FROM learning_path_followers f WHERE f.path_id = path.id AND f.user_id = $2
			) AS following
		) access
		WHERE path.id = $1 AND (access.editable OR access.following)
	`, pathID, userID))
}

func readLearningPath(q pgdatabase.QueryExecutor, row *sql.Row) (*LearningPath, error) {
	var path LearningPath
	err := row.Scan(&path.ID, &path.UserID, &path.Name, &path.CreatedAt, &path.UpdatedAt, &path.Revision, &path.Collaborative, &path.CanEdit, &path.Following)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get learning path: %w", err)
	}
	rows, err := q.Query(`
		SELECT path_unit.unit_id,
		       COALESCE(unit.name, creation.name),
		       COALESCE(unit.content, creation.content),
		       COALESCE(unit.created_at, proposal.created_at),
		       COALESCE(unit.updated_at, proposal.created_at),
		       unit.id IS NULL, COALESCE(path_unit.weight, 0), COALESCE(path_unit.manual_weight, 0)
		FROM learning_targets path_unit
		JOIN curriculum_unit_creations creation ON creation.change_id = path_unit.unit_id
		JOIN curriculum_proposal_changes change ON change.id = creation.change_id
		JOIN curriculum_proposals proposal ON proposal.id = change.proposal_id
		LEFT JOIN units unit ON unit.id = path_unit.unit_id
		WHERE path_unit.path_id = $1
		ORDER BY lower(COALESCE(unit.name, creation.name)), path_unit.unit_id
	`, path.ID)
	if err != nil {
		return nil, fmt.Errorf("list learning path units: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var weight, manual float64
		var unit curriculumgraph.Unit
		if err := rows.Scan(
			&unit.ID, &unit.Name, &unit.Content, &unit.CreatedAt, &unit.UpdatedAt, &unit.Retired, &weight, &manual,
		); err != nil {
			return nil, fmt.Errorf("scan learning path unit: %w", err)
		}
		path.addTarget(unit.ID, weight, manual)
		path.UnitCount++
		path.Units = append(path.Units, unit)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate learning path units: %w", err)
	}
	paths := []LearningPath{path}
	if err := loadGoals(q, paths); err != nil {
		return nil, err
	}
	return &paths[0], nil
}

func InsertLearningPath(q pgdatabase.QueryExecutor, path *LearningPath) error {
	return q.QueryRow(`
		INSERT INTO learning_paths (user_id, name)
		VALUES ($1, $2)
		RETURNING id, created_at, updated_at, revision
	`, path.UserID, path.Name).Scan(&path.ID, &path.CreatedAt, &path.UpdatedAt, &path.Revision)
}

// MigrateLearningPathTargets applies the recognitions in one accepted proposal
// to every learning path that targets one of their sources. The complete
// mapping is read before any path is changed, so recognitions accepted together
// cannot feed one another.
func MigrateLearningPathTargets(q pgdatabase.QueryExecutor, proposalID int64) error {
	rows, err := q.Query(`
		SELECT DISTINCT path_unit.path_id, source.unit_id, target.unit_id, path_unit.weight,
		       EXISTS (
			SELECT 1
			FROM curriculum_proposal_changes deletion_change
			JOIN curriculum_unit_deletions deletion ON deletion.change_id = deletion_change.id
			WHERE deletion_change.proposal_id = change.proposal_id
			  AND deletion.unit_id = source.unit_id
		       ) AS source_deleted
		FROM curriculum_proposal_changes change
		JOIN curriculum_recognition_sources source
		  ON source.recognition_change_id = change.id
		JOIN curriculum_recognition_targets target
		  ON target.recognition_change_id = change.id
		JOIN learning_path_units path_unit ON path_unit.unit_id = source.unit_id
		WHERE change.proposal_id = $1 AND change.kind = 'recognition'
		ORDER BY path_unit.path_id, source.unit_id, target.unit_id
	`, proposalID)
	if err != nil {
		return fmt.Errorf("list learning path target migrations: %w", err)
	}
	type targetMigration struct {
		deletedSources map[int64]bool
		targets        map[int64]float64
	}
	migrations := make(map[int64]*targetMigration)
	for rows.Next() {
		var pathID, sourceID, targetID int64
		var weight float64
		var sourceDeleted bool
		if err := rows.Scan(&pathID, &sourceID, &targetID, &weight, &sourceDeleted); err != nil {
			rows.Close()
			return fmt.Errorf("scan learning path target migration: %w", err)
		}
		migration := migrations[pathID]
		if migration == nil {
			migration = &targetMigration{deletedSources: make(map[int64]bool), targets: make(map[int64]float64)}
			migrations[pathID] = migration
		}
		if sourceDeleted {
			migration.deletedSources[sourceID] = true
		}
		migration.targets[targetID] = max(weight, migration.targets[targetID])
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate learning path target migrations: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close learning path target migrations: %w", err)
	}
	for pathID, migration := range migrations {
		for sourceID := range migration.deletedSources {
			if _, err := q.Exec(`
				DELETE FROM learning_path_units WHERE path_id = $1 AND unit_id = $2
			`, pathID, sourceID); err != nil {
				return fmt.Errorf("remove recognized learning path target: %w", err)
			}
		}
		for targetID, weight := range migration.targets {
			if _, err := q.Exec(`
				INSERT INTO learning_path_units (path_id, unit_id,weight)
				VALUES ($1, $2,$3) ON CONFLICT(path_id,unit_id) DO UPDATE SET weight=greatest(learning_path_units.weight,excluded.weight)
			`, pathID, targetID, weight); err != nil {
				return fmt.Errorf("add recognized learning path target: %w", err)
			}
		}
		if _, err := q.Exec(`UPDATE learning_paths SET updated_at = NOW(), revision = revision + 1 WHERE id = $1`, pathID); err != nil {
			return fmt.Errorf("touch migrated learning path: %w", err)
		}
	}
	return nil
}

func DeleteLearningPath(database *sql.DB, userID, pathID int64) (bool, error) {
	result, err := database.Exec(`DELETE FROM learning_paths WHERE id = $1 AND user_id = $2`, pathID, userID)
	if err != nil {
		return false, fmt.Errorf("delete learning path: %w", err)
	}
	count, err := result.RowsAffected()
	return count == 1, err
}
