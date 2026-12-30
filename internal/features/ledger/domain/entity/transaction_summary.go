package ledger

import (
	"time"

	"github.com/hyoaru/itala-api/internal/shared/domain/valueobject"
)

type TransactionSummary struct {
	ID                  string
	TransactionID       string
	Description         string
	OccurredAt          time.Time
	DisplayAmount       valueobject.Decimal
	DisplayAccountID    string
	DisplayKind         DisplayKind
	DisplayAccountCount int
}
