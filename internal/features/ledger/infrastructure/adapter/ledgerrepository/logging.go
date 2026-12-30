package ledger

import (
	"context"
	"time"

	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
	"github.com/hyoaru/itala-api/internal/shared/infrastructure/logger"
)

type LoggingTransactionRepository struct {
	inner port.TransactionRepository
}

func NewLoggingTransactionRepository(inner port.TransactionRepository) *LoggingTransactionRepository {
	return &LoggingTransactionRepository{inner: inner}
}

func (r *LoggingTransactionRepository) FindIdempotencyResult(ctx context.Context, keyHash string) (port.IdempotencyRecord, error) {
	logger.Debug("Finding idempotency result", "key", keyHash)

	result, err := r.inner.FindIdempotencyResult(ctx, keyHash)
	if err != nil {
		logger.Warn("Failed to find idempotency result", "error", err)
		return result, err
	}

	logger.Info("Idempotency result found", "transaction_id", result.TransactionID)
	return result, nil
}

func (r *LoggingTransactionRepository) FindOne(
	ctx context.Context,
	userID string,
	id string,
	occurredAt time.Time,
) (port.TransactionDetail, error) {
	logger.Debug("Finding transaction", "id", id)

	result, err := r.inner.FindOne(ctx, userID, id, occurredAt)
	if err != nil {
		logger.Warn("Failed to find transaction", "error", err)
		return result, err
	}

	logger.Info("Transaction found", "id", id)
	return result, nil
}

func (r *LoggingTransactionRepository) FindSummary(
	ctx context.Context,
	userID string,
	id string,
	occurredAt time.Time,
) (entity.TransactionSummary, error) {
	logger.Debug("Finding transaction summary", "id", id)

	result, err := r.inner.FindSummary(ctx, userID, id, occurredAt)
	if err != nil {
		logger.Warn("Failed to find transaction summary", "error", err)
		return result, err
	}

	logger.Info("Transaction summary found", "id", id)
	return result, nil
}

func (r *LoggingTransactionRepository) ListSummaries(
	ctx context.Context,
	userID string,
	page port.TransactionSummaryQuery,
) (port.TransactionSummaryPage, error) {
	logger.Debug("Listing transaction summaries", "limit", page.Limit)

	result, err := r.inner.ListSummaries(ctx, userID, page)
	if err != nil {
		logger.Warn("Failed to list transaction summaries", "error", err)
		return result, err
	}

	logger.Info("Transaction summaries listed", "count", len(result.Summaries))
	return result, nil
}

func (r *LoggingTransactionRepository) ListStatementEntries(
	ctx context.Context,
	userID string,
	accountID string,
	page port.StatementEntryQuery,
) (port.StatementEntryPage, error) {
	logger.Debug("Listing account statement entries", "account_id", accountID, "limit", page.Limit)

	result, err := r.inner.ListStatementEntries(ctx, userID, accountID, page)
	if err != nil {
		logger.Warn("Failed to list account statement entries", "error", err)
		return result, err
	}

	logger.Info("Account statement entries listed", "count", len(result.Entries))
	return result, nil
}

func (r *LoggingTransactionRepository) ListReversedEntries(
	ctx context.Context,
	userID string,
	page port.ReversedEntryQuery,
) (port.ReversedEntryPage, error) {
	logger.Debug("Listing reversed entries", "limit", page.Limit)

	result, err := r.inner.ListReversedEntries(ctx, userID, page)
	if err != nil {
		logger.Warn("Failed to list reversed entries", "error", err)
		return result, err
	}

	logger.Info("Reversed entries listed", "count", len(result.Entries))
	return result, nil
}

type LoggingBalanceRepository struct {
	inner port.BalanceRepository
}

func NewLoggingBalanceRepository(inner port.BalanceRepository) *LoggingBalanceRepository {
	return &LoggingBalanceRepository{inner: inner}
}

func (r *LoggingBalanceRepository) FindOne(ctx context.Context, userID string, accountID string) (entity.Balance, error) {
	logger.Debug("Finding balance", "account_id", accountID)

	result, err := r.inner.FindOne(ctx, userID, accountID)
	if err != nil {
		logger.Warn("Failed to find balance", "error", err)
		return result, err
	}

	logger.Info("Balance found", "account_id", accountID)
	return result, nil
}

func (r *LoggingBalanceRepository) FindMany(
	ctx context.Context,
	userID string,
	accountIDs []string,
) (map[string]entity.Balance, error) {
	logger.Debug("Finding balances", "count", len(accountIDs))

	result, err := r.inner.FindMany(ctx, userID, accountIDs)
	if err != nil {
		logger.Warn("Failed to find balances", "error", err)
		return result, err
	}

	logger.Info("Balances found", "count", len(result))
	return result, nil
}

type LoggingUnitOfWork struct {
	inner port.LedgerUnitOfWork
}

func NewLoggingUnitOfWork(inner port.LedgerUnitOfWork) *LoggingUnitOfWork {
	return &LoggingUnitOfWork{inner: inner}
}

func (u *LoggingUnitOfWork) Commit(ctx context.Context, plan port.LedgerPlan) error {
	logger.Debug("Committing ledger plan", "transaction_id", plan.Transaction.ID)

	if err := u.inner.Commit(ctx, plan); err != nil {
		logger.Warn("Failed to commit ledger plan", "error", err)
		return err
	}

	logger.Info("Ledger plan committed", "transaction_id", plan.Transaction.ID)
	return nil
}
