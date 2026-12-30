package account

import (
	"context"
	"errors"
	"testing"
	"time"

	accountrepository "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

func TestListAccounts_Execute(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	live := entity.Account{
		ID:        "account-1",
		Name:      "Cash",
		Type:      entity.AccountTypeAsset,
		Icon:      entity.AccountIconCash,
		CreatedAt: now,
		UpdatedAt: now,
	}
	deletedAt := now
	deleted := entity.Account{
		ID:        "account-2",
		Name:      "Old",
		Type:      entity.AccountTypeExpense,
		CreatedAt: now,
		UpdatedAt: now,
		DeletedAt: &deletedAt,
	}

	t.Run("returns live accounts", func(t *testing.T) {
		repository := newFakeAccountRepository()
		repository.seedAccount("user-1", live)
		repository.seedAccount("user-1", deleted)
		repository.seedAccount("user-2", entity.Account{ID: "other", Name: "Other", Type: entity.AccountTypeAsset})

		useCase := NewListAccounts(repository)

		got, err := useCase.Execute(context.Background(), ListAccountsRequest{UserID: "user-1", Limit: 10})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(got.Accounts) != 1 {
			t.Fatalf("got %d accounts, want %d", len(got.Accounts), 1)
		}

		if got.Accounts[0].ID != "account-1" {
			t.Errorf("got %v, want %v", got.Accounts[0].ID, "account-1")
		}
	})

	t.Run("repository error propagates", func(t *testing.T) {
		boom := errors.New("boom")
		repository := newFakeAccountRepository()
		repository.findErr = boom
		useCase := NewListAccounts(repository)

		got, err := useCase.Execute(context.Background(), ListAccountsRequest{UserID: "user-1"})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}

		if len(got.Accounts) != 0 || got.NextCursor != nil {
			t.Errorf("got %v, want %v", got, ListAccountsResponse{})
		}
	})

	t.Run("writes expected query", func(t *testing.T) {
		var capturedUserID string
		var capturedQuery accountrepository.AccountQuery
		repository := &fakeAccountRepository{
			find: func(ctx context.Context, userID string, query accountrepository.AccountQuery) (accountrepository.AccountPage, error) {
				capturedUserID = userID
				capturedQuery = query
				return accountrepository.AccountPage{}, nil
			},
		}
		useCase := NewListAccounts(repository)
		cursor := "cursor-1"

		_, err := useCase.Execute(context.Background(), ListAccountsRequest{UserID: "user-1", Limit: 10, Cursor: &cursor})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if capturedUserID != "user-1" {
			t.Errorf("got %v, want %v", capturedUserID, "user-1")
		}

		if capturedQuery.Limit != 10 {
			t.Errorf("got %v, want %v", capturedQuery.Limit, 10)
		}

		if capturedQuery.Cursor == nil || *capturedQuery.Cursor != "cursor-1" {
			t.Errorf("got %v, want %v", capturedQuery.Cursor, "cursor-1")
		}
	})
}
