package account

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	accountrepository "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

func TestCreateAccount_Execute(t *testing.T) {
	t.Run("writes expected account", func(t *testing.T) {
		var captured entity.Account

		repository := &fakeAccountRepository{
			create: func(ctx context.Context, userID string, account entity.Account) error {
				captured = account
				return nil
			},
		}

		result, err := NewCreateAccount(repository).Execute(context.Background(), CreateAccountRequest{
			UserID: "user-1",
			Name:   "  Cash  ",
			Type:   "asset",
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if _, err := uuid.Parse(result.ID); err != nil {
			t.Errorf("parse id: %v", err)
		}

		if result.Name != "Cash" {
			t.Errorf("got %v, want %v", result.Name, "Cash")
		}

		if result.Type != entity.AccountTypeAsset {
			t.Errorf("got %v, want %v", result.Type, entity.AccountTypeAsset)
		}

		if captured.ID != result.ID || captured.Name != result.Name || captured.Type != result.Type {
			t.Errorf("got %+v, want %+v", captured, result)
		}

		if captured.CreatedAt.IsZero() || !captured.CreatedAt.Equal(captured.UpdatedAt) {
			t.Errorf("got created %v updated %v, want equal and non-zero", captured.CreatedAt, captured.UpdatedAt)
		}

		if captured.DeletedAt != nil {
			t.Errorf("got %v, want %v", captured.DeletedAt, nil)
		}
	})

	t.Run("rejects blank name", func(t *testing.T) {
		repository := &fakeAccountRepository{}

		_, err := NewCreateAccount(repository).Execute(context.Background(), CreateAccountRequest{
			UserID: "user-1",
			Name:   "   ",
			Type:   "asset",
		})

		if !errors.Is(err, ErrInvalidName) {
			t.Errorf("got %v, want %v", err, ErrInvalidName)
		}
	})

	t.Run("rejects invalid type", func(t *testing.T) {
		repository := &fakeAccountRepository{}

		_, err := NewCreateAccount(repository).Execute(context.Background(), CreateAccountRequest{
			UserID: "user-1",
			Name:   "Cash",
			Type:   "ASSET",
		})

		if !errors.Is(err, entity.ErrInvalidAccountType) {
			t.Errorf("got %v, want %v", err, entity.ErrInvalidAccountType)
		}
	})

	t.Run("returns repository error", func(t *testing.T) {
		repository := &fakeAccountRepository{
			create: func(ctx context.Context, userID string, account entity.Account) error {
				return accountrepository.ErrAccountExists
			},
		}

		_, err := NewCreateAccount(repository).Execute(context.Background(), CreateAccountRequest{
			UserID: "user-1",
			Name:   "Cash",
			Type:   "asset",
		})

		if !errors.Is(err, accountrepository.ErrAccountExists) {
			t.Errorf("got %v, want %v", err, accountrepository.ErrAccountExists)
		}
	})
}
