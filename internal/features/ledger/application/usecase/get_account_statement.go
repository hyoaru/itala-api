package ledger

import (
	"context"

	account "github.com/hyoaru/itala-api/internal/features/account"
	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

type GetAccountStatementRequest struct {
	UserID    string
	AccountID string
	Limit     int32
	Cursor    *string
}

type StatementEntryItem struct {
	Entry   entity.AccountStatementEntry
	Account *entity.DisplayAccount
}

type GetAccountStatementResponse struct {
	Items      []StatementEntryItem
	NextCursor *string
}

type GetAccountStatement struct {
	transactionRepository port.TransactionRepository
	accountRepository     account.AccountRepository
}

func NewGetAccountStatement(
	transactionRepository port.TransactionRepository,
	accountRepository account.AccountRepository,
) *GetAccountStatement {
	return &GetAccountStatement{
		transactionRepository: transactionRepository,
		accountRepository:     accountRepository,
	}
}

func (u *GetAccountStatement) Execute(
	ctx context.Context,
	request GetAccountStatementRequest,
) (GetAccountStatementResponse, error) {
	if request.Limit < 1 || request.Limit > 40 {
		return GetAccountStatementResponse{}, entity.ErrInvalidLimit
	}

	if request.Cursor != nil {
		if _, err := port.DecodeCursor(*request.Cursor); err != nil {
			return GetAccountStatementResponse{}, err
		}
	}

	found, err := u.accountRepository.FindOne(ctx, request.UserID, request.AccountID)
	if err != nil {
		return GetAccountStatementResponse{}, err
	}
	if found.DeletedAt != nil {
		return GetAccountStatementResponse{}, account.ErrAccountDeleted
	}

	page, err := u.transactionRepository.ListStatementEntries(ctx, request.UserID, request.AccountID, port.StatementEntryQuery{
		Limit:  request.Limit,
		Cursor: request.Cursor,
	})
	if err != nil {
		return GetAccountStatementResponse{}, err
	}

	accountIDs := make([]string, 0, len(page.Entries))
	for _, entry := range page.Entries {
		accountIDs = append(accountIDs, entry.AccountID)
	}

	displayAccounts, err := resolveDisplayAccounts(ctx, u.accountRepository, request.UserID, accountIDs)
	if err != nil {
		return GetAccountStatementResponse{}, err
	}

	items := make([]StatementEntryItem, 0, len(page.Entries))
	for _, entry := range page.Entries {
		items = append(items, StatementEntryItem{
			Entry:   entry,
			Account: displayAccounts[entry.AccountID],
		})
	}

	return GetAccountStatementResponse{
		Items:      items,
		NextCursor: page.NextCursor,
	}, nil
}
