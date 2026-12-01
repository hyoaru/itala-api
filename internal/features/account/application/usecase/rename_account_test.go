package account

import (
	"context"
	"errors"
	"testing"
	"time"

	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

func TestRenameAccount_Execute(t *testing.T) {
	t.Run("trims name and passes timestamp", func(t *testing.T) {
		var capturedName string
		var capturedAt time.Time

		repository := &fakeAccountRepository{
			rename: func(ctx context.Context, userID string, id string, name string, updatedAt time.Time) error {
				if userID != "user-1" || id != "account-1" {
					t.Errorf("got user %v id %v, want user-1 account-1", userID, id)
				}

				capturedName = name
				capturedAt = updatedAt
				return nil
			},
		}

		_, err := NewRenameAccount(repository).Execute(context.Background(), RenameAccountRequest{
			UserID: "user-1",
			ID:     "account-1",
			Name:   "  Savings  ",
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if capturedName != "Savings" {
			t.Errorf("got %v, want %v", capturedName, "Savings")
		}

		if capturedAt.IsZero() {
			t.Error("got zero updated_at, want non-zero")
		}
	})

	t.Run("rejects blank name", func(t *testing.T) {
		repository := &fakeAccountRepository{}

		_, err := NewRenameAccount(repository).Execute(context.Background(), RenameAccountRequest{
			UserID: "user-1",
			ID:     "account-1",
			Name:   "  ",
		})

		if !errors.Is(err, ErrInvalidName) {
			t.Errorf("got %v, want %v", err, ErrInvalidName)
		}
	})

	t.Run("returns repository error", func(t *testing.T) {
		repository := &fakeAccountRepository{
			rename: func(ctx context.Context, userID string, id string, name string, updatedAt time.Time) error {
				return entity.ErrInvalidAccountType
			},
		}

		_, err := NewRenameAccount(repository).Execute(context.Background(), RenameAccountRequest{
			UserID: "user-1",
			ID:     "account-1",
			Name:   "Savings",
		})

		if !errors.Is(err, entity.ErrInvalidAccountType) {
			t.Errorf("got %v, want %v", err, entity.ErrInvalidAccountType)
		}
	})
}
