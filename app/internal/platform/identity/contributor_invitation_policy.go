package identity

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	pgdatabase "universal-curriculum/internal/infrastructure/database"
)

const MaxContributorInvitationRenewalDays = 365

var (
	ErrContributorInvitationsDisabled  = errors.New("contributor invitations are paused")
	ErrContributorInvitationCooldown   = errors.New("your next invitation is not available yet")
	ErrContributorInvitationPermission = errors.New("contributor access is required")
	ErrContributorInvitationRenewal    = errors.New("renewal must be between 1 and 365 days")
)

type ContributorInvitationPolicy struct {
	Enabled     bool
	RenewalDays int
}

type ContributorInvitationAvailability struct {
	ContributorInvitationPolicy
	NextAvailableAt *time.Time
}

func GetContributorInvitationPolicy(database *sql.DB) (ContributorInvitationPolicy, error) {
	var policy ContributorInvitationPolicy
	err := database.QueryRow(`
		SELECT enabled, renewal_days FROM contributor_invitation_policy WHERE singleton
	`).Scan(&policy.Enabled, &policy.RenewalDays)
	return policy, err
}

func UpdateContributorInvitationPolicy(database *sql.DB, policy ContributorInvitationPolicy) error {
	if policy.RenewalDays < 1 || policy.RenewalDays > MaxContributorInvitationRenewalDays {
		return ErrContributorInvitationRenewal
	}
	_, err := database.Exec(`
		UPDATE contributor_invitation_policy SET enabled = $1, renewal_days = $2 WHERE singleton
	`, policy.Enabled, policy.RenewalDays)
	return err
}

func GetContributorInvitationAvailability(database *sql.DB, userID int64) (ContributorInvitationAvailability, error) {
	return readContributorInvitationAvailability(database, userID)
}

func readContributorInvitationAvailability(database pgdatabase.QueryExecutor, userID int64) (ContributorInvitationAvailability, error) {
	var availability ContributorInvitationAvailability
	var lastSent sql.NullTime
	var now time.Time
	err := database.QueryRow(`
		SELECT policy.enabled, policy.renewal_days, clock_timestamp(), (
			SELECT created_at FROM contributor_invitations
			WHERE invited_by = $1 AND consumes_quota
			ORDER BY created_at DESC LIMIT 1
		)
		FROM contributor_invitation_policy policy
		WHERE singleton
		FOR SHARE OF policy
	`, userID).Scan(&availability.Enabled, &availability.RenewalDays, &now, &lastSent)
	if err != nil {
		return availability, fmt.Errorf("read contributor invitation availability: %w", err)
	}
	if lastSent.Valid {
		next := lastSent.Time.Add(time.Duration(availability.RenewalDays) * 24 * time.Hour)
		if next.After(now) {
			next = next.UTC()
			availability.NextAvailableAt = &next
		}
	}
	return availability, nil
}

func reserveContributorInvitation(database *sql.DB, userID int64, email string) (*ContributorInvitation, error) {
	tx, err := database.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// Serialize reservations for this inviter, including when there are no previous invitations.
	var isAdmin, isContributor bool
	err = tx.QueryRow(`
		SELECT is_admin, is_contributor FROM users WHERE id = $1 FOR NO KEY UPDATE
	`, userID).Scan(&isAdmin, &isContributor)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !isAdmin && !isContributor {
		return nil, ErrContributorInvitationPermission
	}
	if err != nil {
		return nil, err
	}
	if !isAdmin {
		availability, err := readContributorInvitationAvailability(tx, userID)
		if err != nil {
			return nil, err
		}
		if !availability.Enabled {
			return nil, ErrContributorInvitationsDisabled
		}
		if availability.NextAvailableAt != nil {
			return nil, ErrContributorInvitationCooldown
		}
	}

	invitation, err := insertContributorInvitation(tx, email, userID, time.Now().Add(ContributorInvitationLifetime), !isAdmin)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return invitation, nil
}

func releaseFailedContributorInvitation(database *sql.DB, invitationID int64) error {
	_, err := database.Exec(`
		UPDATE contributor_invitations
		SET revoked_at = COALESCE(revoked_at, clock_timestamp()), consumes_quota = FALSE
		WHERE id = $1 AND accepted_at IS NULL
	`, invitationID)
	return err
}
