package ledger

import (
	"context"

	account "github.com/hyoaru/itala-api/internal/features/account"
	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

type ListReversedEntriesRequest struct {
	UserID string
	Limit  int32
	Cursor *string
}

type ReversedRowItem struct {
	Row            entity.ReversedRow
	DisplayAccount *entity.DisplayAccount
}

type ListReversedEntriesResponse struct {
	Rows       []ReversedRowItem
	NextCursor *string
}

type ListReversedEntries struct {
	transactionRepository port.TransactionRepository
	accountRepository     account.AccountRepository
}

func NewListReversedEntries(
	transactionRepository port.TransactionRepository,
	accountRepository account.AccountRepository,
) *ListReversedEntries {
	return &ListReversedEntries{
		transactionRepository: transactionRepository,
		accountRepository:     accountRepository,
	}
}

func (u *ListReversedEntries) Execute(
	ctx context.Context,
	request ListReversedEntriesRequest,
) (ListReversedEntriesResponse, error) {
	if request.Limit < 1 || request.Limit > 40 {
		return ListReversedEntriesResponse{}, entity.ErrInvalidLimit
	}

	if request.Cursor != nil {
		if _, err := port.DecodeCursor(*request.Cursor); err != nil {
			return ListReversedEntriesResponse{}, err
		}
	}

	page, err := u.transactionRepository.ListReversedEntries(ctx, request.UserID, port.ReversedEntryQuery{
		Limit:  request.Limit,
		Cursor: request.Cursor,
	})
	if err != nil {
		return ListReversedEntriesResponse{}, err
	}

	rows := make([]entity.ReversedRow, 0, len(page.Entries)*2)
	for _, entry := range page.Entries {
		rows = append(rows, entry.Rows()...)
	}

	accountIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		accountIDs = append(accountIDs, row.DisplayAccountID)
	}

	displayAccounts, err := resolveDisplayAccounts(ctx, u.accountRepository, request.UserID, accountIDs)
	if err != nil {
		return ListReversedEntriesResponse{}, err
	}

	items := make([]ReversedRowItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, ReversedRowItem{
			Row:            row,
			DisplayAccount: displayAccounts[row.DisplayAccountID],
		})
	}

	return ListReversedEntriesResponse{
		Rows:       items,
		NextCursor: page.NextCursor,
	}, nil
}
