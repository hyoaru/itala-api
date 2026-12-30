package ledger

import (
	"context"
	"sort"

	account "github.com/hyoaru/itala-api/internal/features/account"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

func resolveDisplayAccounts(
	ctx context.Context,
	accountRepository account.AccountRepository,
	userID string,
	accountIDs []string,
) (map[string]*entity.DisplayAccount, error) {
	seen := make(map[string]struct{}, len(accountIDs))
	uniqueIDs := make([]string, 0, len(accountIDs))
	for _, accountID := range accountIDs {
		if accountID == "" {
			continue
		}
		if _, exists := seen[accountID]; exists {
			continue
		}
		seen[accountID] = struct{}{}
		uniqueIDs = append(uniqueIDs, accountID)
	}
	sort.Strings(uniqueIDs)

	displayAccounts := make(map[string]*entity.DisplayAccount, len(uniqueIDs))
	if len(uniqueIDs) == 0 {
		return displayAccounts, nil
	}

	accounts, err := accountRepository.FindByIDs(ctx, userID, uniqueIDs)
	if err != nil {
		return nil, err
	}

	for id, found := range accounts {
		display := entity.DisplayAccount{
			ID:   found.ID,
			Name: found.Name,
			Type: found.Type,
			Icon: found.Icon,
		}
		displayAccounts[id] = &display
	}

	return displayAccounts, nil
}
