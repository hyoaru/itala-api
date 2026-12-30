package ledger

import (
	"context"

	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

type GetTransactionRequest struct {
	UserID     string
	ID         string
	OccurredAt string
}

type GetTransactionResponse struct {
	Transaction entity.Transaction
	Postings    []entity.Posting
}

type GetTransaction struct {
	transactionRepository port.TransactionRepository
}

func NewGetTransaction(transactionRepository port.TransactionRepository) *GetTransaction {
	return &GetTransaction{transactionRepository: transactionRepository}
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

	return GetTransactionResponse{
		Transaction: detail.Transaction,
		Postings:    detail.Postings,
	}, nil
}
