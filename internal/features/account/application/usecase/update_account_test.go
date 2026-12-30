package account

import (
	"context"
	"errors"
	"testing"
	"time"

	accountrepository "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

func TestUpdateAccount_Execute(t *testing.T) {
	newAccount := func() entity.Account {
		createdAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		return entity.Account{
			ID:        "account-1",
			Name:      "Cash",
			Type:      entity.AccountTypeAsset,
			Icon:      entity.AccountIconCash,
			CreatedAt: createdAt,
			UpdatedAt: createdAt,
		}
	}

	t.Run("updates name and icon and moves lock", func(t *testing.T) {
		repository := newFakeAccountRepository()
		account := newAccount()
		repository.seedAccount("user-1", account)
		useCase := NewUpdateAccount(repository)

		time.Sleep(time.Millisecond)
		got, err := useCase.Execute(context.Background(), UpdateAccountRequest{
			UserID: "user-1",
			ID:     account.ID,
			Name:   stringPointer("  Savings  "),
			Icon:   stringPointer("bank"),
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if got.Name != "Savings" {
			t.Errorf("got %v, want %v", got.Name, "Savings")
		}

		if got.Icon != entity.AccountIconBank {
			t.Errorf("got %v, want %v", got.Icon, entity.AccountIconBank)
		}

		if got.Type != account.Type {
			t.Errorf("got %v, want %v", got.Type, account.Type)
		}

		if !got.UpdatedAt.After(account.UpdatedAt) {
			t.Errorf("got %v, want after %v", got.UpdatedAt, account.UpdatedAt)
		}

		if _, ok := repository.locks[lockKey("user-1", "cash")]; ok {
			t.Error("got old lock present, want deleted")
		}

		if holder := repository.locks[lockKey("user-1", "savings")]; holder != account.ID {
			t.Errorf("got %v, want %v", holder, account.ID)
		}
	})

	t.Run("icon only skips lock writes", func(t *testing.T) {
		repository := newFakeAccountRepository()
		account := newAccount()
		repository.seedAccount("user-1", account)
		repository.lockWrites = nil
		useCase := NewUpdateAccount(repository)

		time.Sleep(time.Millisecond)
		got, err := useCase.Execute(context.Background(), UpdateAccountRequest{
			UserID: "user-1",
			ID:     account.ID,
			Icon:   stringPointer("receipt"),
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if got.Icon != entity.AccountIconReceipt {
			t.Errorf("got %v, want %v", got.Icon, entity.AccountIconReceipt)
		}

		if len(repository.lockWrites) != 0 {
			t.Errorf("got lock writes %v, want none", repository.lockWrites)
		}

		if !got.UpdatedAt.After(account.UpdatedAt) {
			t.Errorf("got %v, want after %v", got.UpdatedAt, account.UpdatedAt)
		}

		if holder := repository.locks[lockKey("user-1", "cash")]; holder != account.ID {
			t.Errorf("got %v, want %v", holder, account.ID)
		}
	})

	t.Run("clears icon with empty value", func(t *testing.T) {
		repository := newFakeAccountRepository()
		account := newAccount()
		repository.seedAccount("user-1", account)
		repository.lockWrites = nil
		useCase := NewUpdateAccount(repository)

		got, err := useCase.Execute(context.Background(), UpdateAccountRequest{
			UserID: "user-1",
			ID:     account.ID,
			Icon:   stringPointer(""),
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if got.Icon != "" {
			t.Errorf("got %v, want empty icon", got.Icon)
		}

		if len(repository.lockWrites) != 0 {
			t.Errorf("got lock writes %v, want none", repository.lockWrites)
		}
	})

	t.Run("same normalized name skips lock writes", func(t *testing.T) {
		repository := newFakeAccountRepository()
		account := newAccount()
		repository.seedAccount("user-1", account)
		repository.lockWrites = nil
		useCase := NewUpdateAccount(repository)

		got, err := useCase.Execute(context.Background(), UpdateAccountRequest{
			UserID: "user-1",
			ID:     account.ID,
			Name:   stringPointer("  Ｃａｓｈ  "),
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if got.Name != "Ｃａｓｈ" {
			t.Errorf("got %v, want %v", got.Name, "Ｃａｓｈ")
		}

		if len(repository.lockWrites) != 0 {
			t.Errorf("got lock writes %v, want none", repository.lockWrites)
		}

		if holder := repository.locks[lockKey("user-1", "cash")]; holder != account.ID {
			t.Errorf("got %v, want %v", holder, account.ID)
		}
	})

	t.Run("duplicate rename conflicts atomically", func(t *testing.T) {
		repository := newFakeAccountRepository()
		account := newAccount()
		other := newAccount()
		other.ID = "account-2"
		other.Name = "Groceries"
		other.Icon = ""
		repository.seedAccount("user-1", account)
		repository.seedAccount("user-1", other)
		useCase := NewUpdateAccount(repository)

		_, err := useCase.Execute(context.Background(), UpdateAccountRequest{
			UserID: "user-1",
			ID:     account.ID,
			Name:   stringPointer("  GROCERIES "),
		})

		if !errors.Is(err, accountrepository.ErrAccountExists) {
			t.Errorf("got %v, want %v", err, accountrepository.ErrAccountExists)
		}

		stored, err := repository.FindOne(context.Background(), "user-1", account.ID)
		if err != nil {
			t.Fatalf("find account: %v", err)
		}

		if stored.Name != "Cash" {
			t.Errorf("got %v, want %v", stored.Name, "Cash")
		}

		if holder := repository.locks[lockKey("user-1", "cash")]; holder != account.ID {
			t.Errorf("got %v, want %v", holder, account.ID)
		}
	})

	t.Run("missing account", func(t *testing.T) {
		repository := newFakeAccountRepository()
		useCase := NewUpdateAccount(repository)

		_, err := useCase.Execute(context.Background(), UpdateAccountRequest{
			UserID: "user-1",
			ID:     "missing",
			Name:   stringPointer("Savings"),
		})

		if !errors.Is(err, accountrepository.ErrAccountNotFound) {
			t.Errorf("got %v, want %v", err, accountrepository.ErrAccountNotFound)
		}
	})

	t.Run("deleted account", func(t *testing.T) {
		repository := newFakeAccountRepository()
		account := newAccount()
		repository.seedAccount("user-1", account)
		if err := repository.Delete(context.Background(), "user-1", account.ID); err != nil {
			t.Fatalf("delete account: %v", err)
		}

		useCase := NewUpdateAccount(repository)

		_, err := useCase.Execute(context.Background(), UpdateAccountRequest{
			UserID: "user-1",
			ID:     account.ID,
			Name:   stringPointer("Savings"),
		})

		if !errors.Is(err, accountrepository.ErrAccountNotFound) {
			t.Errorf("got %v, want %v", err, accountrepository.ErrAccountNotFound)
		}
	})

	t.Run("rejects empty update", func(t *testing.T) {
		repository := newFakeAccountRepository()
		useCase := NewUpdateAccount(repository)

		_, err := useCase.Execute(context.Background(), UpdateAccountRequest{
			UserID: "user-1",
			ID:     "account-1",
		})

		if !errors.Is(err, entity.ErrInvalidAccountUpdate) {
			t.Errorf("got %v, want %v", err, entity.ErrInvalidAccountUpdate)
		}
	})

	t.Run("rejects blank name", func(t *testing.T) {
		repository := newFakeAccountRepository()
		useCase := NewUpdateAccount(repository)

		_, err := useCase.Execute(context.Background(), UpdateAccountRequest{
			UserID: "user-1",
			ID:     "account-1",
			Name:   stringPointer("   "),
		})

		if !errors.Is(err, entity.ErrInvalidAccountName) {
			t.Errorf("got %v, want %v", err, entity.ErrInvalidAccountName)
		}
	})

	t.Run("rejects invalid icon", func(t *testing.T) {
		repository := newFakeAccountRepository()
		useCase := NewUpdateAccount(repository)

		_, err := useCase.Execute(context.Background(), UpdateAccountRequest{
			UserID: "user-1",
			ID:     "account-1",
			Icon:   stringPointer("star"),
		})

		if !errors.Is(err, entity.ErrInvalidAccountIcon) {
			t.Errorf("got %v, want %v", err, entity.ErrInvalidAccountIcon)
		}
	})

	t.Run("repository error propagates", func(t *testing.T) {
		boom := errors.New("boom")
		account := newAccount()
		repository := newFakeAccountRepository()
		repository.seedAccount("user-1", account)
		repository.updateErr = boom
		useCase := NewUpdateAccount(repository)

		got, err := useCase.Execute(context.Background(), UpdateAccountRequest{
			UserID: "user-1",
			ID:     account.ID,
			Name:   stringPointer("Savings"),
		})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}

		if got != (UpdateAccountResponse{}) {
			t.Errorf("got %v, want %v", got, UpdateAccountResponse{})
		}
	})
}
