package curriculum

import (
	"context"
	"database/sql"
	"fmt"
)

// Record the edit in the same transaction, including in-place changes to
// created units. Reads, automatic rebases and reviewer decisions do not
// count as author activity.
func commitDraftEdit(tx *sql.Tx, proposalID int64) error {
	if _, err := tx.Exec(`UPDATE curriculum_proposals SET authored_at = clock_timestamp() WHERE id = $1`, proposalID); err != nil {
		return fmt.Errorf("record proposal activity: %w", err)
	}
	return tx.Commit()
}

type ProposalActivity struct {
	Version         string
	LatestID        int64
	LatestMicros    int64
	SelectedVisible bool
}

// Read only proposal headers. The version covers the public queue, the
// contributor's drafts and decisions, and the published curriculum. Private
// work by others must neither invalidate the list nor redirect a contributor.
func ReadProposalActivity(ctx context.Context, db *sql.DB, userID, selectedID int64, admin bool) (ProposalActivity, error) {
	var activity ProposalActivity
	err := db.QueryRowContext(ctx, `
		WITH mine AS (
			SELECT p.id, p.status, p.base_proposal_id, p.decided_at,
			       COALESCE(p.authored_at, p.created_at) AS edited
			FROM curriculum_proposal_authors a
			JOIN curriculum_proposals p ON p.id = a.proposal_id
			WHERE a.user_id = $1
		), latest AS (
			SELECT id, edited FROM mine WHERE status IN ('draft', 'submitted')
			ORDER BY edited DESC, id DESC LIMIT 1
		), selected AS (
			SELECT p.id, p.status, p.authored_at, p.base_proposal_id
			FROM curriculum_proposals p
			WHERE p.id = $2 AND (p.status IN ('accepted', 'submitted') OR $3
			    OR EXISTS (SELECT FROM mine WHERE id = p.id))
		)
		SELECT md5(json_build_array(
		    (SELECT proposal_id FROM curriculum_projection_state WHERE singleton),
		    (SELECT array_agg(id ORDER BY id) FROM curriculum_proposals WHERE status = 'submitted'),
		    (SELECT array_agg(ROW(id, edited, base_proposal_id) ORDER BY id) FROM mine WHERE status = 'draft'),
		    (SELECT max(decided_at) FROM mine),
		    (SELECT ROW(authored_at, base_proposal_id) FROM selected
		     WHERE status = 'draft' AND NOT EXISTS (SELECT FROM mine WHERE id = $2))
		)::text),
		COALESCE((SELECT id FROM latest), 0),
		COALESCE((SELECT (extract(epoch FROM edited) * 1000000)::bigint FROM latest), 0),
		EXISTS (SELECT FROM selected)
	`, userID, selectedID, admin).Scan(&activity.Version, &activity.LatestID, &activity.LatestMicros, &activity.SelectedVisible)
	if err != nil {
		return activity, fmt.Errorf("read proposal activity: %w", err)
	}
	return activity, nil
}
