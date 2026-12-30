package account

import (
	"errors"
	"time"
)

type Account struct {
	ID        string
	Name      string
	Type      AccountType
	Icon      AccountIcon
	DeletedAt *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

var ErrInvalidAccountUpdate = errors.New("invalid account update")
