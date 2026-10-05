package identity

import (
	"context"
	"database/sql"
	"fmt"
	"html"
	"net/url"
	"time"

	"universal-curriculum/internal/infrastructure/mailer"
)

const ContributorInvitationLifetime = 7 * 24 * time.Hour

func InviteContributor(ctx context.Context, database *sql.DB, sender mailer.EmailSender, appBaseURL, email string, invitedBy int64) (*ContributorInvitation, error) {
	email = NormalizeEmail(email)
	if err := ValidateEmail(email); err != nil {
		return nil, err
	}
	invitation, err := CreateContributorInvitation(database, email, invitedBy, time.Now().Add(ContributorInvitationLifetime))
	if err != nil {
		return nil, err
	}
	target, err := url.Parse(appBaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse application URL: %w", err)
	}
	target.Path = "/auth/contributor-invitation"
	target.RawQuery = url.Values{"token": {invitation.Token}}.Encode()
	invitationURL := target.String()
	err = sender.Send(ctx, mailer.EmailMessage{
		To: email, Subject: "Invitation to contribute to Universal Curriculum",
		Text:           fmt.Sprintf("You have been invited to contribute to Universal Curriculum.\n\nAccept the invitation:\n%s\n\nThis link expires in seven days.", invitationURL),
		HTML:           fmt.Sprintf("<p>You have been invited to contribute to Universal Curriculum.</p><p><a href=\"%s\">Accept the invitation</a></p><p>This link expires in seven days.</p>", html.EscapeString(invitationURL)),
		IdempotencyKey: emailIdempotencyKey("contributor-invitation", invitation.Token),
	})
	if err != nil {
		_, _ = RevokeContributorInvitation(database, invitation.ID)
		return nil, err
	}
	return invitation, nil
}
