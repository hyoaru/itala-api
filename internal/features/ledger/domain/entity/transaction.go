package ledger

import "time"

type Transaction struct {
	ID                      string
	Description             string
	OccurredAt              time.Time
	CreatedAt               time.Time
	ReversedAt              *time.Time
	ReversedByTransactionID string
}
