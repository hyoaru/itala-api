package ledger

import (
	"context"
	"time"

	account "github.com/hyoaru/itala-api/internal/features/account"
	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	service "github.com/hyoaru/itala-api/internal/features/ledger/application/service"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
	"github.com/hyoaru/itala-api/internal/shared/domain/valueobject"
)

type RecordTransactionPosting struct {
	AccountID string
	Amount    valueobject.Decimal
}

type RecordTransactionRequest struct {
	UserID         string
	Description    string
	OccurredAt     string
	Postings       []RecordTransactionPosting
	IdempotencyKey string
}

type RecordTransactionResponse struct {
	ID                  string
	Description         string
	OccurredAt          time.Time
	DisplayAmount       valueobject.Decimal
	DisplayAccountID    string
	DisplayKind         entity.DisplayKind
	DisplayAccountCount int
}

type RecordTransaction struct {
	ledger *service.Ledger
}

func NewRecordTransaction(
	transactionRepository port.TransactionRepository,
	unitOfWork port.LedgerUnitOfWork,
	accountRepository account.AccountRepository,
) *RecordTransaction {
	return &RecordTransaction{
		ledger: service.NewLedger(transactionRepository, unitOfWork, accountRepository),
	}
}

func (u *RecordTransaction) Execute(ctx context.Context, request RecordTransactionRequest) (RecordTransactionResponse, error) {
	postings := make([]service.PostingInput, 0, len(request.Postings))
	for _, posting := range request.Postings {
		postings = append(postings, service.PostingInput{
			AccountID: posting.AccountID,
			Amount:    posting.Amount,
		})
	}

	result, err := u.ledger.Record(ctx, service.RecordInput{
		UserID:         request.UserID,
		Description:    request.Description,
		OccurredAt:     request.OccurredAt,
		Postings:       postings,
		IdempotencyKey: request.IdempotencyKey,
	})
	if err != nil {
		return RecordTransactionResponse{}, err
	}

	return RecordTransactionResponse{
		ID:                  result.ID,
		Description:         result.Description,
		OccurredAt:          result.OccurredAt,
		DisplayAmount:       result.DisplayAmount,
		DisplayAccountID:    result.DisplayAccountID,
		DisplayKind:         result.DisplayKind,
		DisplayAccountCount: result.DisplayAccountCount,
	}, nil
}
