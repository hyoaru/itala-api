package ledger

import (
	"context"

	account "github.com/hyoaru/itala-api/internal/features/account"
	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

type GetTransactionRequest struct {
	UserID     string
	ID         string
	OccurredAt string
}

type TransactionPostingItem struct {
	Posting entity.Posting
	Account *entity.DisplayAccount
}

type GetTransactionResponse struct {
	Transaction entity.Transaction
	Postings    []TransactionPostingItem
}

type GetTransaction struct {
	transactionRepository port.TransactionRepository
	accountRepository     account.AccountRepository
}

func NewGetTransaction(
	transactionRepository port.TransactionRepository,
	accountRepository account.AccountRepository,
) *GetTransaction {
	return &GetTransaction{
		transactionRepository: transactionRepository,
		accountRepository:     accountRepository,
	}
}

func (u *GetTransaction) Execute(ctx context.Context, request GetTransactionRequest) (GetTransactionResponse, error) {
	occurredAt, err := entity.ParseOccurredAt(request.OccurredAt)
	if err != nil {
		return GetTransactionResponse{}, err
	}

	detail, err := u.transactionRepository.FindOne(ctx, request.UserID, request.ID, occurredAt)
	if err != nil {
		return GetTransactionResponse{}, err
	}

	accountIDs := make([]string, 0, len(detail.Postings))
	for _, posting := range detail.Postings {
		accountIDs = append(accountIDs, posting.AccountID)
	}

	displayAccounts, err := resolveDisplayAccounts(ctx, u.accountRepository, request.UserID, accountIDs)
	if err != nil {
		return GetTransactionResponse{}, err
	}

	postings := make([]TransactionPostingItem, 0, len(detail.Postings))
	for _, posting := range detail.Postings {
		postings = append(postings, TransactionPostingItem{
			Posting: posting,
			Account: displayAccounts[posting.AccountID],
		})
	}

	return GetTransactionResponse{
		Transaction: detail.Transaction,
		Postings:    postings,
	}, nil
}
