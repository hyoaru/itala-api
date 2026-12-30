package ledger

import (
	"context"

	account "github.com/hyoaru/itala-api/internal/features/account"
	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

type ListActivityRequest struct {
	UserID string
	Limit  int32
	Cursor *string
}

type ActivityItem struct {
	Summary        entity.TransactionSummary
	DisplayAccount *entity.DisplayAccount
}

type ListActivityResponse struct {
	Items      []ActivityItem
	NextCursor *string
}

type ListActivity struct {
	transactionRepository port.TransactionRepository
	accountRepository     account.AccountRepository
}

func NewListActivity(
	transactionRepository port.TransactionRepository,
	accountRepository account.AccountRepository,
) *ListActivity {
	return &ListActivity{
		transactionRepository: transactionRepository,
		accountRepository:     accountRepository,
	}
}

func (u *ListActivity) Execute(ctx context.Context, request ListActivityRequest) (ListActivityResponse, error) {
	if request.Limit < 1 || request.Limit > 40 {
		return ListActivityResponse{}, entity.ErrInvalidLimit
	}

	if request.Cursor != nil {
		if _, err := port.DecodeCursor(*request.Cursor); err != nil {
			return ListActivityResponse{}, err
		}
	}

	page, err := u.transactionRepository.ListSummaries(ctx, request.UserID, port.TransactionSummaryQuery{
		Limit:  request.Limit,
		Cursor: request.Cursor,
	})
	if err != nil {
		return ListActivityResponse{}, err
	}

	accountIDs := make([]string, 0, len(page.Summaries))
	for _, summary := range page.Summaries {
		accountIDs = append(accountIDs, summary.DisplayAccountID)
	}

	displayAccounts, err := resolveDisplayAccounts(ctx, u.accountRepository, request.UserID, accountIDs)
	if err != nil {
		return ListActivityResponse{}, err
	}

	items := make([]ActivityItem, 0, len(page.Summaries))
	for _, summary := range page.Summaries {
		items = append(items, ActivityItem{
			Summary:        summary,
			DisplayAccount: displayAccounts[summary.DisplayAccountID],
		})
	}

	return ListActivityResponse{
		Items:      items,
		NextCursor: page.NextCursor,
	}, nil
}
