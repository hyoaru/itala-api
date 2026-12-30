package account

import (
	"context"

	valueobject "github.com/hyoaru/itala-api/internal/shared/domain/valueobject"
)

type adjustBalanceRepository interface {
	AdjustBalance(ctx context.Context, userID string, accountID string, idempotencyKey string, delta valueobject.Decimal) error
}
