package ledger

import "time"

type Transaction struct {
	ID                      string
	Description             string
	OccurredAt              time.Time
	CreatedAt               time.Time
	ReversedAt              *time.Time
	ReversedByTransactionID string
	ReversedByOccurredAt    *time.Time
	ReversesTransactionID   string
	ReversesOccurredAt      *time.Time
}
