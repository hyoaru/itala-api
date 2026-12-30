package ledger

import (
	"context"
	"errors"
	"testing"
	"time"

	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

func TestGetTransaction_Execute(t *testing.T) {
	occurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
	createdAt := time.Date(2026, 11, 20, 1, 41, 2, 0, time.UTC)

	t.Run("returns transaction detail with postings", func(t *testing.T) {
		repository := newFakeTransactionRepository()
		repository.detail = port.TransactionDetail{
			Transaction: entity.Transaction{
				ID:          "transaction-1",
				Description: "Weekly groceries",
				OccurredAt:  occurredAt,
				CreatedAt:   createdAt,
			},
			Postings: []entity.Posting{
				{ID: "posting-1", TransactionID: "transaction-1", AccountID: "cash-id", Amount: mustDecimal(t, "-1250")},
				{ID: "posting-2", TransactionID: "transaction-1", AccountID: "groceries-id", Amount: mustDecimal(t, "1250")},
			},
		}
		useCase := NewGetTransaction(repository)

		got, err := useCase.Execute(context.Background(), GetTransactionRequest{
			UserID:     "user-1",
			ID:         "transaction-1",
			OccurredAt: "2026-11-20T09:41:00+08:00",
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if got.Transaction.ID != "transaction-1" || got.Transaction.Description != "Weekly groceries" {
			t.Errorf("got %+v", got.Transaction)
		}
		if len(got.Postings) != 2 {
			t.Fatalf("got %d postings, want %d", len(got.Postings), 2)
		}
		if got.Postings[0].ID != "posting-1" || got.Postings[1].AccountID != "groceries-id" {
			t.Errorf("got postings %+v", got.Postings)
		}
		if !repository.findOneOccurredAt.Equal(occurredAt) {
			t.Errorf("got %v, want %v", repository.findOneOccurredAt, occurredAt)
		}
		if repository.findOneCalls != 1 {
			t.Errorf("got %d find calls, want %d", repository.findOneCalls, 1)
		}
	})

	t.Run("returns reversal back-links for original and reversal detail", func(t *testing.T) {
		reversedAt := time.Date(2026, 11, 22, 2, 15, 0, 0, time.UTC)
		reversalOccurredAt := time.Date(2026, 11, 22, 2, 15, 0, 0, time.UTC)
		originalOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)

		repository := newFakeTransactionRepository()
		repository.detail = port.TransactionDetail{
			Transaction: entity.Transaction{
				ID:                      "orig-id",
				Description:             "Weekly groceries",
				OccurredAt:              occurredAt,
				CreatedAt:               createdAt,
				ReversedAt:              &reversedAt,
				ReversedByTransactionID: "rev-id",
				ReversedByOccurredAt:    &reversalOccurredAt,
			},
		}
		original, err := NewGetTransaction(repository).Execute(context.Background(), GetTransactionRequest{
			UserID:     "user-1",
			ID:         "orig-id",
			OccurredAt: "2026-11-20T09:41:00+08:00",
		})
		if err != nil {
			t.Fatalf("original: got %v, want %v", err, nil)
		}
		if original.Transaction.ReversedByTransactionID != "rev-id" ||
			original.Transaction.ReversedByOccurredAt == nil ||
			!original.Transaction.ReversedByOccurredAt.Equal(reversalOccurredAt) {
			t.Errorf("got original links %+v", original.Transaction)
		}

		repository.detail = port.TransactionDetail{
			Transaction: entity.Transaction{
				ID:                    "rev-id",
				Description:           "Weekly groceries",
				OccurredAt:            reversalOccurredAt,
				CreatedAt:             createdAt,
				ReversesTransactionID: "orig-id",
				ReversesOccurredAt:    &originalOccurredAt,
			},
		}
		reversal, err := NewGetTransaction(repository).Execute(context.Background(), GetTransactionRequest{
			UserID:     "user-1",
			ID:         "rev-id",
			OccurredAt: "2026-11-22T10:15:00+08:00",
		})
		if err != nil {
			t.Fatalf("reversal: got %v, want %v", err, nil)
		}
		if reversal.Transaction.ReversesTransactionID != "orig-id" ||
			reversal.Transaction.ReversesOccurredAt == nil ||
			!reversal.Transaction.ReversesOccurredAt.Equal(originalOccurredAt) {
			t.Errorf("got reversal links %+v", reversal.Transaction)
		}
	})

	t.Run("rejects invalid occurred_at", func(t *testing.T) {
		for _, value := range []string{"", "2026-11-20", "2026-11-20T09:41:00", "nope"} {
			repository := newFakeTransactionRepository()
			useCase := NewGetTransaction(repository)

			_, err := useCase.Execute(context.Background(), GetTransactionRequest{
				UserID:     "user-1",
				ID:         "transaction-1",
				OccurredAt: value,
			})

			if !errors.Is(err, entity.ErrInvalidOccurredAt) {
				t.Errorf("occurred_at %q: got %v, want %v", value, err, entity.ErrInvalidOccurredAt)
			}
			if repository.findOneCalls != 0 {
				t.Errorf("occurred_at %q: got %d find calls, want %d", value, repository.findOneCalls, 0)
			}
		}
	})

	t.Run("missing transaction", func(t *testing.T) {
		repository := newFakeTransactionRepository()
		repository.findOneErr = port.ErrTransactionNotFound
		useCase := NewGetTransaction(repository)

		_, err := useCase.Execute(context.Background(), GetTransactionRequest{
			UserID:     "user-1",
			ID:         "missing",
			OccurredAt: "2026-11-20T01:41:00Z",
		})

		if !errors.Is(err, port.ErrTransactionNotFound) {
			t.Errorf("got %v, want %v", err, port.ErrTransactionNotFound)
		}
	})
}
