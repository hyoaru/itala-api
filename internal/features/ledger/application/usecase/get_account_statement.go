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

type GetAccountStatementResponse struct {
	Entries    []entity.AccountStatementEntry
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

	return GetAccountStatementResponse{
		Entries:    page.Entries,
		NextCursor: page.NextCursor,
	}, nil
}
