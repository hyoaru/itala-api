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

func TestListActivity_Execute(t *testing.T) {
	firstOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
	secondOccurredAt := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)

	t.Run("returns empty result", func(t *testing.T) {
		repository := newFakeTransactionRepository()
		accounts := newFakeAccountRepository()
		repository.listSummariesPage = port.TransactionSummaryPage{
			Summaries: []entity.TransactionSummary{},
		}
		useCase := NewListActivity(repository, accounts)

		got, err := useCase.Execute(context.Background(), ListActivityRequest{UserID: "user-1", Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(got.Items) != 0 {
			t.Fatalf("got %d items, want %d", len(got.Items), 0)
		}
		if got.NextCursor != nil {
			t.Errorf("got cursor %v, want %v", got.NextCursor, nil)
		}
		if repository.listSummariesCalls != 1 {
			t.Errorf("got %d list calls, want %d", repository.listSummariesCalls, 1)
		}
		if accounts.findByIDsCalls != 0 {
			t.Errorf("got %d metadata lookups, want %d", accounts.findByIDsCalls, 0)
		}
	})

	t.Run("preserves order and returns next cursor", func(t *testing.T) {
		nextCursor := "next-cursor"
		repository := newFakeTransactionRepository()
		accounts := newFakeAccountRepository()
		accounts.seed("user-1", account.Account{ID: "cash-id", Name: "Cash", Type: "asset", Icon: "cash"})
		repository.listSummariesPage = port.TransactionSummaryPage{
			Summaries: []entity.TransactionSummary{
				{
					ID:                  "txn-2",
					TransactionID:       "txn-2",
					Description:         "Newest",
					OccurredAt:          firstOccurredAt,
					DisplayAmount:       mustDecimal(t, "-1250.00"),
					DisplayAccountID:    "cash-id",
					DisplayKind:         entity.DisplayKindExpense,
					DisplayAccountCount: 2,
				},
				{
					ID:                  "txn-1",
					TransactionID:       "txn-1",
					Description:         "Older",
					OccurredAt:          secondOccurredAt,
					DisplayAmount:       mustDecimal(t, "8000.00"),
					DisplayAccountID:    "cash-id",
					DisplayKind:         entity.DisplayKindIncome,
					DisplayAccountCount: 2,
				},
			},
			NextCursor: &nextCursor,
		}
		useCase := NewListActivity(repository, accounts)

		got, err := useCase.Execute(context.Background(), ListActivityRequest{UserID: "user-1", Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(got.Items) != 2 {
			t.Fatalf("got %d items, want %d", len(got.Items), 2)
		}
		if got.Items[0].Summary.ID != "txn-2" || got.Items[1].Summary.ID != "txn-1" {
			t.Errorf("got order %q, %q, want %q, %q", got.Items[0].Summary.ID, got.Items[1].Summary.ID, "txn-2", "txn-1")
		}
		if got.Items[0].Summary.DisplayAmount.String() != "-1250" {
			t.Errorf("got %v, want %v", got.Items[0].Summary.DisplayAmount.String(), "-1250")
		}
		if got.NextCursor == nil || *got.NextCursor != nextCursor {
			t.Errorf("got cursor %v, want %v", got.NextCursor, nextCursor)
		}
	})

	t.Run("attaches display account metadata including tombstones and omits missing accounts", func(t *testing.T) {
		deletedAt := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
		repository := newFakeTransactionRepository()
		accounts := newFakeAccountRepository()
		accounts.seed("user-1", account.Account{ID: "cash-id", Name: "Cash", Type: "asset", Icon: "cash"})
		accounts.seed("user-1", account.Account{ID: "old-id", Name: "Old card", Type: "liability", DeletedAt: &deletedAt})
		repository.listSummariesPage = port.TransactionSummaryPage{
			Summaries: []entity.TransactionSummary{
				{ID: "txn-1", TransactionID: "txn-1", DisplayAccountID: "cash-id", OccurredAt: firstOccurredAt, DisplayAmount: mustDecimal(t, "-10")},
				{ID: "txn-2", TransactionID: "txn-2", DisplayAccountID: "old-id", OccurredAt: secondOccurredAt, DisplayAmount: mustDecimal(t, "-20")},
				{ID: "txn-3", TransactionID: "txn-3", DisplayAccountID: "missing-id", OccurredAt: secondOccurredAt, DisplayAmount: mustDecimal(t, "-30")},
				{ID: "txn-4", TransactionID: "txn-4", DisplayAccountID: "cash-id", OccurredAt: secondOccurredAt, DisplayAmount: mustDecimal(t, "-40")},
			},
		}
		useCase := NewListActivity(repository, accounts)

		got, err := useCase.Execute(context.Background(), ListActivityRequest{UserID: "user-1", Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if accounts.findByIDsCalls != 1 {
			t.Fatalf("got %d metadata lookups, want %d", accounts.findByIDsCalls, 1)
		}
		if accounts.findByIDsUserID != "user-1" {
			t.Errorf("got lookup user %q, want %q", accounts.findByIDsUserID, "user-1")
		}
		wantIDs := []string{"cash-id", "missing-id", "old-id"}
		if len(accounts.findByIDsIDs) != len(wantIDs) {
			t.Fatalf("got lookup ids %v, want %v", accounts.findByIDsIDs, wantIDs)
		}
		for index, wantID := range wantIDs {
			if accounts.findByIDsIDs[index] != wantID {
				t.Errorf("lookup id %d: got %q, want %q", index, accounts.findByIDsIDs[index], wantID)
			}
		}

		cash := got.Items[0].DisplayAccount
		if cash == nil || cash.ID != "cash-id" || cash.Name != "Cash" || cash.Type != "asset" || cash.Icon != "cash" {
			t.Errorf("got cash metadata %+v", cash)
		}
		old := got.Items[1].DisplayAccount
		if old == nil || old.ID != "old-id" || old.Name != "Old card" || old.Type != "liability" || old.Icon != "" {
			t.Errorf("got tombstoned metadata %+v", old)
		}
		if got.Items[2].DisplayAccount != nil {
			t.Errorf("got missing metadata %+v, want nil", got.Items[2].DisplayAccount)
		}
		if got.Items[3].DisplayAccount == nil || got.Items[3].DisplayAccount.ID != "cash-id" {
			t.Errorf("got repeated cash metadata %+v", got.Items[3].DisplayAccount)
		}
	})

	t.Run("writes expected query", func(t *testing.T) {
		repository := newFakeTransactionRepository()
		accounts := newFakeAccountRepository()
		useCase := NewListActivity(repository, accounts)
		cursor := base64.RawURLEncoding.EncodeToString([]byte(`{"PK":"USER#user-1","SK":"TRANSACTION_SUMMARY#2026-11-20T01:41:00Z#txn-1"}`))

		_, err := useCase.Execute(context.Background(), ListActivityRequest{
			UserID: "user-1",
			Limit:  25,
			Cursor: &cursor,
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if repository.listSummariesUserID != "user-1" {
			t.Errorf("got %v, want %v", repository.listSummariesUserID, "user-1")
		}
		if repository.listSummariesQuery.Limit != 25 {
			t.Errorf("got %v, want %v", repository.listSummariesQuery.Limit, 25)
		}
		if repository.listSummariesQuery.Cursor == nil || *repository.listSummariesQuery.Cursor != cursor {
			t.Errorf("got cursor %v, want %v", repository.listSummariesQuery.Cursor, cursor)
		}
	})

	t.Run("rejects invalid limit", func(t *testing.T) {
		for _, limit := range []int32{0, -1, 41} {
			repository := newFakeTransactionRepository()
			accounts := newFakeAccountRepository()
			useCase := NewListActivity(repository, accounts)

			_, err := useCase.Execute(context.Background(), ListActivityRequest{UserID: "user-1", Limit: limit})

			if !errors.Is(err, entity.ErrInvalidLimit) {
				t.Errorf("limit %d: got %v, want %v", limit, err, entity.ErrInvalidLimit)
			}
			if repository.listSummariesCalls != 0 {
				t.Errorf("limit %d: got %d list calls, want %d", limit, repository.listSummariesCalls, 0)
			}
			if accounts.findByIDsCalls != 0 {
				t.Errorf("limit %d: got %d metadata lookups, want %d", limit, accounts.findByIDsCalls, 0)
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
			repository := newFakeTransactionRepository()
			accounts := newFakeAccountRepository()
			useCase := NewListActivity(repository, accounts)

			_, err := useCase.Execute(context.Background(), ListActivityRequest{
				UserID: "user-1",
				Limit:  40,
				Cursor: &cursor,
			})

			if !errors.Is(err, port.ErrInvalidCursor) {
				t.Errorf("cursor %q: got %v, want %v", cursor, err, port.ErrInvalidCursor)
			}
			if repository.listSummariesCalls != 0 {
				t.Errorf("cursor %q: got %d list calls, want %d", cursor, repository.listSummariesCalls, 0)
			}
		}
	})

	t.Run("repository error propagates", func(t *testing.T) {
		boom := errors.New("boom")
		repository := newFakeTransactionRepository()
		accounts := newFakeAccountRepository()
		repository.listSummariesErr = boom
		useCase := NewListActivity(repository, accounts)

		_, err := useCase.Execute(context.Background(), ListActivityRequest{UserID: "user-1", Limit: 40})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})

	t.Run("metadata lookup error propagates", func(t *testing.T) {
		boom := errors.New("boom")
		repository := newFakeTransactionRepository()
		accounts := newFakeAccountRepository()
		repository.listSummariesPage = port.TransactionSummaryPage{
			Summaries: []entity.TransactionSummary{
				{ID: "txn-1", TransactionID: "txn-1", DisplayAccountID: "cash-id", OccurredAt: firstOccurredAt, DisplayAmount: mustDecimal(t, "-10")},
			},
		}
		accounts.findByIDsErr = boom
		useCase := NewListActivity(repository, accounts)

		_, err := useCase.Execute(context.Background(), ListActivityRequest{UserID: "user-1", Limit: 40})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}
