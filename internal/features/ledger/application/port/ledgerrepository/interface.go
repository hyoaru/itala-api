package ledger

import (
	"context"
	"time"

	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

type TransactionRepository interface {
	FindIdempotencyResult(ctx context.Context, keyHash string) (IdempotencyRecord, error)
	FindOne(ctx context.Context, userID string, id string, occurredAt time.Time) (TransactionDetail, error)
	FindSummary(ctx context.Context, userID string, id string, occurredAt time.Time) (entity.TransactionSummary, error)
	ListSummaries(ctx context.Context, userID string, page TransactionSummaryQuery) (TransactionSummaryPage, error)
	ListStatementEntries(ctx context.Context, userID string, accountID string, page StatementEntryQuery) (StatementEntryPage, error)
	ListReversedEntries(ctx context.Context, userID string, page ReversedEntryQuery) (ReversedEntryPage, error)
}

type BalanceRepository interface {
	FindOne(ctx context.Context, userID string, accountID string) (entity.Balance, error)
	FindMany(ctx context.Context, userID string, accountIDs []string) (map[string]entity.Balance, error)
}

type LedgerUnitOfWork interface {
	Commit(ctx context.Context, plan LedgerPlan) error
}
