package identity

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

// A valid hash keeps unknown-user and wrong-password attempts on the same
// deliberately expensive comparison path.
var dummyPasswordHash = func() []byte {
	hash, err := bcrypt.GenerateFromPassword([]byte("not-a-real-password"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return hash
}()

func EnsureBootstrapAdmin(database *sql.DB, fullName, alias, email, password string) error {
	if email == "" && password == "" {
		return nil
	}
	if strings.TrimSpace(fullName) == "" {
		return errors.New("bootstrap administrator full name is required")
	}
	if err := ValidatePassword(password); err != nil {
		return err
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = CreateBootstrapAdmin(database, fullName, alias, email, passwordHash)
	return err
}

func RegisterLocalUser(database *sql.DB, fullName, email, password string) (*User, error) {
	fullName, email, passwordHash, err := prepareLocalRegistration(fullName, email, password)
	if err != nil {
		return nil, err
	}
	return CreateLocalUser(database, fullName, email, passwordHash)
}

func RegisterInvitedContributor(database *sql.DB, fullName, email, password, invitationToken string) (*User, error) {
	fullName, email, passwordHash, err := prepareLocalRegistration(fullName, email, password)
	if err != nil {
		return nil, err
	}
	tx, err := database.Begin()
	if err != nil {
		return nil, fmt.Errorf("begin invited contributor registration: %w", err)
	}
	defer tx.Rollback()
	user, err := CreateLocalUserInTransaction(tx, fullName, email, passwordHash)
	if err != nil {
		return nil, err
	}
	if err := AcceptContributorInvitationInTransaction(tx, invitationToken, user.ID); err != nil {
		return nil, err
	}
	user.IsContributor = true
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit invited contributor registration: %w", err)
	}
	return user, nil
}

func prepareLocalRegistration(fullName, email, password string) (string, string, []byte, error) {
	fullName = strings.TrimSpace(fullName)
	email = NormalizeEmail(email)
	if err := ValidateFullName(fullName); err != nil {
		return "", "", nil, err
	}
	if err := ValidateEmail(email); err != nil {
		return "", "", nil, err
	}
	if err := ValidatePassword(password); err != nil {
		return "", "", nil, err
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", "", nil, fmt.Errorf("hash local user password: %w", err)
	}
	return fullName, email, passwordHash, nil
}

func AuthenticateLocal(database *sql.DB, email, password string) (*User, error) {
	userID, passwordHash, err := GetLocalPasswordHash(database, email)
	if err != nil {
		return nil, err
	}
	if passwordHash == nil {
		passwordHash = dummyPasswordHash
	}
	valid := bcrypt.CompareHashAndPassword(passwordHash, []byte(password)) == nil
	if userID == 0 || !valid {
		return nil, ErrInvalidCredentials
	}
	user, err := GetUserByID(database, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrInvalidCredentials
	}
	return user, nil
}

// CreateLocalSession checks the current credential and creates a session under
// the same lock, so password recovery cannot leave an old-password login alive.
func CreateLocalSession(database *sql.DB, email, password string) (string, error) {
	tx, err := database.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var userID int64
	var passwordHash []byte
	err = tx.QueryRow(`SELECT user_id, password_hash FROM local_authentications WHERE email=$1 FOR SHARE`, NormalizeEmail(email)).Scan(&userID, &passwordHash)
	if errors.Is(err, sql.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(dummyPasswordHash, []byte(password))
		return "", ErrInvalidCredentials
	}
	if err != nil {
		return "", fmt.Errorf("lock login credential: %w", err)
	}
	if bcrypt.CompareHashAndPassword(passwordHash, []byte(password)) != nil {
		return "", ErrInvalidCredentials
	}
	token, err := createSession(tx, userID)
	if err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit login session: %w", err)
	}
	return token, nil
}
