package account

import (
	"context"
	"time"

	port "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
	"github.com/hyoaru/itala-api/internal/shared/infrastructure/logger"
)

type LoggingAccountRepository struct {
	inner port.AccountRepository
}

func NewLoggingAccountRepository(inner port.AccountRepository) *LoggingAccountRepository {
	return &LoggingAccountRepository{inner: inner}
}

func (r *LoggingAccountRepository) Create(ctx context.Context, userID string, account entity.Account) error {
	logger.Debug("Creating account", "name", account.Name)

	if err := r.inner.Create(ctx, userID, account); err != nil {
		logger.Warn("Failed to create account", "error", err)
		return err
	}

	logger.Info("Account created", "id", account.ID)

	return nil
}

func (r *LoggingAccountRepository) Find(
	ctx context.Context,
	userID string,
	query port.AccountQuery,
) (port.AccountPage, error) {
	logger.Debug("Finding accounts", "query", query)

	result, err := r.inner.Find(ctx, userID, query)
	if err != nil {
		logger.Warn("Failed to find accounts", "error", err)
		return result, err
	}

	logger.Info("Accounts found", "count", len(result.Accounts))

	return result, nil
}

func (r *LoggingAccountRepository) FindOne(ctx context.Context, userID string, id string) (entity.Account, error) {
	logger.Debug("Finding account", "id", id)

	result, err := r.inner.FindOne(ctx, userID, id)
	if err != nil {
		logger.Warn("Failed to find account", "error", err)
		return result, err
	}

	logger.Info("Account found", "id", id)

	return result, nil
}

func (r *LoggingAccountRepository) Rename(
	ctx context.Context,
	userID string,
	id string,
	name string,
	updatedAt time.Time,
) error {
	logger.Debug("Renaming account", "id", id, "name", name)

	if err := r.inner.Rename(ctx, userID, id, name, updatedAt); err != nil {
		logger.Warn("Failed to rename account", "error", err)
		return err
	}

	logger.Info("Account renamed", "id", id)

	return nil
}

func (r *LoggingAccountRepository) Delete(ctx context.Context, userID string, id string, deletedAt time.Time) error {
	logger.Debug("Deleting account", "id", id)

	if err := r.inner.Delete(ctx, userID, id, deletedAt); err != nil {
		logger.Warn("Failed to delete account", "error", err)
		return err
	}

	logger.Info("Account deleted", "id", id)

	return nil
}
