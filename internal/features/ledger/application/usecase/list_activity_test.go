package ledger

import (
	"context"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

func TestListActivity_Execute(t *testing.T) {
	firstOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
	secondOccurredAt := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)

	t.Run("returns empty result", func(t *testing.T) {
		repository := newFakeTransactionRepository()
		repository.listSummariesPage = port.TransactionSummaryPage{
			Summaries: []entity.TransactionSummary{},
		}
		useCase := NewListActivity(repository)

		got, err := useCase.Execute(context.Background(), ListActivityRequest{UserID: "user-1", Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(got.Summaries) != 0 {
			t.Fatalf("got %d summaries, want %d", len(got.Summaries), 0)
		}
		if got.NextCursor != nil {
			t.Errorf("got cursor %v, want %v", got.NextCursor, nil)
		}
		if repository.listSummariesCalls != 1 {
			t.Errorf("got %d list calls, want %d", repository.listSummariesCalls, 1)
		}
	})

	t.Run("preserves order and returns next cursor", func(t *testing.T) {
		nextCursor := "next-cursor"
		repository := newFakeTransactionRepository()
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
		useCase := NewListActivity(repository)

		got, err := useCase.Execute(context.Background(), ListActivityRequest{UserID: "user-1", Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(got.Summaries) != 2 {
			t.Fatalf("got %d summaries, want %d", len(got.Summaries), 2)
		}
		if got.Summaries[0].ID != "txn-2" || got.Summaries[1].ID != "txn-1" {
			t.Errorf("got order %q, %q, want %q, %q", got.Summaries[0].ID, got.Summaries[1].ID, "txn-2", "txn-1")
		}
		if got.Summaries[0].DisplayAmount.String() != "-1250" {
			t.Errorf("got %v, want %v", got.Summaries[0].DisplayAmount.String(), "-1250")
		}
		if got.NextCursor == nil || *got.NextCursor != nextCursor {
			t.Errorf("got cursor %v, want %v", got.NextCursor, nextCursor)
		}
	})

	t.Run("writes expected query", func(t *testing.T) {
		repository := newFakeTransactionRepository()
		useCase := NewListActivity(repository)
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
			useCase := NewListActivity(repository)

			_, err := useCase.Execute(context.Background(), ListActivityRequest{UserID: "user-1", Limit: limit})

			if !errors.Is(err, entity.ErrInvalidLimit) {
				t.Errorf("limit %d: got %v, want %v", limit, err, entity.ErrInvalidLimit)
			}
			if repository.listSummariesCalls != 0 {
				t.Errorf("limit %d: got %d list calls, want %d", limit, repository.listSummariesCalls, 0)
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
			useCase := NewListActivity(repository)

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
		repository.listSummariesErr = boom
		useCase := NewListActivity(repository)

		_, err := useCase.Execute(context.Background(), ListActivityRequest{UserID: "user-1", Limit: 40})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}
