package ledger

import (
	"time"

	"github.com/hyoaru/itala-api/internal/shared/domain/valueobject"
)

const (
	ReversedRowTypeOriginal = "original"
	ReversedRowTypeReversal = "reversal"
	ReversalKind            = "reversal"
)

type ReversedEntry struct {
	OriginalID                  string
	OriginalOccurredAt          time.Time
	ReversalID                  string
	ReversalOccurredAt          time.Time
	Description                 string
	OriginalDisplayAmount       valueobject.Decimal
	OriginalDisplayAccountID    string
	OriginalDisplayKind         DisplayKind
	OriginalDisplayAccountCount int
	ReversalDisplayAmount       valueobject.Decimal
	ReversalDisplayAccountID    string
	ReversalKind                string
	ReversalDisplayAccountCount int
}

type ReversedRow struct {
	ID                      string
	TransactionID           string
	Description             string
	OccurredAt              time.Time
	DisplayAmount           valueobject.Decimal
	DisplayAccountID        string
	DisplayKind             DisplayKind
	DisplayAccountCount     int
	RowType                 string
	ReversedByTransactionID string
	ReversedByOccurredAt    *time.Time
	ReversesTransactionID   string
	ReversesOccurredAt      *time.Time
}

func (e ReversedEntry) Rows() []ReversedRow {
	reversedByOccurredAt := e.ReversalOccurredAt
	reversesOccurredAt := e.OriginalOccurredAt

	return []ReversedRow{
		{
			ID:                      e.OriginalID,
			TransactionID:           e.OriginalID,
			Description:             e.Description,
			OccurredAt:              e.OriginalOccurredAt,
			DisplayAmount:           e.OriginalDisplayAmount,
			DisplayAccountID:        e.OriginalDisplayAccountID,
			DisplayKind:             e.OriginalDisplayKind,
			DisplayAccountCount:     e.OriginalDisplayAccountCount,
			RowType:                 ReversedRowTypeOriginal,
			ReversedByTransactionID: e.ReversalID,
			ReversedByOccurredAt:    &reversedByOccurredAt,
		},
		{
			ID:                    e.ReversalID,
			TransactionID:         e.ReversalID,
			Description:           e.Description,
			OccurredAt:            e.ReversalOccurredAt,
			DisplayAmount:         e.ReversalDisplayAmount,
			DisplayAccountID:      e.ReversalDisplayAccountID,
			DisplayKind:           DisplayKind(e.ReversalKind),
			DisplayAccountCount:   e.ReversalDisplayAccountCount,
			RowType:               ReversedRowTypeReversal,
			ReversesTransactionID: e.OriginalID,
			ReversesOccurredAt:    &reversesOccurredAt,
		},
	}
}
