package ledger

import (
	"time"

	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
	"github.com/hyoaru/itala-api/internal/shared/domain/valueobject"
)

type TransactionDetail struct {
	Transaction entity.Transaction
	Postings    []entity.Posting
}

type TransactionSummaryQuery struct {
	Limit  int32
	Cursor *string
}

type TransactionSummaryPage struct {
	Summaries  []entity.TransactionSummary
	NextCursor *string
}

type StatementEntryQuery struct {
	Limit  int32
	Cursor *string
}

type StatementEntryPage struct {
	Entries    []entity.AccountStatementEntry
	NextCursor *string
}

type ReversedEntryQuery struct {
	Limit  int32
	Cursor *string
}

type ReversedEntryPage struct {
	Entries    []entity.ReversedEntry
	NextCursor *string
}

type BalanceDelta struct {
	AccountID string
	Amount    valueobject.Decimal
}

type ReversalPlan struct {
	OriginalID         string
	OriginalOccurredAt time.Time
	ReversedAt         time.Time
	OriginalPostings   []entity.Posting
	ReversedEntry      entity.ReversedEntry
}

type LedgerPlan struct {
	UserID           string
	Transaction      entity.Transaction
	Postings         []entity.Posting
	Summary          entity.TransactionSummary
	StatementEntries []entity.AccountStatementEntry
	BalanceDeltas    []BalanceDelta
	Idempotency      IdempotencyRecord
	Reversal         *ReversalPlan
}
