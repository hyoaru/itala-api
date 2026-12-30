package account

import (
	"context"

	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

type AccountQuery struct {
	Limit  int32
	Cursor *string
}

type AccountPage struct {
	Accounts   []entity.Account
	NextCursor *string
}

type AccountRepository interface {
	Create(ctx context.Context, userID string, account entity.Account) error
	Find(ctx context.Context, userID string, query AccountQuery) (AccountPage, error)
	FindOne(ctx context.Context, userID string, id string) (entity.Account, error)
	FindByIDs(ctx context.Context, userID string, ids []string) (map[string]entity.Account, error)
	Update(ctx context.Context, userID string, account entity.Account) error
	Delete(ctx context.Context, userID string, id string) error
}
