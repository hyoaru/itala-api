package account

import (
	"context"
	"errors"
	"testing"
	"time"

	accountrepository "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
)

func TestDeleteAccount_Execute(t *testing.T) {
	t.Run("passes id and timestamp", func(t *testing.T) {
		var capturedAt time.Time

		repository := &fakeAccountRepository{
			delete: func(ctx context.Context, userID string, id string, deletedAt time.Time) error {
				if userID != "user-1" || id != "account-1" {
					t.Errorf("got user %v id %v, want user-1 account-1", userID, id)
				}

				capturedAt = deletedAt
				return nil
			},
		}

		_, err := NewDeleteAccount(repository).Execute(context.Background(), DeleteAccountRequest{
			UserID: "user-1",
			ID:     "account-1",
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if capturedAt.IsZero() {
			t.Error("got zero deleted_at, want non-zero")
		}
	})

	t.Run("returns repository error", func(t *testing.T) {
		repository := &fakeAccountRepository{
			delete: func(ctx context.Context, userID string, id string, deletedAt time.Time) error {
				return accountrepository.ErrAccountNotFound
			},
		}

		_, err := NewDeleteAccount(repository).Execute(context.Background(), DeleteAccountRequest{
			UserID: "user-1",
			ID:     "missing",
		})

		if !errors.Is(err, accountrepository.ErrAccountNotFound) {
			t.Errorf("got %v, want %v", err, accountrepository.ErrAccountNotFound)
		}
	})
}
