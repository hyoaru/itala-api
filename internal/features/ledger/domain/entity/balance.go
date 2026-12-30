package ledger

import (
	"time"

	"github.com/hyoaru/itala-api/internal/shared/domain/valueobject"
)

type Balance struct {
	AccountID string
	Balance   valueobject.Decimal
	UpdatedAt time.Time
}
