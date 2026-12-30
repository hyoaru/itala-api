package ledger

import (
	"context"

	account "github.com/hyoaru/itala-api/internal/features/account"
	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	"github.com/hyoaru/itala-api/internal/shared/domain/valueobject"
)

type DashboardItem struct {
	ID      string
	Name    string
	Type    account.AccountType
	Icon    account.AccountIcon
	Balance valueobject.Decimal
}

type GetDashboardRequest struct {
	UserID string
}

type GetDashboardResponse struct {
	Items []DashboardItem
}

type GetDashboard struct {
	accountRepository account.AccountRepository
	balanceRepository port.BalanceRepository
}

func NewGetDashboard(
	accountRepository account.AccountRepository,
	balanceRepository port.BalanceRepository,
) *GetDashboard {
	return &GetDashboard{
		accountRepository: accountRepository,
		balanceRepository: balanceRepository,
	}
}

func (u *GetDashboard) Execute(
	ctx context.Context,
	request GetDashboardRequest,
) (GetDashboardResponse, error) {
	accounts := make([]account.Account, 0)
	seenAccounts := make(map[string]struct{})
	var cursor *string

	for {
		page, err := u.accountRepository.Find(ctx, request.UserID, account.AccountQuery{Cursor: cursor})
		if err != nil {
			return GetDashboardResponse{}, err
		}

		for _, item := range page.Accounts {
			if item.DeletedAt != nil {
				continue
			}
			if _, exists := seenAccounts[item.ID]; exists {
				continue
			}
			seenAccounts[item.ID] = struct{}{}
			accounts = append(accounts, item)
		}

		if page.NextCursor == nil {
			break
		}
		cursor = page.NextCursor
	}

	if len(accounts) == 0 {
		return GetDashboardResponse{Items: []DashboardItem{}}, nil
	}

	accountIDs := make([]string, 0, len(accounts))
	for _, item := range accounts {
		accountIDs = append(accountIDs, item.ID)
	}

	balances, err := u.balanceRepository.FindMany(ctx, request.UserID, accountIDs)
	if err != nil {
		return GetDashboardResponse{}, err
	}

	zero, err := valueobject.NewDecimal("0")
	if err != nil {
		return GetDashboardResponse{}, err
	}

	items := make([]DashboardItem, 0, len(accounts))
	for _, item := range accounts {
		balance := zero
		if found, ok := balances[item.ID]; ok {
			balance = found.Balance
		}

		items = append(items, DashboardItem{
			ID:      item.ID,
			Name:    item.Name,
			Type:    item.Type,
			Icon:    item.Icon,
			Balance: balance,
		})
	}

	return GetDashboardResponse{Items: items}, nil
}
