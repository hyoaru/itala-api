package ledger

import "errors"

var (
	ErrInvalidDescription    = errors.New("description is required")
	ErrInvalidOccurredAt     = errors.New("occurred_at must be an ISO 8601 date-time")
	ErrInvalidPostingCount   = errors.New("transaction must have between 2 and 32 postings")
	ErrInvalidPostingAccount = errors.New("posting account is required")
	ErrInvalidPostingAmount  = errors.New("posting amount must be non-zero")
	ErrInvalidPostingSum     = errors.New("posting amounts must sum to zero")
	ErrInvalidIdempotencyKey = errors.New("idempotency key is required")
	ErrInvalidLimit          = errors.New("limit must be between 1 and 40")
)
