package identity

import (
	"context"
	"errors"
	"testing"
	"time"

	"universal-curriculum/internal/infrastructure/mailer"
	"universal-curriculum/internal/testutil"
)

type invitationEmailSender func(context.Context, mailer.EmailMessage) error

func (send invitationEmailSender) Send(ctx context.Context, message mailer.EmailMessage) error {
	return send(ctx, message)
}

func TestContributorInvitationsRenewFromUseWithoutAccumulating(t *testing.T) {
	database := testutil.OpenPostgresDatabase(t, "contributor_invitation_policy")
	concurrent := testutil.OpenConcurrentPostgresDatabase(t, database)
	admin, err := CreateLocalUser(database, "Administrator", "admin@example.com", []byte("hash"))
	if err != nil {
		t.Fatal(err)
	}
	contributor, err := CreateLocalUser(database, "Contributor", "contributor@example.com", []byte("hash"))
	if err != nil {
		t.Fatal(err)
	}
	member, err := CreateLocalUser(database, "Member", "member@example.com", []byte("hash"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE users SET is_admin = TRUE WHERE id = $1`, admin.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE users SET is_contributor = TRUE WHERE id = $1`, contributor.ID); err != nil {
		t.Fatal(err)
	}

	policy, err := GetContributorInvitationPolicy(database)
	if err != nil || !policy.Enabled || policy.RenewalDays != 7 {
		t.Fatalf("default policy = %#v, %v", policy, err)
	}
	mailbox := make(chan mailer.EmailMessage, 6)
	sender := invitationEmailSender(func(_ context.Context, message mailer.EmailMessage) error {
		mailbox <- message
		return nil
	})
	const appURL = "https://example.test"
	if _, err := InviteContributor(t.Context(), database, sender, appURL, "target@example.com", member.ID); !errors.Is(err, ErrContributorInvitationPermission) {
		t.Fatalf("member invitation = %v", err)
	}
	failedDelivery := errors.New("provider unavailable")
	failingSender := invitationEmailSender(func(context.Context, mailer.EmailMessage) error { return failedDelivery })
	if _, err := InviteContributor(t.Context(), database, failingSender, appURL, "target@example.com", contributor.ID); !errors.Is(err, failedDelivery) {
		t.Fatalf("failed delivery = %v", err)
	}

	results := make(chan error, 2)
	for _, email := range []string{"first@example.com", "second@example.com"} {
		go func(email string) {
			_, err := InviteContributor(t.Context(), concurrent, sender, appURL, email, contributor.ID)
			results <- err
		}(email)
	}
	first, second := <-results, <-results
	if !(first == nil && errors.Is(second, ErrContributorInvitationCooldown) ||
		second == nil && errors.Is(first, ErrContributorInvitationCooldown)) || len(mailbox) != 1 {
		t.Fatalf("competing sends = %v, %v with %d deliveries", first, second, len(mailbox))
	}

	invitations, err := ListContributorInvitations(database)
	if err != nil || len(invitations) != 2 || invitations[1].RevokedAt == nil {
		t.Fatalf("sent and failed invitations = %#v, %v", invitations, err)
	}
	last := invitations[0]
	availability, err := GetContributorInvitationAvailability(database, contributor.ID)
	if err != nil || availability.NextAvailableAt == nil || !availability.NextAvailableAt.Equal(last.CreatedAt.Add(7*24*time.Hour)) {
		t.Fatalf("availability = %#v, %v", availability, err)
	}
	if revoked, err := RevokeContributorInvitation(database, last.ID); err != nil || !revoked {
		t.Fatalf("revoke = %v, %v", revoked, err)
	}
	if _, err := InviteContributor(t.Context(), database, sender, appURL, "target@example.com", contributor.ID); !errors.Is(err, ErrContributorInvitationCooldown) {
		t.Fatalf("revoking should not restore the invitation: %v", err)
	}

	if _, err := database.Exec(`UPDATE contributor_invitations SET created_at = NOW() - INTERVAL '30 days' WHERE id = $1`, last.ID); err != nil {
		t.Fatal(err)
	}
	policy.Enabled = false
	policy.RenewalDays = 2
	if err := UpdateContributorInvitationPolicy(database, policy); err != nil {
		t.Fatal(err)
	}
	if _, err := InviteContributor(t.Context(), database, sender, appURL, "target@example.com", contributor.ID); !errors.Is(err, ErrContributorInvitationsDisabled) {
		t.Fatalf("paused invitation = %v", err)
	}
	if _, err := InviteContributor(t.Context(), database, sender, appURL, "admin-target@example.com", admin.ID); err != nil {
		t.Fatalf("administrator invitation during pause: %v", err)
	}
	policy.Enabled = true
	if err := UpdateContributorInvitationPolicy(database, policy); err != nil {
		t.Fatal(err)
	}
	renewed, err := InviteContributor(t.Context(), database, sender, appURL, member.Email, contributor.ID)
	if err != nil {
		t.Fatalf("renewed invitation = %v", err)
	}
	if _, err := InviteContributor(t.Context(), database, sender, appURL, "extra@example.com", contributor.ID); !errors.Is(err, ErrContributorInvitationCooldown) {
		t.Fatalf("unused invitations accumulated: %v", err)
	}
	availability, err = GetContributorInvitationAvailability(database, contributor.ID)
	if err != nil || availability.NextAvailableAt == nil || !availability.NextAvailableAt.Equal(renewed.CreatedAt.Add(2*24*time.Hour)) {
		t.Fatalf("availability with the new period = %#v, %v", availability, err)
	}
	if err := AcceptContributorInvitation(database, renewed.Token, member.ID); err != nil {
		t.Fatalf("redeem contributor-sent invitation: %v", err)
	}
}

func TestContributorInvitationMatchesEmailAndCanOnlyBeAcceptedOnce(t *testing.T) {
	database := testutil.OpenPostgresDatabase(t, "contributor_invitation")
	administrator, _ := CreateLocalUser(database, "Administrator", "admin@example.com", []byte("hash"))
	invited, _ := CreateLocalUser(database, "Invited", "invited@example.com", []byte("hash"))
	other, _ := CreateLocalUser(database, "Other", "other@example.com", []byte("hash"))
	invitation, err := CreateContributorInvitation(database, "INVITED@example.com", administrator.ID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := AcceptContributorInvitation(database, invitation.Token, other.ID); !errors.Is(err, ErrInvalidContributorInvitation) {
		t.Fatalf("other email acceptance = %v", err)
	}
	if err := AcceptContributorInvitation(database, invitation.Token, invited.ID); err != nil {
		t.Fatal(err)
	}
	if err := AcceptContributorInvitation(database, invitation.Token, invited.ID); !errors.Is(err, ErrInvalidContributorInvitation) {
		t.Fatalf("second acceptance = %v", err)
	}
	stored, err := GetUserByID(database, invited.ID)
	if err != nil || !stored.IsContributor {
		t.Fatalf("invited user = %#v, err %v", stored, err)
	}
}

func TestRevokedContributorInvitationCannotBeAccepted(t *testing.T) {
	database := testutil.OpenPostgresDatabase(t, "revoked_contributor_invitation")
	administrator, _ := CreateLocalUser(database, "Administrator", "admin@example.com", []byte("hash"))
	invited, _ := CreateLocalUser(database, "Invited", "invited@example.com", []byte("hash"))
	invitation, err := CreateContributorInvitation(database, invited.Email, administrator.ID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if revoked, err := RevokeContributorInvitation(database, invitation.ID); err != nil || !revoked {
		t.Fatalf("revoke = %v, %v", revoked, err)
	}
	if err := AcceptContributorInvitation(database, invitation.Token, invited.ID); !errors.Is(err, ErrInvalidContributorInvitation) {
		t.Fatalf("revoked acceptance = %v", err)
	}
}

func TestInvitedContributorRegistrationIsAtomic(t *testing.T) {
	database := testutil.OpenPostgresDatabase(t, "invited_contributor_registration")
	administrator, _ := CreateLocalUser(database, "Administrator", "admin@example.com", []byte("hash"))
	revoked, err := CreateContributorInvitation(database, "revoked@example.com", administrator.ID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := RevokeContributorInvitation(database, revoked.ID); err != nil || !ok {
		t.Fatalf("revoke = %v, %v", ok, err)
	}
	if _, err := RegisterInvitedContributor(database, "Revoked invitee", revoked.Email, "long enough password", revoked.Token); !errors.Is(err, ErrInvalidContributorInvitation) {
		t.Fatalf("registration with revoked invitation = %v", err)
	}
	if _, err := CreateLocalUser(database, "Available account", revoked.Email, []byte("hash")); err != nil {
		t.Fatalf("rolled-back registration retained the email: %v", err)
	}

	invitation, err := CreateContributorInvitation(database, "new@example.com", administrator.ID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	registered, err := RegisterInvitedContributor(database, "New contributor", invitation.Email, "long enough password", invitation.Token)
	if err != nil {
		t.Fatal(err)
	}
	if !registered.IsContributor {
		t.Fatalf("registered user = %#v", registered)
	}
	stored, err := GetUserByID(database, registered.ID)
	if err != nil || stored == nil || !stored.IsContributor {
		t.Fatalf("stored contributor = %#v, %v", stored, err)
	}
}
