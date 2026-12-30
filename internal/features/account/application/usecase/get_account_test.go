package account

import (
	"context"
	"errors"
	"testing"
	"time"

	accountrepository "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

func TestGetAccount_Execute(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	account := entity.Account{
		ID:        "account-1",
		Name:      "Cash",
		Type:      entity.AccountTypeAsset,
		Icon:      entity.AccountIconCash,
		CreatedAt: now,
		UpdatedAt: now,
	}

	t.Run("returns account", func(t *testing.T) {
		repository := newFakeAccountRepository()
		repository.seedAccount("user-1", account)

		useCase := NewGetAccount(repository)

		got, err := useCase.Execute(context.Background(), GetAccountRequest{UserID: "user-1", ID: "account-1"})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if want := GetAccountResponse(account); got != want {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("missing account", func(t *testing.T) {
		repository := newFakeAccountRepository()
		useCase := NewGetAccount(repository)

		_, err := useCase.Execute(context.Background(), GetAccountRequest{UserID: "user-1", ID: "missing"})

		if !errors.Is(err, accountrepository.ErrAccountNotFound) {
			t.Errorf("got %v, want %v", err, accountrepository.ErrAccountNotFound)
		}
	})

	t.Run("deleted account hidden", func(t *testing.T) {
		repository := newFakeAccountRepository()
		repository.seedAccount("user-1", account)
		if err := repository.Delete(context.Background(), "user-1", "account-1"); err != nil {
			t.Fatalf("delete account: %v", err)
		}

		useCase := NewGetAccount(repository)

		_, err := useCase.Execute(context.Background(), GetAccountRequest{UserID: "user-1", ID: "account-1"})

		if !errors.Is(err, accountrepository.ErrAccountNotFound) {
			t.Errorf("got %v, want %v", err, accountrepository.ErrAccountNotFound)
		}
	})

	t.Run("repository error propagates", func(t *testing.T) {
		boom := errors.New("boom")
		repository := newFakeAccountRepository()
		repository.findOneErr = boom
		useCase := NewGetAccount(repository)

		got, err := useCase.Execute(context.Background(), GetAccountRequest{UserID: "user-1", ID: "account-1"})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}

		if got != (GetAccountResponse{}) {
			t.Errorf("got %v, want %v", got, GetAccountResponse{})
		}
	})

	t.Run("writes expected request", func(t *testing.T) {
		var capturedUserID string
		var capturedID string
		repository := &fakeAccountRepository{
			findOne: func(ctx context.Context, userID string, id string) (entity.Account, error) {
				capturedUserID = userID
				capturedID = id
				return entity.Account{}, nil
			},
		}
		useCase := NewGetAccount(repository)

		_, err := useCase.Execute(context.Background(), GetAccountRequest{UserID: "user-1", ID: "account-1"})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if capturedUserID != "user-1" {
			t.Errorf("got %v, want %v", capturedUserID, "user-1")
		}

		if capturedID != "account-1" {
			t.Errorf("got %v, want %v", capturedID, "account-1")
		}
	})
}
