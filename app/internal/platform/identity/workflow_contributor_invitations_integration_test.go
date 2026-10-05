package identity

import (
	"errors"
	"testing"
	"time"

	"universal-curriculum/internal/testutil"
)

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
