package entity

import (
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"
)

type Account struct {
	ID        string
	Name      string
	Type      AccountType
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt *time.Time
}

func NormalizeName(name string) string {
	return strings.ToLower(norm.NFKC.String(strings.TrimSpace(name)))
}
