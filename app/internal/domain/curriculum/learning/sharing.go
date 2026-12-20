package learning

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	curriculumgraph "universal-curriculum/internal/domain/curriculum/graph"
)

var (
	ErrLearningPathInviteNotFound       = errors.New("learning path invitation not found")
	ErrLearningPathAlreadyCollaborating = errors.New("you already collaborate on this learning path")
	ErrLearningPathSelfInvite           = errors.New("the owner already has edit access")
	ErrSharedPathNoTargets              = errors.New("shared path has no available targets")
)

type PathInvitation struct {
	ID        int64
	Token     string
	ExpiresAt time.Time
}

type PathInvitationPreview struct {
	PathID  int64
	OwnerID int64
	Name    string
}

type PathSharing struct {
	Token           string
	CollaboratorIDs []int64
	FollowerIDs     []int64
	Invitations     []PathInvitation
}

func lockLearningPath(tx *sql.Tx, pathID int64) (int64, error) {
	var owner int64
	err := tx.QueryRow(`SELECT user_id FROM learning_paths WHERE id = $1 FOR UPDATE`, pathID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrLearningPathNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("lock learning path: %w", err)
	}
	return owner, nil
}

func GetSharedLearningPath(database *sql.DB, token string) (*LearningPath, error) {
	return readLearningPath(database, database.QueryRow(`
		SELECT id, user_id, name, created_at, updated_at, revision, false, false, false
		FROM learning_paths WHERE share_token = $1
	`, token))
}

func GetPathSharing(database *sql.DB, userID, pathID int64) (*PathSharing, error) {
	var sharing PathSharing
	var owner bool
	err := database.QueryRow(`
		SELECT COALESCE(path.share_token, ''), path.user_id = $2
		FROM learning_paths path
		WHERE path.id = $1 AND (
			path.user_id = $2
			OR EXISTS (SELECT 1 FROM learning_path_collaborators WHERE path_id = path.id AND user_id = $2)
			OR EXISTS (SELECT 1 FROM learning_path_followers WHERE path_id = path.id AND user_id = $2)
		)
	`, pathID, userID).Scan(&sharing.Token, &owner)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load learning path sharing: %w", err)
	}
	if !owner {
		return &sharing, nil
	}
	rows, err := database.Query(`
		WITH owned AS (SELECT id FROM learning_paths WHERE id = $1 AND user_id = $2)
		SELECT collaborator.user_id, NULL::bigint, NULL::text, NULL::timestamptz, true
		FROM owned JOIN learning_path_collaborators collaborator ON collaborator.path_id = owned.id
		UNION ALL
		SELECT follower.user_id, NULL, NULL, NULL, false
		FROM owned JOIN learning_path_followers follower ON follower.path_id = owned.id
		WHERE NOT EXISTS (
			SELECT 1 FROM learning_path_collaborators collaborator
			WHERE collaborator.path_id = owned.id AND collaborator.user_id = follower.user_id
		)
		UNION ALL
		SELECT NULL, invitation.id, invitation.token, invitation.expires_at, false
		FROM owned JOIN learning_path_invitations invitation ON invitation.path_id = owned.id
		WHERE invitation.expires_at > clock_timestamp()
		ORDER BY 1, 2
	`, pathID, userID)
	if err != nil {
		return nil, fmt.Errorf("list learning path sharing: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var member, id sql.NullInt64
		var token sql.NullString
		var expiry sql.NullTime
		var collaborator bool
		if err := rows.Scan(&member, &id, &token, &expiry, &collaborator); err != nil {
			return nil, fmt.Errorf("scan learning path sharing: %w", err)
		}
		if member.Valid && collaborator {
			sharing.CollaboratorIDs = append(sharing.CollaboratorIDs, member.Int64)
		} else if member.Valid {
			sharing.FollowerIDs = append(sharing.FollowerIDs, member.Int64)
		}
		if id.Valid {
			sharing.Invitations = append(sharing.Invitations, PathInvitation{id.Int64, token.String, expiry.Time})
		}
	}
	return &sharing, rows.Err()
}

func SetLearningPathLink(database *sql.DB, userID, pathID int64, enabled bool) error {
	var token any
	if enabled {
		value, err := newPathToken()
		if err != nil {
			return err
		}
		token = value
	}
	result, err := database.Exec(`
		UPDATE learning_paths SET share_token = CASE WHEN $3::text IS NULL THEN NULL ELSE COALESCE(share_token, $3) END
		WHERE id = $1 AND user_id = $2
	`, pathID, userID, token)
	return requirePathMutation(result, err, ErrLearningPathNotFound)
}

func FollowLearningPath(database *sql.DB, userID int64, token string) (int64, error) {
	tx, err := database.Begin()
	if err != nil {
		return 0, fmt.Errorf("begin learning path follow: %w", err)
	}
	defer tx.Rollback()
	var pathID int64
	err = tx.QueryRow(`SELECT id FROM learning_paths WHERE share_token = $1 AND user_id <> $2 FOR UPDATE`, token, userID).Scan(&pathID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrLearningPathNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("find path to follow: %w", err)
	}
	if _, err := tx.Exec(`
		INSERT INTO learning_path_followers (path_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING
	`, pathID, userID); err != nil {
		return 0, fmt.Errorf("follow learning path: %w", err)
	}
	return pathID, tx.Commit()
}

func UnfollowLearningPath(database *sql.DB, userID, pathID int64) error {
	_, err := database.Exec(`DELETE FROM learning_path_followers WHERE path_id = $1 AND user_id = $2`, pathID, userID)
	return err
}

func CreatePathInvitation(database *sql.DB, ownerID, pathID int64) error {
	token, err := newPathToken()
	if err != nil {
		return err
	}
	result, err := database.Exec(`
		INSERT INTO learning_path_invitations (path_id, token, expires_at)
		SELECT id, $3, clock_timestamp() + INTERVAL '168 hours'
		FROM learning_paths WHERE id = $1 AND user_id = $2
	`, pathID, ownerID, token)
	return requirePathMutation(result, err, ErrLearningPathNotFound)
}

func CancelPathInvitation(database *sql.DB, ownerID, pathID, invitationID int64) error {
	return withPathMembership(database, pathID, func(tx *sql.Tx, owner int64) error {
		if owner != ownerID {
			return ErrLearningPathNotFound
		}
		result, err := tx.Exec(`DELETE FROM learning_path_invitations WHERE path_id = $1 AND id = $2`, pathID, invitationID)
		return requirePathMutation(result, err, ErrLearningPathInviteNotFound)
	})
}

func GetPathInvitation(database *sql.DB, token string) (*PathInvitationPreview, error) {
	var invitation PathInvitationPreview
	err := database.QueryRow(`
		SELECT path.id, path.user_id, path.name
		FROM learning_path_invitations invitation JOIN learning_paths path ON path.id = invitation.path_id
		WHERE invitation.token = $1 AND invitation.expires_at > clock_timestamp()
	`, token).Scan(&invitation.PathID, &invitation.OwnerID, &invitation.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLearningPathInviteNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read learning path invitation: %w", err)
	}
	return &invitation, nil
}

// ListInvitationTargets returns only target summaries for a currently valid link.
func ListInvitationTargets(database *sql.DB, token string) ([]curriculumgraph.Unit, error) {
	rows, err := database.Query(`
		SELECT target.unit_id, COALESCE(unit.name, creation.name), unit.id IS NULL
		FROM learning_path_invitations invitation
		JOIN learning_targets target ON target.path_id = invitation.path_id
		JOIN curriculum_unit_creations creation ON creation.change_id = target.unit_id
		LEFT JOIN units unit ON unit.id = target.unit_id
		WHERE invitation.token = $1 AND invitation.expires_at > clock_timestamp()
		ORDER BY lower(COALESCE(unit.name, creation.name)), target.unit_id
	`, token)
	if err != nil {
		return nil, fmt.Errorf("list invitation targets: %w", err)
	}
	defer rows.Close()
	var targets []curriculumgraph.Unit
	for rows.Next() {
		var target curriculumgraph.Unit
		if err := rows.Scan(&target.ID, &target.Name, &target.Retired); err != nil {
			return nil, fmt.Errorf("scan invitation target: %w", err)
		}
		targets = append(targets, target)
	}
	return targets, rows.Err()
}

func AcceptPathInvitation(database *sql.DB, userID int64, token string) (int64, error) {
	invitation, err := GetPathInvitation(database, token)
	if err != nil {
		return 0, err
	}
	pathID := invitation.PathID
	err = withPathMembership(database, pathID, func(tx *sql.Tx, owner int64) error {
		if owner == userID {
			return ErrLearningPathSelfInvite
		}
		result, err := tx.Exec(`
			DELETE FROM learning_path_invitations
			WHERE path_id = $1 AND token = $2 AND expires_at > clock_timestamp()
		`, pathID, token)
		if err := requirePathMutation(result, err, ErrLearningPathInviteNotFound); err != nil {
			return err
		}
		result, err = tx.Exec(`
			INSERT INTO learning_path_collaborators (path_id, user_id, accepted_at)
			VALUES ($1, $2, NOW()) ON CONFLICT DO NOTHING
		`, pathID, userID)
		return requirePathMutation(result, err, ErrLearningPathAlreadyCollaborating)
	})
	return pathID, err
}

func LeavePathCollaboration(database *sql.DB, userID, pathID int64) error {
	return withPathMembership(database, pathID, func(tx *sql.Tx, _ int64) error {
		result, err := tx.Exec(`DELETE FROM learning_path_collaborators WHERE path_id = $1 AND user_id = $2`, pathID, userID)
		if err := requirePathMutation(result, err, ErrLearningPathNotFound); err != nil {
			return err
		}
		_, err = tx.Exec(`
			INSERT INTO learning_path_followers (path_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING
		`, pathID, userID)
		return err
	})
}

func RemovePathCollaborator(database *sql.DB, actorID, pathID, memberID int64) error {
	return withPathMembership(database, pathID, func(tx *sql.Tx, owner int64) error {
		if actorID != owner {
			return ErrLearningPathNotFound
		}
		result, err := tx.Exec(`DELETE FROM learning_path_collaborators WHERE path_id = $1 AND user_id = $2`, pathID, memberID)
		if err := requirePathMutation(result, err, ErrLearningPathNotFound); err != nil {
			return err
		}
		_, err = tx.Exec(`DELETE FROM learning_path_followers WHERE path_id = $1 AND user_id = $2`, pathID, memberID)
		return err
	})
}

func RemovePathFollower(database *sql.DB, actorID, pathID, memberID int64) error {
	return withPathMembership(database, pathID, func(tx *sql.Tx, owner int64) error {
		if actorID != owner {
			return ErrLearningPathNotFound
		}
		result, err := tx.Exec(`DELETE FROM learning_path_followers WHERE path_id = $1 AND user_id = $2`, pathID, memberID)
		return requirePathMutation(result, err, ErrLearningPathNotFound)
	})
}

func withPathMembership(database *sql.DB, pathID int64, change func(*sql.Tx, int64) error) error {
	tx, err := database.Begin()
	if err != nil {
		return fmt.Errorf("begin learning path membership change: %w", err)
	}
	defer tx.Rollback()
	owner, err := lockLearningPath(tx, pathID)
	if err != nil {
		return err
	}
	if err := change(tx, owner); err != nil {
		return fmt.Errorf("change learning path membership: %w", err)
	}
	return tx.Commit()
}

func requirePathMutation(result sql.Result, err error, missing error) error {
	if err != nil {
		return fmt.Errorf("change learning path sharing: %w", err)
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return missing
	}
	return err
}

func CopyLearningPath(database *sql.DB, userID, sourceID int64, token string) (*LearningPath, error) {
	tx, err := database.Begin()
	if err != nil {
		return nil, fmt.Errorf("begin shared learning path copy: %w", err)
	}
	defer tx.Rollback()
	if _, err := curriculumgraph.LockCurrentCurriculumProposalShared(tx); err != nil {
		return nil, err
	}
	path := &LearningPath{UserID: userID}
	if token != "" {
		err = tx.QueryRow(`
			SELECT id, name FROM learning_paths WHERE share_token = $1 AND user_id <> $2 FOR UPDATE
		`, token, userID).Scan(&sourceID, &path.Name)
	} else {
		owner, lockErr := lockLearningPath(tx, sourceID)
		if lockErr != nil {
			return nil, lockErr
		}
		if owner == userID {
			return nil, ErrLearningPathNotFound
		}
		err = tx.QueryRow(`
			SELECT path.name FROM learning_paths path
			WHERE path.id = $1 AND (
				EXISTS (SELECT 1 FROM learning_path_collaborators WHERE path_id = $1 AND user_id = $2)
				OR EXISTS (SELECT 1 FROM learning_path_followers WHERE path_id = $1 AND user_id = $2)
			)
		`, sourceID, userID).Scan(&path.Name)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLearningPathNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read source learning path: %w", err)
	}
	if err := InsertLearningPath(tx, path); err != nil {
		return nil, err
	}
	// Copy definitions under the source lock. Resolved matches remain dynamic.
	var copied bool
	err = tx.QueryRow(`
		WITH manual AS (
			INSERT INTO learning_path_units (path_id, unit_id, weight)
			SELECT $1, selected.unit_id, selected.weight FROM learning_path_units selected
			JOIN units unit ON unit.id = selected.unit_id
			WHERE selected.path_id = $2
			RETURNING 1
		), semantic AS (
			INSERT INTO learning_path_goals (path_id, description, threshold, saturation, gain, space, embedding)
			SELECT $1, description, threshold, saturation, gain, space, embedding
			FROM learning_path_goals WHERE path_id = $2 ORDER BY id
			RETURNING 1
		)
		SELECT EXISTS (SELECT FROM manual) OR EXISTS (SELECT FROM semantic)
	`, path.ID, sourceID).Scan(&copied)
	if err != nil {
		return nil, fmt.Errorf("copy learning path goals: %w", err)
	}
	if !copied {
		return nil, ErrSharedPathNoTargets
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit shared learning path copy: %w", err)
	}
	return path, nil
}

func newPathToken() (string, error) {
	var random [24]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", fmt.Errorf("generate learning path token: %w", err)
	}
	return hex.EncodeToString(random[:]), nil
}
