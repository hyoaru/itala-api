package ledger

import (
	"context"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	account "github.com/hyoaru/itala-api/internal/features/account"
	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

func TestGetAccountStatement_Execute(t *testing.T) {
	newestOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
	olderOccurredAt := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)

	newFixture := func() (*fakeAccountRepository, *fakeTransactionRepository) {
		accounts := newFakeAccountRepository()
		accounts.seed("user-1", account.Account{ID: "cash-id", Name: "Cash", Type: "asset", Icon: "cash"})
		accounts.seed("user-1", account.Account{ID: "groceries-id", Name: "Groceries", Type: "expense"})
		return accounts, newFakeTransactionRepository()
	}

	t.Run("returns empty account statement", func(t *testing.T) {
		accounts, repository := newFixture()
		repository.listStatementEntriesPage = port.StatementEntryPage{
			Entries: []entity.AccountStatementEntry{},
		}
		useCase := NewGetAccountStatement(repository, accounts)

		got, err := useCase.Execute(context.Background(), GetAccountStatementRequest{
			UserID:    "user-1",
			AccountID: "cash-id",
			Limit:     40,
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(got.Items) != 0 {
			t.Fatalf("got %d items, want %d", len(got.Items), 0)
		}
		if got.NextCursor != nil {
			t.Errorf("got cursor %v, want %v", got.NextCursor, nil)
		}
		if accounts.findOneCalls != 1 {
			t.Errorf("got %d account lookups, want %d", accounts.findOneCalls, 1)
		}
		if accounts.findOneUserID != "user-1" || accounts.findOneID != "cash-id" {
			t.Errorf("got account lookup user %q id %q", accounts.findOneUserID, accounts.findOneID)
		}
		if accounts.findByIDsCalls != 0 {
			t.Errorf("got %d metadata lookups, want %d", accounts.findByIDsCalls, 0)
		}
		if repository.listStatementEntriesCalls != 1 {
			t.Errorf("got %d list calls, want %d", repository.listStatementEntriesCalls, 1)
		}
	})

	t.Run("returns entries newest first with next cursor and account metadata", func(t *testing.T) {
		accounts, repository := newFixture()
		nextCursor := "next-cursor"
		repository.listStatementEntriesPage = port.StatementEntryPage{
			Entries: []entity.AccountStatementEntry{
				{
					ID:                    "entry-2",
					TransactionID:         "txn-2",
					AccountID:             "cash-id",
					Amount:                mustDecimal(t, "-1250.00"),
					Description:           "Weekly groceries",
					TransactionOccurredAt: newestOccurredAt,
				},
				{
					ID:                    "entry-1",
					TransactionID:         "txn-2",
					AccountID:             "cash-id",
					Amount:                mustDecimal(t, "1250.00"),
					Description:           "Refund",
					TransactionOccurredAt: olderOccurredAt,
				},
			},
			NextCursor: &nextCursor,
		}
		useCase := NewGetAccountStatement(repository, accounts)

		got, err := useCase.Execute(context.Background(), GetAccountStatementRequest{
			UserID:    "user-1",
			AccountID: "cash-id",
			Limit:     40,
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(got.Items) != 2 {
			t.Fatalf("got %d items, want %d", len(got.Items), 2)
		}
		if got.Items[0].Entry.ID != "entry-2" || got.Items[1].Entry.ID != "entry-1" {
			t.Errorf("got order %q, %q, want %q, %q", got.Items[0].Entry.ID, got.Items[1].Entry.ID, "entry-2", "entry-1")
		}
		if got.Items[0].Entry.ID == got.Items[1].Entry.ID {
			t.Error("got duplicate entry ids, want unique ids per posting")
		}
		if got.Items[0].Entry.Amount.String() != "-1250" {
			t.Errorf("got %v, want %v", got.Items[0].Entry.Amount.String(), "-1250")
		}
		if !got.Items[0].Entry.TransactionOccurredAt.Equal(newestOccurredAt) {
			t.Errorf("got %v, want %v", got.Items[0].Entry.TransactionOccurredAt, newestOccurredAt)
		}
		if got.NextCursor == nil || *got.NextCursor != nextCursor {
			t.Errorf("got cursor %v, want %v", got.NextCursor, nextCursor)
		}
		if accounts.findByIDsCalls != 1 {
			t.Fatalf("got %d metadata lookups, want %d", accounts.findByIDsCalls, 1)
		}
		for index, apiItem := range got.Items {
			if apiItem.Account == nil || apiItem.Account.ID != "cash-id" || apiItem.Account.Name != "Cash" ||
				apiItem.Account.Type != "asset" || apiItem.Account.Icon != "cash" {
				t.Errorf("item %d: got metadata %+v", index, apiItem.Account)
			}
		}
	})

	t.Run("isolates two accounts", func(t *testing.T) {
		accounts, repository := newFixture()
		cashEntries := []entity.AccountStatementEntry{
			{
				ID:                    "cash-entry-1",
				TransactionID:         "txn-1",
				AccountID:             "cash-id",
				Amount:                mustDecimal(t, "-1250"),
				Description:           "Weekly groceries",
				TransactionOccurredAt: newestOccurredAt,
			},
		}
		groceriesEntries := []entity.AccountStatementEntry{
			{
				ID:                    "groceries-entry-1",
				TransactionID:         "txn-1",
				AccountID:             "groceries-id",
				Amount:                mustDecimal(t, "1250"),
				Description:           "Weekly groceries",
				TransactionOccurredAt: newestOccurredAt,
			},
		}
		repository.listStatementEntries = func(
			ctx context.Context,
			userID string,
			accountID string,
			page port.StatementEntryQuery,
		) (port.StatementEntryPage, error) {
			switch accountID {
			case "cash-id":
				return port.StatementEntryPage{Entries: cashEntries}, nil
			case "groceries-id":
				return port.StatementEntryPage{Entries: groceriesEntries}, nil
			default:
				return port.StatementEntryPage{}, nil
			}
		}
		useCase := NewGetAccountStatement(repository, accounts)

		cash, err := useCase.Execute(context.Background(), GetAccountStatementRequest{
			UserID:    "user-1",
			AccountID: "cash-id",
			Limit:     40,
		})
		if err != nil {
			t.Fatalf("cash: got %v, want %v", err, nil)
		}
		if len(cash.Items) != 1 || cash.Items[0].Entry.ID != "cash-entry-1" || cash.Items[0].Entry.AccountID != "cash-id" {
			t.Errorf("got cash entries %+v", cash.Items)
		}
		if cash.Items[0].Account == nil || cash.Items[0].Account.Name != "Cash" {
			t.Errorf("got cash metadata %+v", cash.Items[0].Account)
		}
		if repository.listStatementEntriesAccountID != "cash-id" {
			t.Errorf("got account id %q, want %q", repository.listStatementEntriesAccountID, "cash-id")
		}

		groceries, err := useCase.Execute(context.Background(), GetAccountStatementRequest{
			UserID:    "user-1",
			AccountID: "groceries-id",
			Limit:     40,
		})
		if err != nil {
			t.Fatalf("groceries: got %v, want %v", err, nil)
		}

		if len(groceries.Items) != 1 || groceries.Items[0].Entry.ID != "groceries-entry-1" || groceries.Items[0].Entry.AccountID != "groceries-id" {
			t.Errorf("got groceries entries %+v", groceries.Items)
		}
		if groceries.Items[0].Account == nil || groceries.Items[0].Account.Name != "Groceries" || groceries.Items[0].Account.Icon != "" {
			t.Errorf("got groceries metadata %+v", groceries.Items[0].Account)
		}
	})

	t.Run("deleted account returns not found", func(t *testing.T) {
		accounts, repository := newFixture()
		deletedAt := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
		accounts.seed("user-1", account.Account{
			ID:        "deleted-id",
			Name:      "Old",
			Type:      "asset",
			DeletedAt: &deletedAt,
		})
		useCase := NewGetAccountStatement(repository, accounts)

		_, err := useCase.Execute(context.Background(), GetAccountStatementRequest{
			UserID:    "user-1",
			AccountID: "deleted-id",
			Limit:     40,
		})

		if !errors.Is(err, account.ErrAccountDeleted) {
			t.Errorf("got %v, want %v", err, account.ErrAccountDeleted)
		}
		if repository.listStatementEntriesCalls != 0 {
			t.Errorf("got %d list calls, want %d", repository.listStatementEntriesCalls, 0)
		}
	})

	t.Run("writes expected query", func(t *testing.T) {
		accounts, repository := newFixture()
		useCase := NewGetAccountStatement(repository, accounts)
		cursor := base64.RawURLEncoding.EncodeToString([]byte(`{"PK":"USER#user-1","SK":"ACCOUNT_STATEMENT_ENTRY#cash-id#2026-11-20T01:41:00Z#entry-1"}`))

		_, err := useCase.Execute(context.Background(), GetAccountStatementRequest{
			UserID:    "user-1",
			AccountID: "cash-id",
			Limit:     25,
			Cursor:    &cursor,
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if repository.listStatementEntriesUserID != "user-1" {
			t.Errorf("got %v, want %v", repository.listStatementEntriesUserID, "user-1")
		}
		if repository.listStatementEntriesAccountID != "cash-id" {
			t.Errorf("got %v, want %v", repository.listStatementEntriesAccountID, "cash-id")
		}
		if repository.listStatementEntriesQuery.Limit != 25 {
			t.Errorf("got %v, want %v", repository.listStatementEntriesQuery.Limit, 25)
		}
		if repository.listStatementEntriesQuery.Cursor == nil || *repository.listStatementEntriesQuery.Cursor != cursor {
			t.Errorf("got cursor %v, want %v", repository.listStatementEntriesQuery.Cursor, cursor)
		}
	})

	t.Run("rejects invalid limit", func(t *testing.T) {
		for _, limit := range []int32{0, -1, 41} {
			accounts, repository := newFixture()
			useCase := NewGetAccountStatement(repository, accounts)

			_, err := useCase.Execute(context.Background(), GetAccountStatementRequest{
				UserID:    "user-1",
				AccountID: "cash-id",
				Limit:     limit,
			})

			if !errors.Is(err, entity.ErrInvalidLimit) {
				t.Errorf("limit %d: got %v, want %v", limit, err, entity.ErrInvalidLimit)
			}
			if accounts.findOneCalls != 0 {
				t.Errorf("limit %d: got %d account lookups, want %d", limit, accounts.findOneCalls, 0)
			}
			if repository.listStatementEntriesCalls != 0 {
				t.Errorf("limit %d: got %d list calls, want %d", limit, repository.listStatementEntriesCalls, 0)
			}
		}
	})

	t.Run("rejects invalid cursor", func(t *testing.T) {
		cursors := []string{
			"",
			"not-base64",
			base64.RawURLEncoding.EncodeToString([]byte("not-json")),
			base64.RawURLEncoding.EncodeToString([]byte("{}")),
			base64.RawURLEncoding.EncodeToString([]byte(`{"PK":"USER#user-1"}`)),
			base64.RawURLEncoding.EncodeToString([]byte(`{"PK":"USER#user-1","SK":1}`)),
		}
		for _, cursor := range cursors {
			accounts, repository := newFixture()
			useCase := NewGetAccountStatement(repository, accounts)

			_, err := useCase.Execute(context.Background(), GetAccountStatementRequest{
				UserID:    "user-1",
				AccountID: "cash-id",
				Limit:     40,
				Cursor:    &cursor,
			})

			if !errors.Is(err, port.ErrInvalidCursor) {
				t.Errorf("cursor %q: got %v, want %v", cursor, err, port.ErrInvalidCursor)
			}
			if accounts.findOneCalls != 0 {
				t.Errorf("cursor %q: got %d account lookups, want %d", cursor, accounts.findOneCalls, 0)
			}
			if repository.listStatementEntriesCalls != 0 {
				t.Errorf("cursor %q: got %d list calls, want %d", cursor, repository.listStatementEntriesCalls, 0)
			}
		}
	})

	t.Run("account error propagates", func(t *testing.T) {
		accounts, repository := newFixture()
		boom := errors.New("boom")
		accounts.findOneErr = boom
		useCase := NewGetAccountStatement(repository, accounts)

		_, err := useCase.Execute(context.Background(), GetAccountStatementRequest{
			UserID:    "user-1",
			AccountID: "cash-id",
			Limit:     40,
		})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
		if repository.listStatementEntriesCalls != 0 {
			t.Errorf("got %d list calls, want %d", repository.listStatementEntriesCalls, 0)
		}
	})

	t.Run("repository error propagates", func(t *testing.T) {
		accounts, repository := newFixture()
		boom := errors.New("boom")
		repository.listStatementEntriesErr = boom
		useCase := NewGetAccountStatement(repository, accounts)

		_, err := useCase.Execute(context.Background(), GetAccountStatementRequest{
			UserID:    "user-1",
			AccountID: "cash-id",
			Limit:     40,
		})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})

	t.Run("metadata lookup error propagates", func(t *testing.T) {
		accounts, repository := newFixture()
		boom := errors.New("boom")
		repository.listStatementEntriesPage = port.StatementEntryPage{
			Entries: []entity.AccountStatementEntry{
				{ID: "entry-1", AccountID: "cash-id", Amount: mustDecimal(t, "10"), Description: "Weekly groceries"},
			},
		}
		accounts.findByIDsErr = boom
		useCase := NewGetAccountStatement(repository, accounts)

		_, err := useCase.Execute(context.Background(), GetAccountStatementRequest{
			UserID:    "user-1",
			AccountID: "cash-id",
			Limit:     40,
		})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})

	t.Run("metadata miss omits account metadata", func(t *testing.T) {
		accounts, repository := newFixture()
		repository.listStatementEntriesPage = port.StatementEntryPage{
			Entries: []entity.AccountStatementEntry{
				{
					ID:          "entry-1",
					AccountID:   "cash-id",
					Amount:      mustDecimal(t, "10"),
					Description: "Missing metadata",
				},
			},
		}
		accounts.findByIDs = func(ctx context.Context, userID string, ids []string) (map[string]account.Account, error) {
			return map[string]account.Account{}, nil
		}
		useCase := NewGetAccountStatement(repository, accounts)

		got, err := useCase.Execute(context.Background(), GetAccountStatementRequest{
			UserID:    "user-1",
			AccountID: "cash-id",
			Limit:     40,
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if len(got.Items) != 1 || got.Items[0].Account != nil {
			t.Errorf("got %+v, want one item with nil metadata", got.Items)
		}
	})
}
