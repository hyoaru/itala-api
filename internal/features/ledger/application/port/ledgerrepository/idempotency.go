package ledger

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

const OperationRecordTransaction = "record_transaction"

type IdempotencyRecord struct {
	KeyHash       string
	RequestHash   string
	TransactionID string
	CreatedAt     time.Time
}

func HashIdempotencyKey(userID string, operation string, key string) string {
	sum := sha256.Sum256([]byte(userID + "|" + operation + "|" + key))
	return hex.EncodeToString(sum[:])
}
