package account

import "errors"

type AccountIcon string

const (
	AccountIconWallet    AccountIcon = "wallet"
	AccountIconCash      AccountIcon = "cash"
	AccountIconBank      AccountIcon = "bank"
	AccountIconCard      AccountIcon = "card"
	AccountIconBriefcase AccountIcon = "briefcase"
	AccountIconBasket    AccountIcon = "basket"
	AccountIconBus       AccountIcon = "bus"
	AccountIconHome      AccountIcon = "home"
	AccountIconReceipt   AccountIcon = "receipt"
	AccountIconTag       AccountIcon = "tag"
)

func ParseAccountIcon(value string) (AccountIcon, error) {
	if value == "" {
		return "", nil
	}

	icon := AccountIcon(value)
	if !icon.IsValid() {
		return "", ErrInvalidAccountIcon
	}

	return icon, nil
}

func (i AccountIcon) IsValid() bool {
	switch i {
	case AccountIconWallet,
		AccountIconCash,
		AccountIconBank,
		AccountIconCard,
		AccountIconBriefcase,
		AccountIconBasket,
		AccountIconBus,
		AccountIconHome,
		AccountIconReceipt,
		AccountIconTag:
		return true
	default:
		return false
	}
}

var ErrInvalidAccountIcon = errors.New("invalid account icon")
