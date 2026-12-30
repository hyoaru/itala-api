package ledger

import "errors"

var (
	ErrTransactionNotFound = errors.New("transaction not found")
	ErrIdempotencyNotFound = errors.New("idempotency result not found")
	ErrIdempotencyMismatch = errors.New("idempotency key conflict")
	ErrConditionFailed     = errors.New("condition failed")
	ErrBalanceNotFound     = errors.New("balance not found")
	ErrInvalidCursor       = errors.New("invalid cursor")
)
