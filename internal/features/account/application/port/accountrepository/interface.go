package accountrepository

import (
	"context"
	"time"

	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

type AccountQuery struct {
	Limit  int32
	Name   *string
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
	Rename(ctx context.Context, userID string, id string, name string, updatedAt time.Time) error
	Delete(ctx context.Context, userID string, id string, deletedAt time.Time) error
}
