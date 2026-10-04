package identity

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"net/url"

	"universal-curriculum/internal/infrastructure/mailer"

	"golang.org/x/crypto/bcrypt"
)

func RequestPasswordReset(
	ctx context.Context,
	database *sql.DB,
	sender mailer.EmailSender,
	appBaseURL, email string,
) error {
	email = NormalizeEmail(email)
	userID, exists, err := GetLocalUserIDByEmail(database, email)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}

	token, err := CreatePasswordResetToken(database, userID)
	if errors.Is(err, ErrPasswordResetRecentlyAsked) {
		return nil
	}
	if err != nil {
		return err
	}
	resetURL := PasswordResetURL(appBaseURL, token.Token)
	return sender.Send(ctx, passwordResetEmail(email, resetURL, token.Token))
}

func ResetPassword(database *sql.DB, token, password string) error {
	if err := ValidatePassword(password); err != nil {
		return err
	}
	valid, err := PasswordResetTokenIsValid(database, token)
	if err != nil {
		return err
	}
	if !valid {
		return ErrInvalidPasswordResetToken
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash reset password: %w", err)
	}
	return ResetPasswordWithToken(database, token, passwordHash)
}

func PasswordResetURL(appBaseURL, token string) string {
	target, err := url.Parse(appBaseURL)
	if err != nil {
		return ""
	}
	target.Path = "/auth/reset-password"
	target.RawPath = ""
	target.RawQuery = url.Values{"token": {token}}.Encode()
	target.Fragment = ""
	return target.String()
}

func passwordResetEmail(recipient, resetURL, token string) mailer.EmailMessage {
	escapedURL := html.EscapeString(resetURL)
	return mailer.EmailMessage{
		To:      recipient,
		Subject: "Reset your Universal Curriculum password",
		Text: fmt.Sprintf(
			"We received a request to reset your Universal Curriculum password.\n\n"+
				"Choose a new password:\n%s\n\n"+
				"This link expires in one hour. If you did not request this change, you can ignore this email.",
			resetURL,
		),
		HTML: fmt.Sprintf(
			"<p>We received a request to reset your Universal Curriculum password.</p>"+
				"<p><a href=\"%s\">Choose a new password</a></p>"+
				"<p>This link expires in one hour. If you did not request this change, you can ignore this email.</p>",
			escapedURL,
		),
		IdempotencyKey: emailIdempotencyKey("password-reset", token),
	}
}

func emailIdempotencyKey(kind, token string) string {
	hash := sha256.Sum256([]byte(token))
	return kind + "/" + hex.EncodeToString(hash[:])
}
