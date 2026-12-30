package account

import (
	"errors"
	"strings"

	"golang.org/x/text/unicode/norm"
)

func NormalizeName(name string) string {
	return strings.ToLower(norm.NFKC.String(strings.TrimSpace(name)))
}

var ErrInvalidAccountName = errors.New("invalid account name")
