package account

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	accountrepository "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

func TestDeleteAccount_Execute(t *testing.T) {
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

	t.Run("tombstones account and keeps related data", func(t *testing.T) {
		repository := newFakeAccountRepository()
		account := newAccount()
		repository.seedAccount("user-1", account)
		repository.balances["BALANCE#account-1"] = "1250.00"
		repository.postings = []string{"posting-1", "posting-2"}
		repository.entries = []string{"entry-1", "entry-2"}
		useCase := NewDeleteAccount(repository)

		time.Sleep(time.Millisecond)
		if _, err := useCase.Execute(context.Background(), DeleteAccountRequest{UserID: "user-1", ID: account.ID}); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		stored, ok := repository.accounts[accountKey("user-1", account.ID)]
		if !ok {
			t.Fatal("got missing account item, want retained tombstone")
		}

		if stored.DeletedAt == nil {
			t.Fatal("got nil deleted_at, want non-nil")
		}

		if stored.CreatedAt != account.CreatedAt {
			t.Errorf("got %v, want %v", stored.CreatedAt, account.CreatedAt)
		}

		if stored.Type != account.Type || stored.Name != account.Name {
			t.Errorf("got %+v, want metadata preserved", stored)
		}

		if stored.UpdatedAt.IsZero() || stored.UpdatedAt.Before(account.UpdatedAt) {
			t.Errorf("got %v, want updated after %v", stored.UpdatedAt, account.UpdatedAt)
		}

		if _, ok := repository.locks[lockKey("user-1", account.Name)]; ok {
			t.Error("got name lock present, want deleted")
		}

		if repository.balances["BALANCE#account-1"] != "1250.00" {
			t.Errorf("got %v, want %v", repository.balances["BALANCE#account-1"], "1250.00")
		}

		if !reflect.DeepEqual(repository.postings, []string{"posting-1", "posting-2"}) {
			t.Errorf("got %v, want postings untouched", repository.postings)
		}

		if !reflect.DeepEqual(repository.entries, []string{"entry-1", "entry-2"}) {
			t.Errorf("got %v, want entries untouched", repository.entries)
		}
	})

	t.Run("get, list and update hide deleted account", func(t *testing.T) {
		repository := newFakeAccountRepository()
		account := newAccount()
		repository.seedAccount("user-1", account)
		deleteUseCase := NewDeleteAccount(repository)

		if _, err := deleteUseCase.Execute(context.Background(), DeleteAccountRequest{UserID: "user-1", ID: account.ID}); err != nil {
			t.Fatalf("delete account: %v", err)
		}

		getUseCase := NewGetAccount(repository)
		if _, err := getUseCase.Execute(context.Background(), GetAccountRequest{UserID: "user-1", ID: account.ID}); !errors.Is(err, accountrepository.ErrAccountNotFound) {
			t.Errorf("get: got %v, want %v", err, accountrepository.ErrAccountNotFound)
		}

		listUseCase := NewListAccounts(repository)
		page, err := listUseCase.Execute(context.Background(), ListAccountsRequest{UserID: "user-1"})
		if err != nil {
			t.Fatalf("list: got %v, want %v", err, nil)
		}
		if len(page.Accounts) != 0 {
			t.Errorf("list: got %d accounts, want %d", len(page.Accounts), 0)
		}

		updateUseCase := NewUpdateAccount(repository)
		if _, err := updateUseCase.Execute(context.Background(), UpdateAccountRequest{
			UserID: "user-1",
			ID:     account.ID,
			Name:   stringPointer("Savings"),
		}); !errors.Is(err, accountrepository.ErrAccountNotFound) {
			t.Errorf("update: got %v, want %v", err, accountrepository.ErrAccountNotFound)
		}
	})

	t.Run("second delete conflicts", func(t *testing.T) {
		repository := newFakeAccountRepository()
		account := newAccount()
		repository.seedAccount("user-1", account)
		useCase := NewDeleteAccount(repository)

		if _, err := useCase.Execute(context.Background(), DeleteAccountRequest{UserID: "user-1", ID: account.ID}); err != nil {
			t.Fatalf("first delete: got %v, want %v", err, nil)
		}

		_, err := useCase.Execute(context.Background(), DeleteAccountRequest{UserID: "user-1", ID: account.ID})

		if !errors.Is(err, accountrepository.ErrAccountDeleted) {
			t.Errorf("got %v, want %v", err, accountrepository.ErrAccountDeleted)
		}
	})

	t.Run("missing account", func(t *testing.T) {
		repository := newFakeAccountRepository()
		useCase := NewDeleteAccount(repository)

		_, err := useCase.Execute(context.Background(), DeleteAccountRequest{UserID: "user-1", ID: "missing"})

		if !errors.Is(err, accountrepository.ErrAccountNotFound) {
			t.Errorf("got %v, want %v", err, accountrepository.ErrAccountNotFound)
		}
	})

	t.Run("freed name is reusable", func(t *testing.T) {
		repository := newFakeAccountRepository()
		account := newAccount()
		repository.seedAccount("user-1", account)
		deleteUseCase := NewDeleteAccount(repository)

		if _, err := deleteUseCase.Execute(context.Background(), DeleteAccountRequest{UserID: "user-1", ID: account.ID}); err != nil {
			t.Fatalf("delete account: %v", err)
		}

		createUseCase := NewCreateAccount(repository)
		created, err := createUseCase.Execute(context.Background(), CreateAccountRequest{
			UserID: "user-1",
			Name:   "  CASH ",
			Type:   "asset",
		})
		if err != nil {
			t.Fatalf("create replacement: got %v, want %v", err, nil)
		}

		if created.ID == account.ID {
			t.Errorf("got same id %v, want new account", created.ID)
		}

		if holder := repository.locks[lockKey("user-1", "cash")]; holder != created.ID {
			t.Errorf("got lock holder %v, want %v", holder, created.ID)
		}
	})

	t.Run("repository error propagates", func(t *testing.T) {
		boom := errors.New("boom")
		repository := newFakeAccountRepository()
		repository.deleteErr = boom
		useCase := NewDeleteAccount(repository)

		_, err := useCase.Execute(context.Background(), DeleteAccountRequest{UserID: "user-1", ID: "account-1"})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}
