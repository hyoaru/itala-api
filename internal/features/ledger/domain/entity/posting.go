package ledger

import "github.com/hyoaru/itala-api/internal/shared/domain/valueobject"

const (
	MinPostings = 2
	MaxPostings = 32
)

type Posting struct {
	ID            string
	TransactionID string
	AccountID     string
	Amount        valueobject.Decimal
}
