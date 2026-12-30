package ledger

import (
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
	"github.com/hyoaru/itala-api/internal/shared/domain/valueobject"
)

type TransactionDetail struct {
	Transaction entity.Transaction
	Postings    []entity.Posting
}

type BalanceDelta struct {
	AccountID string
	Amount    valueobject.Decimal
}

type LedgerPlan struct {
	UserID           string
	Transaction      entity.Transaction
	Postings         []entity.Posting
	Summary          entity.TransactionSummary
	StatementEntries []entity.AccountStatementEntry
	BalanceDeltas    []BalanceDelta
	Idempotency      IdempotencyRecord
}
