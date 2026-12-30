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

func TestListReversedEntries_Execute(t *testing.T) {
	originalOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
	reversalOccurredAt := time.Date(2026, 11, 22, 10, 15, 0, 0, time.UTC)
	newerOriginalOccurredAt := time.Date(2026, 11, 25, 8, 0, 0, 0, time.UTC)
	newerReversalOccurredAt := time.Date(2026, 11, 26, 8, 0, 0, 0, time.UTC)

	t.Run("returns empty result", func(t *testing.T) {
		repository := newFakeTransactionRepository()
		accounts := newFakeAccountRepository()
		useCase := NewListReversedEntries(repository, accounts)

		got, err := useCase.Execute(context.Background(), ListReversedEntriesRequest{UserID: "user-1", Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(got.Rows) != 0 {
			t.Fatalf("got %d rows, want %d", len(got.Rows), 0)
		}
		if got.NextCursor != nil {
			t.Errorf("got cursor %v, want %v", got.NextCursor, nil)
		}
		if repository.listReversedEntriesCalls != 1 {
			t.Errorf("got %d list calls, want %d", repository.listReversedEntriesCalls, 1)
		}
		if accounts.findByIDsCalls != 0 {
			t.Errorf("got %d metadata lookups, want %d", accounts.findByIDsCalls, 0)
		}
	})

	t.Run("expands each pair into original row then reversal row newest pair first", func(t *testing.T) {
		nextCursor := "next-cursor"
		deletedAt := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
		repository := newFakeTransactionRepository()
		accounts := newFakeAccountRepository()
		accounts.seed("user-1", account.Account{ID: "cash-id", Name: "Cash", Type: "asset", Icon: "cash"})
		accounts.seed("user-1", account.Account{ID: "old-id", Name: "Old card", Type: "liability", DeletedAt: &deletedAt})
		repository.listReversedEntriesPage = port.ReversedEntryPage{
			Entries: []entity.ReversedEntry{
				{
					OriginalID:                  "orig-2",
					OriginalOccurredAt:          newerOriginalOccurredAt,
					ReversalID:                  "rev-2",
					ReversalOccurredAt:          newerReversalOccurredAt,
					Description:                 "Newer groceries",
					OriginalDisplayAmount:       mustDecimal(t, "-500.00"),
					OriginalDisplayAccountID:    "cash-id",
					OriginalDisplayKind:         entity.DisplayKindExpense,
					OriginalDisplayAccountCount: 2,
					ReversalDisplayAmount:       mustDecimal(t, "500.00"),
					ReversalDisplayAccountID:    "old-id",
					ReversalKind:                entity.ReversalKind,
					ReversalDisplayAccountCount: 2,
				},
				{
					OriginalID:                  "orig-1",
					OriginalOccurredAt:          originalOccurredAt,
					ReversalID:                  "rev-1",
					ReversalOccurredAt:          reversalOccurredAt,
					Description:                 "Weekly groceries",
					OriginalDisplayAmount:       mustDecimal(t, "-1250.00"),
					OriginalDisplayAccountID:    "missing-id",
					OriginalDisplayKind:         entity.DisplayKindExpense,
					OriginalDisplayAccountCount: 2,
					ReversalDisplayAmount:       mustDecimal(t, "1250.00"),
					ReversalDisplayAccountID:    "cash-id",
					ReversalKind:                entity.ReversalKind,
					ReversalDisplayAccountCount: 2,
				},
			},
			NextCursor: &nextCursor,
		}
		useCase := NewListReversedEntries(repository, accounts)

		got, err := useCase.Execute(context.Background(), ListReversedEntriesRequest{UserID: "user-1", Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(got.Rows) != 4 {
			t.Fatalf("got %d rows, want %d", len(got.Rows), 4)
		}
		if got.Rows[0].Row.ID != "orig-2" || got.Rows[1].Row.ID != "rev-2" ||
			got.Rows[2].Row.ID != "orig-1" || got.Rows[3].Row.ID != "rev-1" {
			t.Errorf("got row order %q, %q, %q, %q", got.Rows[0].Row.ID, got.Rows[1].Row.ID, got.Rows[2].Row.ID, got.Rows[3].Row.ID)
		}

		if accounts.findByIDsCalls != 1 {
			t.Fatalf("got %d metadata lookups, want %d", accounts.findByIDsCalls, 1)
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

		originalItem := got.Rows[0]
		original := originalItem.Row
		if original.TransactionID != "orig-2" || original.Description != "Newer groceries" {
			t.Errorf("got original row %+v", original)
		}
		if !original.OccurredAt.Equal(newerOriginalOccurredAt) {
			t.Errorf("got original occurred_at %v, want %v", original.OccurredAt, newerOriginalOccurredAt)
		}
		if original.DisplayAmount.String() != "-500" || original.DisplayKind != entity.DisplayKindExpense {
			t.Errorf("got original display %+v", original)
		}
		if original.RowType != entity.ReversedRowTypeOriginal {
			t.Errorf("got original row type %q", original.RowType)
		}
		if original.ReversedByTransactionID != "rev-2" || original.ReversedByOccurredAt == nil ||
			!original.ReversedByOccurredAt.Equal(newerReversalOccurredAt) {
			t.Errorf("got original link %+v", original)
		}
		if originalItem.DisplayAccount == nil || originalItem.DisplayAccount.Name != "Cash" || originalItem.DisplayAccount.Icon != "cash" {
			t.Errorf("got original metadata %+v", originalItem.DisplayAccount)
		}

		reversalItem := got.Rows[1]
		reversal := reversalItem.Row
		if reversal.TransactionID != "rev-2" || reversal.Description != "Newer groceries" {
			t.Errorf("got reversal row %+v", reversal)
		}
		if !reversal.OccurredAt.Equal(newerReversalOccurredAt) {
			t.Errorf("got reversal occurred_at %v, want %v", reversal.OccurredAt, newerReversalOccurredAt)
		}
		if reversal.DisplayAmount.String() != "500" || reversal.DisplayKind != entity.DisplayKind(entity.ReversalKind) {
			t.Errorf("got reversal display %+v", reversal)
		}
		if reversal.RowType != entity.ReversedRowTypeReversal {
			t.Errorf("got reversal row type %q", reversal.RowType)
		}
		if reversal.ReversesTransactionID != "orig-2" || reversal.ReversesOccurredAt == nil ||
			!reversal.ReversesOccurredAt.Equal(newerOriginalOccurredAt) {
			t.Errorf("got reversal link %+v", reversal)
		}
		if reversalItem.DisplayAccount == nil || reversalItem.DisplayAccount.Name != "Old card" ||
			reversalItem.DisplayAccount.Type != "liability" || reversalItem.DisplayAccount.Icon != "" {
			t.Errorf("got reversal tombstoned metadata %+v", reversalItem.DisplayAccount)
		}

		if got.Rows[2].DisplayAccount != nil {
			t.Errorf("got missing metadata %+v, want nil", got.Rows[2].DisplayAccount)
		}
		if got.Rows[3].DisplayAccount == nil || got.Rows[3].DisplayAccount.ID != "cash-id" {
			t.Errorf("got reversal metadata %+v", got.Rows[3].DisplayAccount)
		}
		if got.NextCursor == nil || *got.NextCursor != nextCursor {
			t.Errorf("got cursor %v, want %v", got.NextCursor, nextCursor)
		}
	})

	t.Run("writes expected query", func(t *testing.T) {
		repository := newFakeTransactionRepository()
		accounts := newFakeAccountRepository()
		useCase := NewListReversedEntries(repository, accounts)
		cursor := base64.RawURLEncoding.EncodeToString([]byte(`{"PK":"USER#user-1","SK":"REVERSED_ENTRY#2026-11-20T01:41:00Z#orig-1"}`))

		_, err := useCase.Execute(context.Background(), ListReversedEntriesRequest{
			UserID: "user-1",
			Limit:  25,
			Cursor: &cursor,
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if repository.listReversedEntriesUserID != "user-1" {
			t.Errorf("got %v, want %v", repository.listReversedEntriesUserID, "user-1")
		}
		if repository.listReversedEntriesQuery.Limit != 25 {
			t.Errorf("got %v, want %v", repository.listReversedEntriesQuery.Limit, 25)
		}
		if repository.listReversedEntriesQuery.Cursor == nil || *repository.listReversedEntriesQuery.Cursor != cursor {
			t.Errorf("got cursor %v, want %v", repository.listReversedEntriesQuery.Cursor, cursor)
		}
	})

	t.Run("rejects invalid limit", func(t *testing.T) {
		for _, limit := range []int32{0, -1, 41} {
			repository := newFakeTransactionRepository()
			accounts := newFakeAccountRepository()
			useCase := NewListReversedEntries(repository, accounts)

			_, err := useCase.Execute(context.Background(), ListReversedEntriesRequest{UserID: "user-1", Limit: limit})

			if !errors.Is(err, entity.ErrInvalidLimit) {
				t.Errorf("limit %d: got %v, want %v", limit, err, entity.ErrInvalidLimit)
			}
			if repository.listReversedEntriesCalls != 0 {
				t.Errorf("limit %d: got %d list calls, want %d", limit, repository.listReversedEntriesCalls, 0)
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
			useCase := NewListReversedEntries(repository, accounts)

			_, err := useCase.Execute(context.Background(), ListReversedEntriesRequest{
				UserID: "user-1",
				Limit:  40,
				Cursor: &cursor,
			})

			if !errors.Is(err, port.ErrInvalidCursor) {
				t.Errorf("cursor %q: got %v, want %v", cursor, err, port.ErrInvalidCursor)
			}
			if repository.listReversedEntriesCalls != 0 {
				t.Errorf("cursor %q: got %d list calls, want %d", cursor, repository.listReversedEntriesCalls, 0)
			}
		}
	})

	t.Run("repository error propagates", func(t *testing.T) {
		boom := errors.New("boom")
		repository := newFakeTransactionRepository()
		accounts := newFakeAccountRepository()
		repository.listReversedEntriesErr = boom
		useCase := NewListReversedEntries(repository, accounts)

		_, err := useCase.Execute(context.Background(), ListReversedEntriesRequest{UserID: "user-1", Limit: 40})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})

	t.Run("metadata lookup error propagates", func(t *testing.T) {
		boom := errors.New("boom")
		repository := newFakeTransactionRepository()
		accounts := newFakeAccountRepository()
		repository.listReversedEntriesPage = port.ReversedEntryPage{
			Entries: []entity.ReversedEntry{
				{
					OriginalID:               "orig-1",
					OriginalOccurredAt:       originalOccurredAt,
					ReversalID:               "rev-1",
					ReversalOccurredAt:       reversalOccurredAt,
					Description:              "Weekly groceries",
					OriginalDisplayAmount:    mustDecimal(t, "-1250"),
					OriginalDisplayAccountID: "cash-id",
					ReversalDisplayAmount:    mustDecimal(t, "1250"),
					ReversalDisplayAccountID: "cash-id",
				},
			},
		}
		accounts.findByIDsErr = boom
		useCase := NewListReversedEntries(repository, accounts)

		_, err := useCase.Execute(context.Background(), ListReversedEntriesRequest{UserID: "user-1", Limit: 40})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}
