package ledger

import account "github.com/hyoaru/itala-api/internal/features/account"

type DisplayAccount struct {
	ID   string
	Name string
	Type account.AccountType
	Icon account.AccountIcon
}
