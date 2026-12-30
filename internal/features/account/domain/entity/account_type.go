package account

import "errors"

type AccountType string

const (
	AccountTypeAsset     AccountType = "asset"
	AccountTypeLiability AccountType = "liability"
	AccountTypeIncome    AccountType = "income"
	AccountTypeExpense   AccountType = "expense"
)

func ParseAccountType(value string) (AccountType, error) {
	accountType := AccountType(value)
	if !accountType.IsValid() {
		return "", ErrInvalidAccountType
	}

	return accountType, nil
}

func (t AccountType) IsValid() bool {
	switch t {
	case AccountTypeAsset, AccountTypeLiability, AccountTypeIncome, AccountTypeExpense:
		return true
	default:
		return false
	}
}

var ErrInvalidAccountType = errors.New("invalid account type")
