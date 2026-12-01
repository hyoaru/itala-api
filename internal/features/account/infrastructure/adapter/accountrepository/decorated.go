package account

import (
	"context"
	"time"

	port "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

type DecoratedAccountRepository struct {
	inner port.AccountRepository
}

func NewDecoratedAccountRepository(inner port.AccountRepository) *DecoratedAccountRepository {
	logging := NewLoggingAccountRepository(inner)
	retry := NewRetryAccountRepository(logging, 5, 100*time.Millisecond, 2*time.Second)
	return &DecoratedAccountRepository{inner: retry}
}

func (r *DecoratedAccountRepository) Create(ctx context.Context, userID string, account entity.Account) error {
	return r.inner.Create(ctx, userID, account)
}

func (r *DecoratedAccountRepository) Find(
	ctx context.Context,
	userID string,
	query port.AccountQuery,
) (port.AccountPage, error) {
	return r.inner.Find(ctx, userID, query)
}

func (r *DecoratedAccountRepository) FindOne(ctx context.Context, userID string, id string) (entity.Account, error) {
	return r.inner.FindOne(ctx, userID, id)
}

func (r *DecoratedAccountRepository) Rename(
	ctx context.Context,
	userID string,
	id string,
	name string,
	updatedAt time.Time,
) error {
	return r.inner.Rename(ctx, userID, id, name, updatedAt)
}

func (r *DecoratedAccountRepository) Delete(ctx context.Context, userID string, id string, deletedAt time.Time) error {
	return r.inner.Delete(ctx, userID, id, deletedAt)
}
