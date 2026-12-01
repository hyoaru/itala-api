package account

import (
	"context"
	"time"

	accountrepository "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

type fakeAccountRepository struct {
	accountrepository.AccountRepository
	create  func(ctx context.Context, userID string, account entity.Account) error
	find    func(ctx context.Context, userID string, query accountrepository.AccountQuery) (accountrepository.AccountPage, error)
	findOne func(ctx context.Context, userID string, id string) (entity.Account, error)
	rename  func(ctx context.Context, userID string, id string, name string, updatedAt time.Time) error
	delete  func(ctx context.Context, userID string, id string, deletedAt time.Time) error
}

func (f *fakeAccountRepository) Create(ctx context.Context, userID string, account entity.Account) error {
	return f.create(ctx, userID, account)
}

func (f *fakeAccountRepository) Find(
	ctx context.Context,
	userID string,
	query accountrepository.AccountQuery,
) (accountrepository.AccountPage, error) {
	return f.find(ctx, userID, query)
}

func (f *fakeAccountRepository) FindOne(ctx context.Context, userID string, id string) (entity.Account, error) {
	return f.findOne(ctx, userID, id)
}

func (f *fakeAccountRepository) Rename(
	ctx context.Context,
	userID string,
	id string,
	name string,
	updatedAt time.Time,
) error {
	return f.rename(ctx, userID, id, name, updatedAt)
}

func (f *fakeAccountRepository) Delete(ctx context.Context, userID string, id string, deletedAt time.Time) error {
	return f.delete(ctx, userID, id, deletedAt)
}
