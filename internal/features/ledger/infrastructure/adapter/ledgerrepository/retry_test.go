package ledger

import (
	"context"
	"errors"
	"testing"
	"time"

	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
)

func TestIsRetryable(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "context canceled", err: context.Canceled, want: false},
		{name: "context deadline exceeded", err: context.DeadlineExceeded, want: false},
		{name: "transaction not found", err: port.ErrTransactionNotFound, want: false},
		{name: "idempotency not found", err: port.ErrIdempotencyNotFound, want: false},
		{name: "idempotency mismatch", err: port.ErrIdempotencyMismatch, want: false},
		{name: "condition failed", err: port.ErrConditionFailed, want: false},
		{name: "balance not found", err: port.ErrBalanceNotFound, want: false},
		{name: "invalid cursor", err: port.ErrInvalidCursor, want: false},
		{name: "generic error", err: errors.New("boom"), want: true},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := isRetryable(testCase.err); got != testCase.want {
				t.Errorf("got %v, want %v", got, testCase.want)
			}
		})
	}
}

func TestRun(t *testing.T) {
	t.Run("retries transient error then succeeds", func(t *testing.T) {
		calls := 0
		err := run(context.Background(), 3, time.Millisecond, 2*time.Millisecond, func() error {
			calls++
			if calls == 1 {
				return errors.New("boom")
			}
			return nil
		})

		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if calls != 2 {
			t.Errorf("got %d calls, want %d", calls, 2)
		}
	})

	t.Run("does not retry domain error", func(t *testing.T) {
		calls := 0
		err := run(context.Background(), 3, time.Millisecond, 2*time.Millisecond, func() error {
			calls++
			return port.ErrConditionFailed
		})

		if !errors.Is(err, port.ErrConditionFailed) {
			t.Errorf("got %v, want %v", err, port.ErrConditionFailed)
		}
		if calls != 1 {
			t.Errorf("got %d calls, want %d", calls, 1)
		}
	})

	t.Run("returns last error after exhausting attempts", func(t *testing.T) {
		calls := 0
		boom := errors.New("boom")
		err := run(context.Background(), 3, time.Millisecond, 2*time.Millisecond, func() error {
			calls++
			return boom
		})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
		if calls != 3 {
			t.Errorf("got %d calls, want %d", calls, 3)
		}
	})
}

func TestBackoff(t *testing.T) {
	if got := backoff(0, 100*time.Millisecond, 2*time.Second); got != 100*time.Millisecond {
		t.Errorf("got %v, want %v", got, 100*time.Millisecond)
	}
	if got := backoff(2, 100*time.Millisecond, 2*time.Second); got != 400*time.Millisecond {
		t.Errorf("got %v, want %v", got, 400*time.Millisecond)
	}
	if got := backoff(5, 100*time.Millisecond, 2*time.Second); got != 2*time.Second {
		t.Errorf("got %v, want %v", got, 2*time.Second)
	}
}
