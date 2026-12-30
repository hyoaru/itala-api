package ledger

import (
	"context"
	"errors"
	"testing"
	"time"

	account "github.com/hyoaru/itala-api/internal/features/account"
	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

func TestGetTransaction_Execute(t *testing.T) {
	occurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
	createdAt := time.Date(2026, 11, 20, 1, 41, 2, 0, time.UTC)

	t.Run("returns transaction detail with postings and display account metadata", func(t *testing.T) {
		deletedAt := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
		repository := newFakeTransactionRepository()
		accounts := newFakeAccountRepository()
		accounts.seed("user-1", account.Account{ID: "cash-id", Name: "Cash", Type: "asset", Icon: "cash"})
		accounts.seed("user-1", account.Account{ID: "groceries-id", Name: "Groceries", Type: "expense", DeletedAt: &deletedAt})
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
		useCase := NewGetTransaction(repository, accounts)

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
		if got.Postings[0].Posting.ID != "posting-1" || got.Postings[1].Posting.AccountID != "groceries-id" {
			t.Errorf("got postings %+v", got.Postings)
		}
		if got.Postings[0].Account == nil || got.Postings[0].Account.ID != "cash-id" ||
			got.Postings[0].Account.Name != "Cash" || got.Postings[0].Account.Type != "asset" ||
			got.Postings[0].Account.Icon != "cash" {
			t.Errorf("got cash metadata %+v", got.Postings[0].Account)
		}
		if got.Postings[1].Account == nil || got.Postings[1].Account.Name != "Groceries" ||
			got.Postings[1].Account.Icon != "" {
			t.Errorf("got tombstoned groceries metadata %+v", got.Postings[1].Account)
		}
		if accounts.findByIDsCalls != 1 {
			t.Errorf("got %d metadata lookups, want %d", accounts.findByIDsCalls, 1)
		}
		if !repository.findOneOccurredAt.Equal(occurredAt) {
			t.Errorf("got %v, want %v", repository.findOneOccurredAt, occurredAt)
		}
		if repository.findOneCalls != 1 {
			t.Errorf("got %d find calls, want %d", repository.findOneCalls, 1)
		}
	})

	t.Run("missing account item omits posting metadata and still returns detail", func(t *testing.T) {
		repository := newFakeTransactionRepository()
		accounts := newFakeAccountRepository()
		repository.detail = port.TransactionDetail{
			Transaction: entity.Transaction{
				ID:          "transaction-1",
				Description: "Legacy account",
				OccurredAt:  occurredAt,
				CreatedAt:   createdAt,
			},
			Postings: []entity.Posting{
				{ID: "posting-1", TransactionID: "transaction-1", AccountID: "missing-id", Amount: mustDecimal(t, "-10")},
			},
		}
		useCase := NewGetTransaction(repository, accounts)

		got, err := useCase.Execute(context.Background(), GetTransactionRequest{
			UserID:     "user-1",
			ID:         "transaction-1",
			OccurredAt: "2026-11-20T01:41:00Z",
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if len(got.Postings) != 1 || got.Postings[0].Account != nil {
			t.Errorf("got postings %+v, want nil metadata", got.Postings)
		}
	})

	t.Run("returns reversal back-links for original and reversal detail", func(t *testing.T) {
		reversedAt := time.Date(2026, 11, 22, 2, 15, 0, 0, time.UTC)
		reversalOccurredAt := time.Date(2026, 11, 22, 2, 15, 0, 0, time.UTC)
		originalOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)

		repository := newFakeTransactionRepository()
		accounts := newFakeAccountRepository()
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
		original, err := NewGetTransaction(repository, accounts).Execute(context.Background(), GetTransactionRequest{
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
		reversal, err := NewGetTransaction(repository, accounts).Execute(context.Background(), GetTransactionRequest{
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
			accounts := newFakeAccountRepository()
			useCase := NewGetTransaction(repository, accounts)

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
		accounts := newFakeAccountRepository()
		repository.findOneErr = port.ErrTransactionNotFound
		useCase := NewGetTransaction(repository, accounts)

		_, err := useCase.Execute(context.Background(), GetTransactionRequest{
			UserID:     "user-1",
			ID:         "missing",
			OccurredAt: "2026-11-20T01:41:00Z",
		})

		if !errors.Is(err, port.ErrTransactionNotFound) {
			t.Errorf("got %v, want %v", err, port.ErrTransactionNotFound)
		}
		if accounts.findByIDsCalls != 0 {
			t.Errorf("got %d metadata lookups, want %d", accounts.findByIDsCalls, 0)
		}
	})

	t.Run("metadata lookup error propagates", func(t *testing.T) {
		boom := errors.New("boom")
		repository := newFakeTransactionRepository()
		accounts := newFakeAccountRepository()
		repository.detail = port.TransactionDetail{
			Transaction: entity.Transaction{ID: "transaction-1", OccurredAt: occurredAt, CreatedAt: createdAt},
			Postings: []entity.Posting{
				{ID: "posting-1", TransactionID: "transaction-1", AccountID: "cash-id", Amount: mustDecimal(t, "-10")},
			},
		}
		accounts.findByIDsErr = boom
		useCase := NewGetTransaction(repository, accounts)

		_, err := useCase.Execute(context.Background(), GetTransactionRequest{
			UserID:     "user-1",
			ID:         "transaction-1",
			OccurredAt: "2026-11-20T01:41:00Z",
		})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}
