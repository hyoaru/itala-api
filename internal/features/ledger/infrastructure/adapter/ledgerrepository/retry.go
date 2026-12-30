package ledger

import (
	"context"
	"errors"
	"math"
	"time"

	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

type RetryTransactionRepository struct {
	inner       port.TransactionRepository
	maxAttempts int8
	delay       time.Duration
	maxDelay    time.Duration
}

func NewRetryTransactionRepository(
	inner port.TransactionRepository,
	maxAttempts int8,
	delay time.Duration,
	maxDelay time.Duration,
) *RetryTransactionRepository {
	return &RetryTransactionRepository{inner: inner, maxAttempts: maxAttempts, delay: delay, maxDelay: maxDelay}
}

func (r *RetryTransactionRepository) FindIdempotencyResult(ctx context.Context, keyHash string) (port.IdempotencyRecord, error) {
	var result port.IdempotencyRecord
	err := run(ctx, r.maxAttempts, r.delay, r.maxDelay, func() error {
		var err error
		result, err = r.inner.FindIdempotencyResult(ctx, keyHash)
		return err
	})
	if err != nil {
		return port.IdempotencyRecord{}, err
	}
	return result, nil
}

func (r *RetryTransactionRepository) FindOne(
	ctx context.Context,
	userID string,
	id string,
	occurredAt time.Time,
) (port.TransactionDetail, error) {
	var result port.TransactionDetail
	err := run(ctx, r.maxAttempts, r.delay, r.maxDelay, func() error {
		var err error
		result, err = r.inner.FindOne(ctx, userID, id, occurredAt)
		return err
	})
	if err != nil {
		return port.TransactionDetail{}, err
	}
	return result, nil
}

func (r *RetryTransactionRepository) FindSummary(
	ctx context.Context,
	userID string,
	id string,
	occurredAt time.Time,
) (entity.TransactionSummary, error) {
	var result entity.TransactionSummary
	err := run(ctx, r.maxAttempts, r.delay, r.maxDelay, func() error {
		var err error
		result, err = r.inner.FindSummary(ctx, userID, id, occurredAt)
		return err
	})
	if err != nil {
		return entity.TransactionSummary{}, err
	}
	return result, nil
}

func (r *RetryTransactionRepository) ListSummaries(
	ctx context.Context,
	userID string,
	page port.TransactionSummaryQuery,
) (port.TransactionSummaryPage, error) {
	var result port.TransactionSummaryPage
	err := run(ctx, r.maxAttempts, r.delay, r.maxDelay, func() error {
		var err error
		result, err = r.inner.ListSummaries(ctx, userID, page)
		return err
	})
	if err != nil {
		return port.TransactionSummaryPage{}, err
	}
	return result, nil
}

func (r *RetryTransactionRepository) ListStatementEntries(
	ctx context.Context,
	userID string,
	accountID string,
	page port.StatementEntryQuery,
) (port.StatementEntryPage, error) {
	var result port.StatementEntryPage
	err := run(ctx, r.maxAttempts, r.delay, r.maxDelay, func() error {
		var err error
		result, err = r.inner.ListStatementEntries(ctx, userID, accountID, page)
		return err
	})
	if err != nil {
		return port.StatementEntryPage{}, err
	}
	return result, nil
}

func (r *RetryTransactionRepository) ListReversedEntries(
	ctx context.Context,
	userID string,
	page port.ReversedEntryQuery,
) (port.ReversedEntryPage, error) {
	var result port.ReversedEntryPage
	err := run(ctx, r.maxAttempts, r.delay, r.maxDelay, func() error {
		var err error
		result, err = r.inner.ListReversedEntries(ctx, userID, page)
		return err
	})
	if err != nil {
		return port.ReversedEntryPage{}, err
	}
	return result, nil
}

type RetryBalanceRepository struct {
	inner       port.BalanceRepository
	maxAttempts int8
	delay       time.Duration
	maxDelay    time.Duration
}

func NewRetryBalanceRepository(
	inner port.BalanceRepository,
	maxAttempts int8,
	delay time.Duration,
	maxDelay time.Duration,
) *RetryBalanceRepository {
	return &RetryBalanceRepository{inner: inner, maxAttempts: maxAttempts, delay: delay, maxDelay: maxDelay}
}

func (r *RetryBalanceRepository) FindOne(ctx context.Context, userID string, accountID string) (entity.Balance, error) {
	var result entity.Balance
	err := run(ctx, r.maxAttempts, r.delay, r.maxDelay, func() error {
		var err error
		result, err = r.inner.FindOne(ctx, userID, accountID)
		return err
	})
	if err != nil {
		return entity.Balance{}, err
	}
	return result, nil
}

func (r *RetryBalanceRepository) FindMany(
	ctx context.Context,
	userID string,
	accountIDs []string,
) (map[string]entity.Balance, error) {
	var result map[string]entity.Balance
	err := run(ctx, r.maxAttempts, r.delay, r.maxDelay, func() error {
		var err error
		result, err = r.inner.FindMany(ctx, userID, accountIDs)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

type RetryUnitOfWork struct {
	inner       port.LedgerUnitOfWork
	maxAttempts int8
	delay       time.Duration
	maxDelay    time.Duration
}

func NewRetryUnitOfWork(
	inner port.LedgerUnitOfWork,
	maxAttempts int8,
	delay time.Duration,
	maxDelay time.Duration,
) *RetryUnitOfWork {
	return &RetryUnitOfWork{inner: inner, maxAttempts: maxAttempts, delay: delay, maxDelay: maxDelay}
}

func (u *RetryUnitOfWork) Commit(ctx context.Context, plan port.LedgerPlan) error {
	return run(ctx, u.maxAttempts, u.delay, u.maxDelay, func() error {
		return u.inner.Commit(ctx, plan)
	})
}

func isRetryable(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}

	return !errors.Is(err, port.ErrTransactionNotFound) &&
		!errors.Is(err, port.ErrIdempotencyNotFound) &&
		!errors.Is(err, port.ErrIdempotencyMismatch) &&
		!errors.Is(err, port.ErrConditionFailed) &&
		!errors.Is(err, port.ErrBalanceNotFound) &&
		!errors.Is(err, port.ErrInvalidCursor)
}

func run(
	ctx context.Context,
	maxAttempts int8,
	delay time.Duration,
	maxDelay time.Duration,
	operation func() error,
) error {
	var err error
	for attempt := int8(0); attempt < maxAttempts; attempt++ {
		if err = operation(); err == nil {
			return nil
		}

		if !isRetryable(err) {
			return err
		}

		if attempt == maxAttempts-1 {
			break
		}

		if err = sleep(ctx, backoff(attempt, delay, maxDelay)); err != nil {
			return err
		}
	}

	return err
}

func backoff(attempt int8, delay time.Duration, maxDelay time.Duration) time.Duration {
	wait := delay * time.Duration(math.Pow(2, float64(attempt)))
	if wait > maxDelay {
		return maxDelay
	}
	return wait
}

func sleep(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
