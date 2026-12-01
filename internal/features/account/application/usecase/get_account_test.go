package account

import (
	"context"
	"errors"
	"testing"

	accountrepository "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

func TestGetAccount_Execute(t *testing.T) {
	t.Run("returns account", func(t *testing.T) {
		repository := &fakeAccountRepository{
			findOne: func(ctx context.Context, userID string, id string) (entity.Account, error) {
				if userID != "user-1" || id != "account-1" {
					t.Errorf("got user %v id %v, want user-1 account-1", userID, id)
				}

				return entity.Account{ID: id, Name: "Cash", Type: entity.AccountTypeAsset}, nil
			},
		}

		result, err := NewGetAccount(repository).Execute(context.Background(), GetAccountRequest{
			UserID: "user-1",
			ID:     "account-1",
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if result.ID != "account-1" {
			t.Errorf("got %v, want %v", result.ID, "account-1")
		}
	})

	t.Run("returns not found", func(t *testing.T) {
		repository := &fakeAccountRepository{
			findOne: func(ctx context.Context, userID string, id string) (entity.Account, error) {
				return entity.Account{}, accountrepository.ErrAccountNotFound
			},
		}

		_, err := NewGetAccount(repository).Execute(context.Background(), GetAccountRequest{
			UserID: "user-1",
			ID:     "missing",
		})

		if !errors.Is(err, accountrepository.ErrAccountNotFound) {
			t.Errorf("got %v, want %v", err, accountrepository.ErrAccountNotFound)
		}
	})
}
