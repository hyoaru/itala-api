package ledger

import (
	"context"
	"time"

	account "github.com/hyoaru/itala-api/internal/features/account"
	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	service "github.com/hyoaru/itala-api/internal/features/ledger/application/service"
)

type ReverseTransactionRequest struct {
	UserID             string
	ID                 string
	OriginalOccurredAt string
	OccurredAt         string
}

type ReverseTransactionResponse struct {
	ID         string
	OccurredAt time.Time
}

type ReverseTransaction struct {
	ledger *service.Ledger
}

func NewReverseTransaction(
	transactionRepository port.TransactionRepository,
	unitOfWork port.LedgerUnitOfWork,
	accountRepository account.AccountRepository,
) *ReverseTransaction {
	return &ReverseTransaction{
		ledger: service.NewLedger(transactionRepository, unitOfWork, accountRepository),
	}
}

func (u *ReverseTransaction) Execute(ctx context.Context, request ReverseTransactionRequest) (ReverseTransactionResponse, error) {
	result, err := u.ledger.Reverse(ctx, service.ReverseInput{
		UserID:             request.UserID,
		OriginalID:         request.ID,
		OriginalOccurredAt: request.OriginalOccurredAt,
		OccurredAt:         request.OccurredAt,
	})
	if err != nil {
		return ReverseTransactionResponse{}, err
	}

	return ReverseTransactionResponse{
		ID:         result.ID,
		OccurredAt: result.OccurredAt,
	}, nil
}
