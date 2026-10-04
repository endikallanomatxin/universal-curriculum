package identity

import (
	"errors"
	"testing"
)

func TestRegisterLocalUserValidatesBeforePersistence(t *testing.T) {
	for _, test := range []struct {
		name     string
		fullName string
		email    string
		password string
		wantErr  error
	}{
		{name: "name", email: "student@example.com", password: "long-enough-password", wantErr: ErrFullNameRequired},
		{name: "email", fullName: "Student", email: "invalid", password: "long-enough-password", wantErr: ErrInvalidEmail},
		{name: "password", fullName: "Student", email: "student@example.com", password: "short", wantErr: ErrPasswordTooShort},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := RegisterLocalUser(nil, test.fullName, test.email, test.password); !errors.Is(err, test.wantErr) {
				t.Fatalf("RegisterLocalUser() error = %v, want %v", err, test.wantErr)
			}
		})
	}
}
