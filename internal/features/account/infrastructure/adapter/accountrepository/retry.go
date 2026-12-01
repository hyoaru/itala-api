package account

import (
	"context"
	"errors"
	"math"
	"time"

	port "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

type RetryAccountRepository struct {
	inner       port.AccountRepository
	maxAttempts int8
	delay       time.Duration
	maxDelay    time.Duration
}

func NewRetryAccountRepository(
	inner port.AccountRepository,
	maxAttempts int8,
	delay time.Duration,
	maxDelay time.Duration,
) *RetryAccountRepository {
	return &RetryAccountRepository{inner: inner, maxAttempts: maxAttempts, delay: delay, maxDelay: maxDelay}
}

func isRetryable(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}

	if errors.Is(err, port.ErrAccountExists) ||
		errors.Is(err, port.ErrAccountNotFound) ||
		errors.Is(err, port.ErrAccountDeleted) ||
		errors.Is(err, port.ErrConcurrentModification) {
		return false
	}

	return true
}

func (r *RetryAccountRepository) backoff(attempt int8) time.Duration {
	delay := r.delay * time.Duration(math.Pow(2, float64(attempt)))
	if delay > r.maxDelay {
		return r.maxDelay
	}

	return delay
}

func (r *RetryAccountRepository) run(operation func() error) error {
	var err error
	for attempt := int8(0); attempt < r.maxAttempts; attempt++ {
		err = operation()
		if err == nil || !isRetryable(err) {
			return err
		}

		if attempt < r.maxAttempts-1 {
			time.Sleep(r.backoff(attempt))
		}
	}

	return err
}

func (r *RetryAccountRepository) Create(ctx context.Context, userID string, account entity.Account) error {
	return r.run(func() error {
		return r.inner.Create(ctx, userID, account)
	})
}

func (r *RetryAccountRepository) Find(
	ctx context.Context,
	userID string,
	query port.AccountQuery,
) (port.AccountPage, error) {
	var page port.AccountPage
	err := r.run(func() error {
		var err error
		page, err = r.inner.Find(ctx, userID, query)
		return err
	})

	return page, err
}

func (r *RetryAccountRepository) FindOne(ctx context.Context, userID string, id string) (entity.Account, error) {
	var account entity.Account
	err := r.run(func() error {
		var err error
		account, err = r.inner.FindOne(ctx, userID, id)
		return err
	})

	return account, err
}

func (r *RetryAccountRepository) Rename(
	ctx context.Context,
	userID string,
	id string,
	name string,
	updatedAt time.Time,
) error {
	return r.run(func() error {
		return r.inner.Rename(ctx, userID, id, name, updatedAt)
	})
}

func (r *RetryAccountRepository) Delete(ctx context.Context, userID string, id string, deletedAt time.Time) error {
	return r.run(func() error {
		return r.inner.Delete(ctx, userID, id, deletedAt)
	})
}
