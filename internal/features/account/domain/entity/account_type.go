package entity

import "errors"

type AccountType string

const (
	AccountTypeAsset     AccountType = "asset"
	AccountTypeLiability AccountType = "liability"
	AccountTypeIncome    AccountType = "income"
	AccountTypeExpense   AccountType = "expense"
)

var ErrInvalidAccountType = errors.New("invalid account type")

func ParseAccountType(value string) (AccountType, error) {
	switch AccountType(value) {
	case AccountTypeAsset, AccountTypeLiability, AccountTypeIncome, AccountTypeExpense:
		return AccountType(value), nil
	default:
		return "", ErrInvalidAccountType
	}
}

func (t AccountType) String() string {
	return string(t)
}
