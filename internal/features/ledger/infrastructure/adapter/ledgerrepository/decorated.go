package ledger

import (
	"context"
	"time"

	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

type DecoratedTransactionRepository struct {
	inner port.TransactionRepository
}

func NewDecoratedTransactionRepository(inner port.TransactionRepository) *DecoratedTransactionRepository {
	logging := NewLoggingTransactionRepository(inner)
	retry := NewRetryTransactionRepository(logging, 5, 100*time.Millisecond, 2*time.Second)
	return &DecoratedTransactionRepository{inner: retry}
}

func (r *DecoratedTransactionRepository) FindIdempotencyResult(ctx context.Context, keyHash string) (port.IdempotencyRecord, error) {
	return r.inner.FindIdempotencyResult(ctx, keyHash)
}

func (r *DecoratedTransactionRepository) FindOne(
	ctx context.Context,
	userID string,
	id string,
	occurredAt time.Time,
) (port.TransactionDetail, error) {
	return r.inner.FindOne(ctx, userID, id, occurredAt)
}

func (r *DecoratedTransactionRepository) FindSummary(
	ctx context.Context,
	userID string,
	id string,
	occurredAt time.Time,
) (entity.TransactionSummary, error) {
	return r.inner.FindSummary(ctx, userID, id, occurredAt)
}

func (r *DecoratedTransactionRepository) ListSummaries(
	ctx context.Context,
	userID string,
	page port.TransactionSummaryQuery,
) (port.TransactionSummaryPage, error) {
	return r.inner.ListSummaries(ctx, userID, page)
}

func (r *DecoratedTransactionRepository) ListStatementEntries(
	ctx context.Context,
	userID string,
	accountID string,
	page port.StatementEntryQuery,
) (port.StatementEntryPage, error) {
	return r.inner.ListStatementEntries(ctx, userID, accountID, page)
}

func (r *DecoratedTransactionRepository) ListReversedEntries(
	ctx context.Context,
	userID string,
	page port.ReversedEntryQuery,
) (port.ReversedEntryPage, error) {
	return r.inner.ListReversedEntries(ctx, userID, page)
}

type DecoratedBalanceRepository struct {
	inner port.BalanceRepository
}

func NewDecoratedBalanceRepository(inner port.BalanceRepository) *DecoratedBalanceRepository {
	logging := NewLoggingBalanceRepository(inner)
	retry := NewRetryBalanceRepository(logging, 5, 100*time.Millisecond, 2*time.Second)
	return &DecoratedBalanceRepository{inner: retry}
}

func (r *DecoratedBalanceRepository) FindOne(ctx context.Context, userID string, accountID string) (entity.Balance, error) {
	return r.inner.FindOne(ctx, userID, accountID)
}

func (r *DecoratedBalanceRepository) FindMany(
	ctx context.Context,
	userID string,
	accountIDs []string,
) (map[string]entity.Balance, error) {
	return r.inner.FindMany(ctx, userID, accountIDs)
}

type DecoratedUnitOfWork struct {
	inner port.LedgerUnitOfWork
}

func NewDecoratedUnitOfWork(inner port.LedgerUnitOfWork) *DecoratedUnitOfWork {
	logging := NewLoggingUnitOfWork(inner)
	retry := NewRetryUnitOfWork(logging, 5, 100*time.Millisecond, 2*time.Second)
	return &DecoratedUnitOfWork{inner: retry}
}

func (u *DecoratedUnitOfWork) Commit(ctx context.Context, plan port.LedgerPlan) error {
	return u.inner.Commit(ctx, plan)
}
