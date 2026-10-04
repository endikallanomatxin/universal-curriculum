package identity

import (
	"database/sql"
	"errors"
	"strings"
)

const MaximumAPITokenNameLength = 100

var (
	ErrAPITokenNameRequired = errors.New("API token name is required")
	ErrAPITokenNameTooLong  = errors.New("API token name is too long")
	ErrAPITokenNotFound     = errors.New("API token not found")
)

func CreateAPIToken(database *sql.DB, userID int64, name string) (*APIToken, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrAPITokenNameRequired
	}
	if len([]rune(name)) > MaximumAPITokenNameLength {
		return nil, ErrAPITokenNameTooLong
	}
	return insertAPIToken(database, userID, name)
}

func RevokeAPIToken(database *sql.DB, userID, tokenID int64) error {
	deleted, err := DeleteAPIToken(database, userID, tokenID)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrAPITokenNotFound
	}
	return nil
}
