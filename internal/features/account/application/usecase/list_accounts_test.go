package account

import (
	"context"
	"testing"

	accountrepository "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

func TestListAccounts_Execute(t *testing.T) {
	name := "Cash"
	cursor := "next"

	repository := &fakeAccountRepository{
		find: func(ctx context.Context, userID string, query accountrepository.AccountQuery) (accountrepository.AccountPage, error) {
			if userID != "user-1" {
				t.Errorf("got %v, want %v", userID, "user-1")
			}

			if query.Limit != 10 {
				t.Errorf("got %v, want %v", query.Limit, 10)
			}

			if query.Name == nil || *query.Name != name {
				t.Errorf("got %v, want %v", query.Name, name)
			}

			if query.Cursor == nil || *query.Cursor != cursor {
				t.Errorf("got %v, want %v", query.Cursor, cursor)
			}

			return accountrepository.AccountPage{
				Accounts:   []entity.Account{{ID: "account-1", Name: "Cash"}},
				NextCursor: &cursor,
			}, nil
		},
	}

	result, err := NewListAccounts(repository).Execute(context.Background(), ListAccountsRequest{
		UserID: "user-1",
		Limit:  10,
		Name:   &name,
		Cursor: &cursor,
	})
	if err != nil {
		t.Fatalf("got %v, want %v", err, nil)
	}

	if len(result.Accounts) != 1 || result.Accounts[0].ID != "account-1" {
		t.Errorf("got %+v, want one account-1", result.Accounts)
	}

	if result.NextCursor == nil || *result.NextCursor != cursor {
		t.Errorf("got %v, want %v", result.NextCursor, cursor)
	}
}
