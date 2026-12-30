package ledger

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	account "github.com/hyoaru/itala-api/internal/features/account"
	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
	"github.com/hyoaru/itala-api/internal/shared/domain/valueobject"
)

type reversalFixture struct {
	accounts        *fakeAccountRepository
	transactions    *fakeTransactionRepository
	unitOfWork      *fakeUnitOfWork
	balances        map[string]valueobject.Decimal
	summaries       map[string]entity.TransactionSummary
	entries         map[string]entity.AccountStatementEntry
	reversedEntries map[string]entity.ReversedEntry
}

func newReversalFixture(t *testing.T) *reversalFixture {
	t.Helper()

	originalOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
	originalCreatedAt := time.Date(2026, 11, 20, 1, 42, 0, 0, time.UTC)
	originalPostings := []entity.Posting{
		{ID: "post-1", TransactionID: "orig-id", AccountID: "cash-id", Amount: mustDecimal(t, "-1250.00")},
		{ID: "post-2", TransactionID: "orig-id", AccountID: "groceries-id", Amount: mustDecimal(t, "1250.00")},
	}

	fixture := &reversalFixture{
		accounts:     newFakeAccountRepository(),
		transactions: newFakeTransactionRepository(),
		unitOfWork:   &fakeUnitOfWork{},
		balances: map[string]valueobject.Decimal{
			"cash-id":      mustDecimal(t, "-1250.00"),
			"groceries-id": mustDecimal(t, "1250.00"),
		},
		summaries: map[string]entity.TransactionSummary{
			"TRANSACTION_SUMMARY#2026-11-20T01:41:00Z#orig-id": {
				ID:                  "orig-id",
				TransactionID:       "orig-id",
				Description:         "Weekly groceries",
				OccurredAt:          originalOccurredAt,
				DisplayAmount:       mustDecimal(t, "-1250.00"),
				DisplayAccountID:    "cash-id",
				DisplayKind:         entity.DisplayKindExpense,
				DisplayAccountCount: 2,
			},
		},
		entries: map[string]entity.AccountStatementEntry{
			"ACCOUNT_STATEMENT_ENTRY#cash-id#2026-11-20T01:41:00Z#post-1": {
				ID:                    "post-1",
				TransactionID:         "orig-id",
				AccountID:             "cash-id",
				Amount:                mustDecimal(t, "-1250.00"),
				Description:           "Weekly groceries",
				TransactionOccurredAt: originalOccurredAt,
			},
			"ACCOUNT_STATEMENT_ENTRY#groceries-id#2026-11-20T01:41:00Z#post-2": {
				ID:                    "post-2",
				TransactionID:         "orig-id",
				AccountID:             "groceries-id",
				Amount:                mustDecimal(t, "1250.00"),
				Description:           "Weekly groceries",
				TransactionOccurredAt: originalOccurredAt,
			},
		},
		reversedEntries: map[string]entity.ReversedEntry{},
	}

	fixture.transactions.detail = port.TransactionDetail{
		Transaction: entity.Transaction{
			ID:          "orig-id",
			Description: "Weekly groceries",
			OccurredAt:  originalOccurredAt,
			CreatedAt:   originalCreatedAt,
		},
		Postings: originalPostings,
	}
	fixture.transactions.summary = fixture.summaries["TRANSACTION_SUMMARY#2026-11-20T01:41:00Z#orig-id"]
	fixture.accounts.seed("user-1", account.Account{ID: "cash-id", Name: "Cash", Type: "asset"})
	fixture.accounts.seed("user-1", account.Account{ID: "groceries-id", Name: "Groceries", Type: "expense"})

	fixture.transactions.listSummaries = func(
		ctx context.Context,
		userID string,
		page port.TransactionSummaryQuery,
	) (port.TransactionSummaryPage, error) {
		summaries := make([]entity.TransactionSummary, 0, len(fixture.summaries))
		for _, summary := range fixture.summaries {
			summaries = append(summaries, summary)
		}
		return port.TransactionSummaryPage{Summaries: summaries}, nil
	}
	fixture.transactions.listStatementEntries = func(
		ctx context.Context,
		userID string,
		accountID string,
		page port.StatementEntryQuery,
	) (port.StatementEntryPage, error) {
		entries := make([]entity.AccountStatementEntry, 0)
		for _, entry := range fixture.entries {
			if entry.AccountID == accountID {
				entries = append(entries, entry)
			}
		}
		return port.StatementEntryPage{Entries: entries}, nil
	}
	fixture.transactions.listReversedEntries = func(
		ctx context.Context,
		userID string,
		page port.ReversedEntryQuery,
	) (port.ReversedEntryPage, error) {
		entries := make([]entity.ReversedEntry, 0, len(fixture.reversedEntries))
		for _, entry := range fixture.reversedEntries {
			entries = append(entries, entry)
		}
		return port.ReversedEntryPage{Entries: entries}, nil
	}

	fixture.unitOfWork.commitFn = func(ctx context.Context, plan port.LedgerPlan) error {
		if plan.Reversal == nil {
			return errors.New("unexpected create plan")
		}
		if fixture.transactions.detail.Transaction.ReversedAt != nil {
			return port.ErrConditionFailed
		}

		for _, delta := range plan.BalanceDeltas {
			current := fixture.balances[delta.AccountID]
			fixture.balances[delta.AccountID] = current.Add(delta.Amount)
		}

		reversedAt := plan.Reversal.ReversedAt
		reversedByOccurredAt := plan.Transaction.OccurredAt
		fixture.transactions.detail.Transaction.ReversedAt = &reversedAt
		fixture.transactions.detail.Transaction.ReversedByTransactionID = plan.Transaction.ID
		fixture.transactions.detail.Transaction.ReversedByOccurredAt = &reversedByOccurredAt

		originalOccurredAt := entity.FormatOccurredAt(plan.Reversal.OriginalOccurredAt)
		delete(fixture.summaries, "TRANSACTION_SUMMARY#"+originalOccurredAt+"#"+plan.Reversal.OriginalID)
		for _, posting := range plan.Reversal.OriginalPostings {
			delete(fixture.entries, "ACCOUNT_STATEMENT_ENTRY#"+posting.AccountID+"#"+originalOccurredAt+"#"+posting.ID)
		}
		fixture.reversedEntries["REVERSED_ENTRY#"+originalOccurredAt+"#"+plan.Reversal.OriginalID] = plan.Reversal.ReversedEntry

		return nil
	}

	return fixture
}

func standardReverseRequest() ReverseTransactionRequest {
	return ReverseTransactionRequest{
		UserID:             "user-1",
		ID:                 "orig-id",
		OriginalOccurredAt: "2026-11-20T09:41:00+08:00",
		OccurredAt:         "2026-12-02T18:15:00+08:00",
	}
}

func TestReverseTransaction_Execute(t *testing.T) {
	t.Run("reverses transaction and restores balances while deleting original projections", func(t *testing.T) {
		fixture := newReversalFixture(t)
		useCase := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		got, err := useCase.Execute(context.Background(), standardReverseRequest())
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if _, err := uuid.Parse(got.ID); err != nil {
			t.Errorf("parse id: %v", err)
		}
		wantOccurredAt := time.Date(2026, 12, 2, 10, 15, 0, 0, time.UTC)
		if !got.OccurredAt.Equal(wantOccurredAt) {
			t.Errorf("got %v, want %v", got.OccurredAt, wantOccurredAt)
		}

		if fixture.transactions.findOneCalls != 1 {
			t.Fatalf("got %d find calls, want %d", fixture.transactions.findOneCalls, 1)
		}
		if fixture.transactions.findOneUserID != "user-1" || fixture.transactions.findOneID != "orig-id" {
			t.Errorf("got find %q %q, want user-1 orig-id", fixture.transactions.findOneUserID, fixture.transactions.findOneID)
		}
		wantOriginalOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
		if !fixture.transactions.findOneOccurredAt.Equal(wantOriginalOccurredAt) {
			t.Errorf("got %v, want %v", fixture.transactions.findOneOccurredAt, wantOriginalOccurredAt)
		}

		if fixture.unitOfWork.commitCalls != 1 {
			t.Fatalf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 1)
		}
		plan := fixture.unitOfWork.plans[0]

		if plan.Transaction.ID != got.ID {
			t.Errorf("got %v, want %v", plan.Transaction.ID, got.ID)
		}
		if plan.Transaction.Description != "Weekly groceries" {
			t.Errorf("got %v, want %v", plan.Transaction.Description, "Weekly groceries")
		}
		if !plan.Transaction.OccurredAt.Equal(wantOccurredAt) {
			t.Errorf("got %v, want %v", plan.Transaction.OccurredAt, wantOccurredAt)
		}
		if plan.Transaction.CreatedAt.IsZero() {
			t.Error("got zero created_at, want non-zero")
		}
		if plan.Transaction.ReversedAt != nil || plan.Transaction.ReversedByTransactionID != "" {
			t.Errorf("got reversal markers %+v, want none", plan.Transaction)
		}
		if plan.Transaction.ReversesTransactionID != "orig-id" {
			t.Errorf("got reverses_transaction_id %v, want orig-id", plan.Transaction.ReversesTransactionID)
		}
		if plan.Transaction.ReversesOccurredAt == nil || !plan.Transaction.ReversesOccurredAt.Equal(wantOriginalOccurredAt) {
			t.Errorf("got reverses_occurred_at %v, want %v", plan.Transaction.ReversesOccurredAt, wantOriginalOccurredAt)
		}

		if len(plan.Postings) != 2 {
			t.Fatalf("got %d postings, want %d", len(plan.Postings), 2)
		}
		if plan.Postings[0].ID == "post-1" || plan.Postings[1].ID == "post-2" || plan.Postings[0].ID == plan.Postings[1].ID {
			t.Errorf("got posting ids %q, %q, want fresh distinct ids", plan.Postings[0].ID, plan.Postings[1].ID)
		}
		for _, posting := range plan.Postings {
			if posting.TransactionID != got.ID {
				t.Errorf("got %v, want %v", posting.TransactionID, got.ID)
			}
			if _, err := uuid.Parse(posting.ID); err != nil {
				t.Errorf("parse posting id: %v", err)
			}
		}
		if plan.Postings[0].AccountID != "cash-id" || plan.Postings[0].Amount.String() != "1250" {
			t.Errorf("got posting %+v", plan.Postings[0])
		}
		if plan.Postings[1].AccountID != "groceries-id" || plan.Postings[1].Amount.String() != "-1250" {
			t.Errorf("got posting %+v", plan.Postings[1])
		}

		if len(plan.BalanceDeltas) != 2 {
			t.Fatalf("got %d balance deltas, want %d", len(plan.BalanceDeltas), 2)
		}
		if plan.BalanceDeltas[0].AccountID != "cash-id" || plan.BalanceDeltas[0].Amount.String() != "1250" {
			t.Errorf("got delta %+v", plan.BalanceDeltas[0])
		}
		if plan.BalanceDeltas[1].AccountID != "groceries-id" || plan.BalanceDeltas[1].Amount.String() != "-1250" {
			t.Errorf("got delta %+v", plan.BalanceDeltas[1])
		}

		if plan.Summary != (entity.TransactionSummary{}) {
			t.Errorf("got summary %+v, want zero", plan.Summary)
		}
		if len(plan.StatementEntries) != 0 {
			t.Errorf("got %d statement entries, want %d", len(plan.StatementEntries), 0)
		}
		if plan.Idempotency != (port.IdempotencyRecord{}) {
			t.Errorf("got idempotency %+v, want zero", plan.Idempotency)
		}

		if plan.Reversal == nil {
			t.Fatal("got nil reversal plan, want non-nil")
		}
		if plan.Reversal.OriginalID != "orig-id" {
			t.Errorf("got %v, want %v", plan.Reversal.OriginalID, "orig-id")
		}
		if !plan.Reversal.OriginalOccurredAt.Equal(wantOriginalOccurredAt) {
			t.Errorf("got %v, want %v", plan.Reversal.OriginalOccurredAt, wantOriginalOccurredAt)
		}
		if !plan.Reversal.ReversedAt.Equal(plan.Transaction.CreatedAt) {
			t.Errorf("got %v, want %v", plan.Reversal.ReversedAt, plan.Transaction.CreatedAt)
		}
		if len(plan.Reversal.OriginalPostings) != 2 {
			t.Fatalf("got %d original postings, want %d", len(plan.Reversal.OriginalPostings), 2)
		}
		if plan.Reversal.OriginalPostings[0].ID != "post-1" || plan.Reversal.OriginalPostings[1].ID != "post-2" {
			t.Errorf("got original postings %+v", plan.Reversal.OriginalPostings)
		}

		projection := plan.Reversal.ReversedEntry
		if projection.OriginalID != "orig-id" || projection.ReversalID != got.ID {
			t.Errorf("got projection ids %+v", projection)
		}
		if !projection.OriginalOccurredAt.Equal(wantOriginalOccurredAt) || !projection.ReversalOccurredAt.Equal(wantOccurredAt) {
			t.Errorf("got projection occurred_at %+v", projection)
		}
		if projection.Description != "Weekly groceries" {
			t.Errorf("got projection description %q", projection.Description)
		}
		if projection.OriginalDisplayAmount.String() != "-1250" || projection.OriginalDisplayAccountID != "cash-id" ||
			projection.OriginalDisplayKind != entity.DisplayKindExpense || projection.OriginalDisplayAccountCount != 2 {
			t.Errorf("got original projection display %+v", projection)
		}
		if projection.ReversalDisplayAmount.String() != "1250" || projection.ReversalDisplayAccountID != "cash-id" ||
			projection.ReversalKind != entity.ReversalKind || projection.ReversalDisplayAccountCount != 2 {
			t.Errorf("got reversal projection display %+v", projection)
		}
		if fixture.transactions.findSummaryCalls != 1 {
			t.Errorf("got %d summary lookups, want %d", fixture.transactions.findSummaryCalls, 1)
		}
		if fixture.transactions.findSummaryID != "orig-id" || !fixture.transactions.findSummaryOccurredAt.Equal(wantOriginalOccurredAt) {
			t.Errorf("got summary lookup %q %v", fixture.transactions.findSummaryID, fixture.transactions.findSummaryOccurredAt)
		}

		for accountID, balance := range fixture.balances {
			if !balance.IsZero() {
				t.Errorf("got %s balance %v, want %v", accountID, balance.String(), "0")
			}
		}
		if len(fixture.summaries) != 0 {
			t.Errorf("got summaries %v, want empty", fixture.summaries)
		}
		if len(fixture.entries) != 0 {
			t.Errorf("got entries %v, want empty", fixture.entries)
		}

		detail, err := NewGetTransaction(fixture.transactions, fixture.accounts).Execute(context.Background(), GetTransactionRequest{
			UserID:     "user-1",
			ID:         "orig-id",
			OccurredAt: "2026-11-20T09:41:00+08:00",
		})
		if err != nil {
			t.Fatalf("detail: got %v, want %v", err, nil)
		}
		if detail.Transaction.ReversedAt == nil || !detail.Transaction.ReversedAt.Equal(plan.Reversal.ReversedAt) {
			t.Errorf("got reversed_at %v, want %v", detail.Transaction.ReversedAt, plan.Reversal.ReversedAt)
		}
		if detail.Transaction.ReversedByTransactionID != got.ID {
			t.Errorf("got %v, want %v", detail.Transaction.ReversedByTransactionID, got.ID)
		}
		if detail.Transaction.ReversedByOccurredAt == nil || !detail.Transaction.ReversedByOccurredAt.Equal(wantOccurredAt) {
			t.Errorf("got reversed_by_occurred_at %v, want %v", detail.Transaction.ReversedByOccurredAt, wantOccurredAt)
		}
		if len(detail.Postings) != 2 {
			t.Errorf("got %d detail postings, want %d", len(detail.Postings), 2)
		}
	})

	t.Run("reverses split transaction across three accounts and restores balances", func(t *testing.T) {
		fixture := newReversalFixture(t)
		originalOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
		originalCreatedAt := time.Date(2026, 11, 20, 1, 42, 0, 0, time.UTC)
		fixture.balances = map[string]valueobject.Decimal{
			"cash-id":      mustDecimal(t, "-850.00"),
			"groceries-id": mustDecimal(t, "600.00"),
			"transport-id": mustDecimal(t, "250.00"),
		}
		splitSummary := entity.TransactionSummary{
			ID:                  "orig-id",
			TransactionID:       "orig-id",
			Description:         "Split shopping",
			OccurredAt:          originalOccurredAt,
			DisplayAmount:       mustDecimal(t, "-850.00"),
			DisplayAccountID:    "cash-id",
			DisplayKind:         entity.DisplayKindSplit,
			DisplayAccountCount: 3,
		}
		fixture.summaries = map[string]entity.TransactionSummary{
			"TRANSACTION_SUMMARY#2026-11-20T01:41:00Z#orig-id": splitSummary,
		}
		fixture.transactions.summary = splitSummary
		fixture.entries = map[string]entity.AccountStatementEntry{
			"ACCOUNT_STATEMENT_ENTRY#cash-id#2026-11-20T01:41:00Z#post-1": {
				ID: "post-1", TransactionID: "orig-id", AccountID: "cash-id",
				Amount: mustDecimal(t, "-850.00"), Description: "Split shopping", TransactionOccurredAt: originalOccurredAt,
			},
			"ACCOUNT_STATEMENT_ENTRY#groceries-id#2026-11-20T01:41:00Z#post-2": {
				ID: "post-2", TransactionID: "orig-id", AccountID: "groceries-id",
				Amount: mustDecimal(t, "600.00"), Description: "Split shopping", TransactionOccurredAt: originalOccurredAt,
			},
			"ACCOUNT_STATEMENT_ENTRY#transport-id#2026-11-20T01:41:00Z#post-3": {
				ID: "post-3", TransactionID: "orig-id", AccountID: "transport-id",
				Amount: mustDecimal(t, "250.00"), Description: "Split shopping", TransactionOccurredAt: originalOccurredAt,
			},
		}
		fixture.transactions.detail = port.TransactionDetail{
			Transaction: entity.Transaction{
				ID:          "orig-id",
				Description: "Split shopping",
				OccurredAt:  originalOccurredAt,
				CreatedAt:   originalCreatedAt,
			},
			Postings: []entity.Posting{
				{ID: "post-1", TransactionID: "orig-id", AccountID: "cash-id", Amount: mustDecimal(t, "-850.00")},
				{ID: "post-2", TransactionID: "orig-id", AccountID: "groceries-id", Amount: mustDecimal(t, "600.00")},
				{ID: "post-3", TransactionID: "orig-id", AccountID: "transport-id", Amount: mustDecimal(t, "250.00")},
			},
		}
		fixture.accounts.seed("user-1", account.Account{ID: "transport-id", Name: "Transport", Type: "expense"})
		useCase := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		got, err := useCase.Execute(context.Background(), standardReverseRequest())
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if fixture.unitOfWork.commitCalls != 1 {
			t.Fatalf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 1)
		}
		plan := fixture.unitOfWork.plans[0]
		if plan.Transaction.ID != got.ID || plan.Transaction.Description != "Split shopping" {
			t.Errorf("got transaction %+v", plan.Transaction)
		}
		if len(plan.Postings) != 3 {
			t.Fatalf("got %d postings, want %d", len(plan.Postings), 3)
		}
		wantPostings := []struct {
			accountID string
			amount    string
		}{
			{accountID: "cash-id", amount: "850"},
			{accountID: "groceries-id", amount: "-600"},
			{accountID: "transport-id", amount: "-250"},
		}
		postingIDs := make(map[string]struct{}, len(plan.Postings))
		for index, posting := range plan.Postings {
			if posting.ID == "post-1" || posting.ID == "post-2" || posting.ID == "post-3" {
				t.Errorf("got reused posting id %v", posting.ID)
			}
			if _, exists := postingIDs[posting.ID]; exists {
				t.Errorf("got duplicate posting id %v", posting.ID)
			}
			postingIDs[posting.ID] = struct{}{}
			if posting.AccountID != wantPostings[index].accountID || posting.Amount.String() != wantPostings[index].amount {
				t.Errorf("got posting %+v, want %+v", posting, wantPostings[index])
			}
		}
		if len(plan.BalanceDeltas) != 3 {
			t.Fatalf("got %d balance deltas, want %d", len(plan.BalanceDeltas), 3)
		}
		for index, delta := range plan.BalanceDeltas {
			if delta.AccountID != wantPostings[index].accountID || delta.Amount.String() != wantPostings[index].amount {
				t.Errorf("got delta %+v, want %+v", delta, wantPostings[index])
			}
		}
		if plan.Reversal == nil || len(plan.Reversal.OriginalPostings) != 3 {
			t.Fatalf("got reversal plan %+v, want 3 original postings", plan.Reversal)
		}
		itemCount := len(plan.Postings) + len(plan.BalanceDeltas) + len(plan.Reversal.OriginalPostings) + 4
		if itemCount > 100 {
			t.Errorf("got %d transact items, want at most 100", itemCount)
		}
		if plan.Reversal.ReversedEntry.OriginalDisplayKind != entity.DisplayKindSplit ||
			plan.Reversal.ReversedEntry.OriginalDisplayAmount.String() != "-850" {
			t.Errorf("got split projection %+v", plan.Reversal.ReversedEntry)
		}
		for accountID, balance := range fixture.balances {
			if !balance.IsZero() {
				t.Errorf("got %s balance %v, want zero", accountID, balance.String())
			}
		}
		if len(fixture.summaries) != 0 || len(fixture.entries) != 0 {
			t.Errorf("got summaries %v entries %v, want empty", fixture.summaries, fixture.entries)
		}
	})

	t.Run("keeps reversal within transaction item limit at 32 postings", func(t *testing.T) {
		fixture := newReversalFixture(t)
		originalOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
		originalCreatedAt := time.Date(2026, 11, 20, 1, 42, 0, 0, time.UTC)
		fixture.balances = make(map[string]valueobject.Decimal, entity.MaxPostings)
		fixture.entries = make(map[string]entity.AccountStatementEntry, entity.MaxPostings)
		maxSummary := entity.TransactionSummary{
			ID:                  "orig-id",
			TransactionID:       "orig-id",
			Description:         "Maximum split",
			OccurredAt:          originalOccurredAt,
			DisplayAmount:       mustDecimal(t, "-16"),
			DisplayAccountID:    "account-00",
			DisplayKind:         entity.DisplayKindSplit,
			DisplayAccountCount: entity.MaxPostings,
		}
		fixture.summaries = map[string]entity.TransactionSummary{
			"TRANSACTION_SUMMARY#2026-11-20T01:41:00Z#orig-id": maxSummary,
		}
		fixture.transactions.summary = maxSummary
		postings := make([]entity.Posting, 0, entity.MaxPostings)
		originalOccurredAtKey := entity.FormatOccurredAt(originalOccurredAt)
		for index := 0; index < entity.MaxPostings; index++ {
			accountID := fmt.Sprintf("account-%02d", index)
			accountType := account.AccountType("asset")
			amount := "-1"
			if index >= entity.MaxPostings/2 {
				accountType = "expense"
				amount = "1"
			}
			fixture.accounts.seed("user-1", account.Account{ID: accountID, Name: accountID, Type: accountType})
			fixture.balances[accountID] = mustDecimal(t, amount)
			postingID := fmt.Sprintf("post-%02d", index)
			postings = append(postings, entity.Posting{
				ID:            postingID,
				TransactionID: "orig-id",
				AccountID:     accountID,
				Amount:        mustDecimal(t, amount),
			})
			fixture.entries["ACCOUNT_STATEMENT_ENTRY#"+accountID+"#"+originalOccurredAtKey+"#"+postingID] = entity.AccountStatementEntry{
				ID:            postingID,
				TransactionID: "orig-id",
				AccountID:     accountID,
				Amount:        mustDecimal(t, amount),
				Description:   "Maximum split",

				TransactionOccurredAt: originalOccurredAt,
			}
		}
		fixture.transactions.detail = port.TransactionDetail{
			Transaction: entity.Transaction{
				ID:          "orig-id",
				Description: "Maximum split",
				OccurredAt:  originalOccurredAt,
				CreatedAt:   originalCreatedAt,
			},
			Postings: postings,
		}
		useCase := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		if _, err := useCase.Execute(context.Background(), standardReverseRequest()); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		plan := fixture.unitOfWork.plans[0]
		if len(plan.Postings) != entity.MaxPostings || len(plan.BalanceDeltas) != entity.MaxPostings {
			t.Fatalf("got %d postings and %d deltas, want %d each", len(plan.Postings), len(plan.BalanceDeltas), entity.MaxPostings)
		}
		itemCount := len(plan.Postings) + len(plan.BalanceDeltas) + len(plan.Reversal.OriginalPostings) + 4
		if itemCount != 100 {
			t.Errorf("got %d transact items, want %d", itemCount, 100)
		}
		if plan.Reversal.ReversedEntry.OriginalID != "orig-id" || plan.Reversal.ReversedEntry.ReversalID != plan.Transaction.ID {
			t.Errorf("got paired projection %+v", plan.Reversal.ReversedEntry)
		}
		if len(fixture.entries) != 0 {
			t.Errorf("got %d entries, want empty", len(fixture.entries))
		}
	})

	t.Run("second reversal conflicts and writes nothing", func(t *testing.T) {
		fixture := newReversalFixture(t)
		useCase := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		first, err := useCase.Execute(context.Background(), standardReverseRequest())
		if err != nil {
			t.Fatalf("first: got %v, want %v", err, nil)
		}
		if fixture.unitOfWork.commitCalls != 1 {
			t.Fatalf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 1)
		}

		_, err = useCase.Execute(context.Background(), standardReverseRequest())
		if !errors.Is(err, port.ErrTransactionAlreadyReversed) {
			t.Errorf("got %v, want %v", err, port.ErrTransactionAlreadyReversed)
		}
		if fixture.unitOfWork.commitCalls != 1 {
			t.Errorf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 1)
		}
		if fixture.transactions.detail.Transaction.ReversedByTransactionID != first.ID {
			t.Errorf("got %v, want %v", fixture.transactions.detail.Transaction.ReversedByTransactionID, first.ID)
		}
		for accountID, balance := range fixture.balances {
			if !balance.IsZero() {
				t.Errorf("got %s balance %v, want zero", accountID, balance.String())
			}
		}
		if len(fixture.summaries) != 0 || len(fixture.entries) != 0 {
			t.Errorf("got summaries %v entries %v, want empty", fixture.summaries, fixture.entries)
		}
		if len(fixture.reversedEntries) != 1 {
			t.Fatalf("got %d reversed entries, want %d", len(fixture.reversedEntries), 1)
		}
		entry := fixture.reversedEntries["REVERSED_ENTRY#2026-11-20T01:41:00Z#orig-id"]
		if entry.ReversalID != first.ID {
			t.Errorf("got projection reversal %v, want %v", entry.ReversalID, first.ID)
		}
	})

	t.Run("lists paired rows and keeps both out of All, statements, balances and dashboard", func(t *testing.T) {
		fixture := newReversalFixture(t)
		reverse := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		first, err := reverse.Execute(context.Background(), standardReverseRequest())
		if err != nil {
			t.Fatalf("reverse: got %v, want %v", err, nil)
		}

		activity, err := NewListActivity(fixture.transactions, fixture.accounts).Execute(context.Background(), ListActivityRequest{
			UserID: "user-1",
			Limit:  40,
		})
		if err != nil {
			t.Fatalf("activity: got %v, want %v", err, nil)
		}
		if len(activity.Items) != 0 {
			t.Errorf("got %d activity items, want 0", len(activity.Items))
		}

		statement, err := NewGetAccountStatement(fixture.transactions, fixture.accounts).Execute(
			context.Background(),
			GetAccountStatementRequest{UserID: "user-1", AccountID: "cash-id", Limit: 40},
		)
		if err != nil {
			t.Fatalf("statement: got %v, want %v", err, nil)
		}
		if len(statement.Items) != 0 {
			t.Errorf("got %d statement entries, want 0", len(statement.Items))
		}

		balanceRepository := newFakeBalanceRepository()
		for accountID, balance := range fixture.balances {
			balanceRepository.seed(accountID, entity.Balance{AccountID: accountID, Balance: balance})
		}
		dashboard, err := NewGetDashboard(fixture.accounts, balanceRepository).Execute(
			context.Background(),
			GetDashboardRequest{UserID: "user-1"},
		)
		if err != nil {
			t.Fatalf("dashboard: got %v, want %v", err, nil)
		}
		for _, item := range dashboard.Items {
			if !item.Balance.IsZero() {
				t.Errorf("got %s dashboard balance %v, want 0", item.ID, item.Balance.String())
			}
		}

		reversed, err := NewListReversedEntries(fixture.transactions, fixture.accounts).Execute(context.Background(), ListReversedEntriesRequest{
			UserID: "user-1",
			Limit:  40,
		})
		if err != nil {
			t.Fatalf("reversed list: got %v, want %v", err, nil)
		}
		if len(reversed.Rows) != 2 {
			t.Fatalf("got %d reversed rows, want %d", len(reversed.Rows), 2)
		}

		originalItem := reversed.Rows[0]
		original := originalItem.Row
		wantOriginalOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
		wantReversalOccurredAt := time.Date(2026, 12, 2, 10, 15, 0, 0, time.UTC)
		if original.ID != "orig-id" || original.TransactionID != "orig-id" || original.RowType != entity.ReversedRowTypeOriginal {
			t.Errorf("got original row %+v", original)
		}
		if original.OccurredAt.Equal(wantReversalOccurredAt) || !original.OccurredAt.Equal(wantOriginalOccurredAt) {
			t.Errorf("got original occurred_at %v, want %v", original.OccurredAt, wantOriginalOccurredAt)
		}
		if original.DisplayAmount.String() != "-1250" || original.DisplayKind != entity.DisplayKindExpense ||
			original.DisplayAccountID != "cash-id" || original.DisplayAccountCount != 2 {
			t.Errorf("got original row display %+v", original)
		}
		if original.ReversedByTransactionID != first.ID || original.ReversedByOccurredAt == nil ||
			!original.ReversedByOccurredAt.Equal(wantReversalOccurredAt) {
			t.Errorf("got original row reversal link %+v", original)
		}
		if originalItem.DisplayAccount == nil || originalItem.DisplayAccount.Name != "Cash" {
			t.Errorf("got original metadata %+v", originalItem.DisplayAccount)
		}

		reversalItem := reversed.Rows[1]
		reversal := reversalItem.Row
		if reversal.ID != first.ID || reversal.TransactionID != first.ID ||
			reversal.RowType != entity.ReversedRowTypeReversal {
			t.Errorf("got reversal row %+v", reversal)
		}
		if !reversal.OccurredAt.Equal(wantReversalOccurredAt) {
			t.Errorf("got reversal occurred_at %v, want %v", reversal.OccurredAt, wantReversalOccurredAt)
		}
		if reversal.DisplayAmount.String() != "1250" || reversal.DisplayKind != entity.DisplayKind(entity.ReversalKind) ||
			reversal.DisplayAccountID != "cash-id" || reversal.DisplayAccountCount != 2 {
			t.Errorf("got reversal row display %+v", reversal)
		}
		if reversal.ReversesTransactionID != "orig-id" || reversal.ReversesOccurredAt == nil ||
			!reversal.ReversesOccurredAt.Equal(wantOriginalOccurredAt) {
			t.Errorf("got reversal row original link %+v", reversal)
		}
		if reversalItem.DisplayAccount == nil || reversalItem.DisplayAccount.Name != "Cash" {
			t.Errorf("got reversal metadata %+v", reversalItem.DisplayAccount)
		}
	})

	t.Run("aggregates repeated account legs", func(t *testing.T) {
		fixture := newReversalFixture(t)
		fixture.transactions.detail = port.TransactionDetail{
			Transaction: entity.Transaction{
				ID:          "orig-id",
				Description: "Repeated cash legs",
				OccurredAt:  time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC),
				CreatedAt:   time.Date(2026, 11, 20, 1, 42, 0, 0, time.UTC),
			},
			Postings: []entity.Posting{
				{ID: "post-1", TransactionID: "orig-id", AccountID: "cash-id", Amount: mustDecimal(t, "25")},
				{ID: "post-2", TransactionID: "orig-id", AccountID: "cash-id", Amount: mustDecimal(t, "-25")},
			},
		}
		useCase := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		if _, err := useCase.Execute(context.Background(), standardReverseRequest()); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		plan := fixture.unitOfWork.plans[0]
		if len(plan.Postings) != 2 || plan.Postings[0].ID == plan.Postings[1].ID {
			t.Errorf("got postings %+v, want two distinct reversal postings", plan.Postings)
		}
		if plan.Postings[0].Amount.String() != "-25" || plan.Postings[1].Amount.String() != "25" {
			t.Errorf("got postings %+v, want negated amounts", plan.Postings)
		}
		if len(plan.BalanceDeltas) != 1 {
			t.Fatalf("got %d balance deltas, want %d", len(plan.BalanceDeltas), 1)
		}
		if plan.BalanceDeltas[0].AccountID != "cash-id" || !plan.BalanceDeltas[0].Amount.IsZero() {
			t.Errorf("got delta %+v, want zero cash delta", plan.BalanceDeltas[0])
		}
		if fixture.accounts.findByIDsCalls != 1 {
			t.Errorf("got %d account lookup calls, want %d", fixture.accounts.findByIDsCalls, 1)
		}
		if len(fixture.accounts.findByIDsIDs) != 1 || fixture.accounts.findByIDsIDs[0] != "cash-id" {
			t.Errorf("got account lookup ids %v, want [cash-id]", fixture.accounts.findByIDsIDs)
		}
	})

	t.Run("rejects invalid date-times without loading or writing", func(t *testing.T) {
		cases := []struct {
			name   string
			mutate func(request *ReverseTransactionRequest)
		}{
			{
				name: "missing original occurred_at",
				mutate: func(request *ReverseTransactionRequest) {
					request.OriginalOccurredAt = ""
				},
			},
			{
				name: "date-only original occurred_at",
				mutate: func(request *ReverseTransactionRequest) {
					request.OriginalOccurredAt = "2026-11-20"
				},
			},
			{
				name: "original occurred_at without timezone",
				mutate: func(request *ReverseTransactionRequest) {
					request.OriginalOccurredAt = "2026-11-20T09:41:00"
				},
			},
			{
				name: "invalid original occurred_at",
				mutate: func(request *ReverseTransactionRequest) {
					request.OriginalOccurredAt = "not-a-date-time"
				},
			},
			{
				name: "missing occurred_at",
				mutate: func(request *ReverseTransactionRequest) {
					request.OccurredAt = ""
				},
			},
			{
				name: "date-only occurred_at",
				mutate: func(request *ReverseTransactionRequest) {
					request.OccurredAt = "2026-12-02"
				},
			},
			{
				name: "occurred_at without timezone",
				mutate: func(request *ReverseTransactionRequest) {
					request.OccurredAt = "2026-12-02T18:15:00"
				},
			},
			{
				name: "invalid occurred_at",
				mutate: func(request *ReverseTransactionRequest) {
					request.OccurredAt = "not-a-date-time"
				},
			},
		}

		for _, testCase := range cases {
			t.Run(testCase.name, func(t *testing.T) {
				fixture := newReversalFixture(t)
				useCase := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)
				request := standardReverseRequest()
				testCase.mutate(&request)

				got, err := useCase.Execute(context.Background(), request)

				if !errors.Is(err, entity.ErrInvalidOccurredAt) {
					t.Errorf("got %v, want %v", err, entity.ErrInvalidOccurredAt)
				}
				if got != (ReverseTransactionResponse{}) {
					t.Errorf("got %+v, want zero response", got)
				}
				if fixture.transactions.findOneCalls != 0 {
					t.Errorf("got %d find calls, want %d", fixture.transactions.findOneCalls, 0)
				}
				if fixture.unitOfWork.commitCalls != 0 {
					t.Errorf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 0)
				}
			})
		}
	})

	t.Run("rejects missing original transaction", func(t *testing.T) {
		fixture := newReversalFixture(t)
		fixture.transactions.findOneErr = port.ErrTransactionNotFound
		useCase := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		_, err := useCase.Execute(context.Background(), standardReverseRequest())

		if !errors.Is(err, port.ErrTransactionNotFound) {
			t.Errorf("got %v, want %v", err, port.ErrTransactionNotFound)
		}
		if fixture.unitOfWork.commitCalls != 0 {
			t.Errorf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 0)
		}
	})

	t.Run("propagates missing original summary without writing", func(t *testing.T) {
		fixture := newReversalFixture(t)
		fixture.transactions.findSummaryErr = port.ErrTransactionNotFound
		useCase := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		_, err := useCase.Execute(context.Background(), standardReverseRequest())

		if !errors.Is(err, port.ErrTransactionNotFound) {
			t.Errorf("got %v, want %v", err, port.ErrTransactionNotFound)
		}
		if fixture.unitOfWork.commitCalls != 0 {
			t.Errorf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 0)
		}
	})

	t.Run("rejects original that is already reversed before writing", func(t *testing.T) {
		fixture := newReversalFixture(t)
		reversedAt := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
		fixture.transactions.detail.Transaction.ReversedAt = &reversedAt
		fixture.transactions.detail.Transaction.ReversedByTransactionID = "reversal-1"
		useCase := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		_, err := useCase.Execute(context.Background(), standardReverseRequest())

		if !errors.Is(err, port.ErrTransactionAlreadyReversed) {
			t.Errorf("got %v, want %v", err, port.ErrTransactionAlreadyReversed)
		}
		if fixture.unitOfWork.commitCalls != 0 {
			t.Errorf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 0)
		}
	})

	t.Run("rejects missing account without writing", func(t *testing.T) {
		fixture := newReversalFixture(t)
		delete(fixture.accounts.accounts, "user-1\x00groceries-id")
		useCase := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		_, err := useCase.Execute(context.Background(), standardReverseRequest())

		if !errors.Is(err, account.ErrAccountNotFound) {
			t.Errorf("got %v, want %v", err, account.ErrAccountNotFound)
		}
		if fixture.accounts.findByIDsCalls != 1 {
			t.Errorf("got %d account lookup calls, want %d", fixture.accounts.findByIDsCalls, 1)
		}
		if fixture.unitOfWork.commitCalls != 0 {
			t.Errorf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 0)
		}
		if fixture.balances["cash-id"].String() != "-1250" || fixture.balances["groceries-id"].String() != "1250" {
			t.Errorf("got balances %+v, want unchanged", fixture.balances)
		}
		if len(fixture.summaries) != 1 || len(fixture.entries) != 2 || len(fixture.reversedEntries) != 0 {
			t.Errorf("got summaries %v entries %v reversed %v, want unchanged", fixture.summaries, fixture.entries, fixture.reversedEntries)
		}
	})

	t.Run("propagates account lookup error without writing", func(t *testing.T) {
		fixture := newReversalFixture(t)
		boom := errors.New("boom")
		fixture.accounts.findByIDsErr = boom
		useCase := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		_, err := useCase.Execute(context.Background(), standardReverseRequest())

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
		if fixture.unitOfWork.commitCalls != 0 {
			t.Errorf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 0)
		}
	})

	t.Run("reverses transaction with tombstoned posting account without un-deleting it", func(t *testing.T) {
		fixture := newReversalFixture(t)
		deletedAt := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
		fixture.accounts.seed("user-1", account.Account{
			ID:        "groceries-id",
			Name:      "Groceries",
			Type:      "expense",
			DeletedAt: &deletedAt,
		})
		useCase := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		got, err := useCase.Execute(context.Background(), standardReverseRequest())
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if fixture.accounts.findByIDsCalls != 1 {
			t.Errorf("got %d account lookup calls, want %d", fixture.accounts.findByIDsCalls, 1)
		}
		wantLookupIDs := []string{"cash-id", "groceries-id"}
		if len(fixture.accounts.findByIDsIDs) != len(wantLookupIDs) {
			t.Fatalf("got account lookup ids %v, want %v", fixture.accounts.findByIDsIDs, wantLookupIDs)
		}
		for index, wantID := range wantLookupIDs {
			if fixture.accounts.findByIDsIDs[index] != wantID {
				t.Errorf("got account lookup id %q, want %q", fixture.accounts.findByIDsIDs[index], wantID)
			}
		}
		if fixture.unitOfWork.commitCalls != 1 {
			t.Fatalf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 1)
		}

		plan := fixture.unitOfWork.plans[0]
		if len(plan.BalanceDeltas) != 2 {
			t.Fatalf("got %d balance deltas, want %d", len(plan.BalanceDeltas), 2)
		}
		if plan.BalanceDeltas[1].AccountID != "groceries-id" || plan.BalanceDeltas[1].Amount.String() != "-1250" {
			t.Errorf("got tombstoned account delta %+v, want groceries-id -1250", plan.BalanceDeltas[1])
		}
		if len(plan.Postings) != 2 || plan.Postings[1].AccountID != "groceries-id" || plan.Postings[1].Amount.String() != "-1250" {
			t.Errorf("got reversal postings %+v, want groceries-id -1250", plan.Postings)
		}
		for accountID, balance := range fixture.balances {
			if !balance.IsZero() {
				t.Errorf("got %s balance %v, want zero", accountID, balance.String())
			}
		}
		if len(fixture.summaries) != 0 {
			t.Errorf("got summaries %v, want empty", fixture.summaries)
		}
		if len(fixture.entries) != 0 {
			t.Errorf("got entries %v, want empty", fixture.entries)
		}
		if len(fixture.reversedEntries) != 1 {
			t.Fatalf("got %d reversed entries, want %d", len(fixture.reversedEntries), 1)
		}
		entry := fixture.reversedEntries["REVERSED_ENTRY#2026-11-20T01:41:00Z#orig-id"]
		if entry.ReversalID != got.ID || entry.OriginalID != "orig-id" {
			t.Errorf("got projection links %+v, want original orig-id reversal %v", entry, got.ID)
		}
		if plan.Transaction.ReversesTransactionID != "orig-id" || plan.Transaction.ReversesOccurredAt == nil {
			t.Errorf("got reversal back-links %+v", plan.Transaction)
		}

		stored, ok := fixture.accounts.accounts["user-1\x00groceries-id"]
		if !ok {
			t.Fatal("got tombstoned account removed, want retained")
		}
		if stored.DeletedAt == nil || !stored.DeletedAt.Equal(deletedAt) {
			t.Errorf("got deleted_at %v, want %v", stored.DeletedAt, deletedAt)
		}

		detail, err := NewGetTransaction(fixture.transactions, fixture.accounts).Execute(context.Background(), GetTransactionRequest{
			UserID:     "user-1",
			ID:         "orig-id",
			OccurredAt: "2026-11-20T09:41:00+08:00",
		})
		if err != nil {
			t.Fatalf("detail: got %v, want %v", err, nil)
		}
		if detail.Transaction.ReversedByTransactionID != got.ID || detail.Transaction.ReversedByOccurredAt == nil {
			t.Errorf("got original detail links %+v, want reversal %v", detail.Transaction, got.ID)
		}
		if detail.Transaction.ReversedByOccurredAt == nil || !detail.Transaction.ReversedByOccurredAt.Equal(got.OccurredAt) {
			t.Errorf("got reversed_by_occurred_at %v, want %v", detail.Transaction.ReversedByOccurredAt, got.OccurredAt)
		}
	})

	t.Run("reverses split transaction with one tombstoned posting account", func(t *testing.T) {
		fixture := newReversalFixture(t)
		originalOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
		originalCreatedAt := time.Date(2026, 11, 20, 1, 42, 0, 0, time.UTC)
		deletedAt := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
		fixture.balances = map[string]valueobject.Decimal{
			"cash-id":      mustDecimal(t, "-850.00"),
			"groceries-id": mustDecimal(t, "600.00"),
			"transport-id": mustDecimal(t, "250.00"),
		}
		splitSummary := entity.TransactionSummary{
			ID:                  "orig-id",
			TransactionID:       "orig-id",
			Description:         "Split dinner",
			OccurredAt:          originalOccurredAt,
			DisplayAmount:       mustDecimal(t, "-850.00"),
			DisplayAccountID:    "cash-id",
			DisplayKind:         entity.DisplayKindSplit,
			DisplayAccountCount: 3,
		}
		fixture.summaries = map[string]entity.TransactionSummary{
			"TRANSACTION_SUMMARY#2026-11-20T01:41:00Z#orig-id": splitSummary,
		}
		fixture.transactions.summary = splitSummary
		fixture.entries = map[string]entity.AccountStatementEntry{
			"ACCOUNT_STATEMENT_ENTRY#cash-id#2026-11-20T01:41:00Z#post-1": {
				ID: "post-1", TransactionID: "orig-id", AccountID: "cash-id",
				Amount: mustDecimal(t, "-850.00"), Description: "Split dinner", TransactionOccurredAt: originalOccurredAt,
			},
			"ACCOUNT_STATEMENT_ENTRY#groceries-id#2026-11-20T01:41:00Z#post-2": {
				ID: "post-2", TransactionID: "orig-id", AccountID: "groceries-id",
				Amount: mustDecimal(t, "600.00"), Description: "Split dinner", TransactionOccurredAt: originalOccurredAt,
			},
			"ACCOUNT_STATEMENT_ENTRY#transport-id#2026-11-20T01:41:00Z#post-3": {
				ID: "post-3", TransactionID: "orig-id", AccountID: "transport-id",
				Amount: mustDecimal(t, "250.00"), Description: "Split dinner", TransactionOccurredAt: originalOccurredAt,
			},
		}
		fixture.transactions.detail = port.TransactionDetail{
			Transaction: entity.Transaction{
				ID:          "orig-id",
				Description: "Split dinner",
				OccurredAt:  originalOccurredAt,
				CreatedAt:   originalCreatedAt,
			},
			Postings: []entity.Posting{
				{ID: "post-1", TransactionID: "orig-id", AccountID: "cash-id", Amount: mustDecimal(t, "-850.00")},
				{ID: "post-2", TransactionID: "orig-id", AccountID: "groceries-id", Amount: mustDecimal(t, "600.00")},
				{ID: "post-3", TransactionID: "orig-id", AccountID: "transport-id", Amount: mustDecimal(t, "250.00")},
			},
		}
		fixture.accounts.seed("user-1", account.Account{ID: "transport-id", Name: "Transport", Type: "expense", DeletedAt: &deletedAt})
		useCase := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		got, err := useCase.Execute(context.Background(), standardReverseRequest())
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if fixture.unitOfWork.commitCalls != 1 {
			t.Fatalf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 1)
		}

		plan := fixture.unitOfWork.plans[0]
		if len(plan.Postings) != 3 || len(plan.BalanceDeltas) != 3 {
			t.Fatalf("got %d postings and %d deltas, want 3 each", len(plan.Postings), len(plan.BalanceDeltas))
		}
		if plan.BalanceDeltas[2].AccountID != "transport-id" || plan.BalanceDeltas[2].Amount.String() != "-250" {
			t.Errorf("got tombstoned transport delta %+v, want transport-id -250", plan.BalanceDeltas[2])
		}
		for accountID, balance := range fixture.balances {
			if !balance.IsZero() {
				t.Errorf("got %s balance %v, want zero", accountID, balance.String())
			}
		}
		if len(fixture.summaries) != 0 || len(fixture.entries) != 0 {
			t.Errorf("got summaries %v entries %v, want empty", fixture.summaries, fixture.entries)
		}
		entry := fixture.reversedEntries["REVERSED_ENTRY#2026-11-20T01:41:00Z#orig-id"]
		if entry.ReversalID != got.ID || entry.OriginalID != "orig-id" {
			t.Errorf("got projection links %+v, want original orig-id reversal %v", entry, got.ID)
		}
		if entry.OriginalDisplayKind != entity.DisplayKindSplit || entry.ReversalDisplayAccountCount != 3 {
			t.Errorf("got split projection %+v, want 3-account split", entry)
		}
		if plan.Transaction.ReversesTransactionID != "orig-id" || plan.Transaction.ReversesOccurredAt == nil ||
			!plan.Transaction.ReversesOccurredAt.Equal(originalOccurredAt) {
			t.Errorf("got reversal back-links %+v", plan.Transaction)
		}
		stored := fixture.accounts.accounts["user-1\x00transport-id"]
		if stored.DeletedAt == nil || !stored.DeletedAt.Equal(deletedAt) {
			t.Errorf("got deleted_at %v, want %v", stored.DeletedAt, deletedAt)
		}
	})

	t.Run("reverses transaction when all posting accounts are tombstoned", func(t *testing.T) {
		fixture := newReversalFixture(t)
		deletedAt := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
		fixture.accounts.seed("user-1", account.Account{ID: "cash-id", Name: "Cash", Type: "asset", DeletedAt: &deletedAt})
		fixture.accounts.seed("user-1", account.Account{ID: "groceries-id", Name: "Groceries", Type: "expense", DeletedAt: &deletedAt})
		useCase := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		if _, err := useCase.Execute(context.Background(), standardReverseRequest()); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if fixture.unitOfWork.commitCalls != 1 {
			t.Fatalf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 1)
		}
		for accountID, balance := range fixture.balances {
			if !balance.IsZero() {
				t.Errorf("got %s balance %v, want zero", accountID, balance.String())
			}
		}
		if len(fixture.summaries) != 0 || len(fixture.entries) != 0 {
			t.Errorf("got summaries %v entries %v, want empty", fixture.summaries, fixture.entries)
		}
	})

	t.Run("condition failure maps to already reversed and writes nothing", func(t *testing.T) {
		fixture := newReversalFixture(t)
		fixture.unitOfWork.commitFn = func(ctx context.Context, plan port.LedgerPlan) error {
			return port.ErrConditionFailed
		}
		useCase := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		got, err := useCase.Execute(context.Background(), standardReverseRequest())

		if !errors.Is(err, port.ErrTransactionAlreadyReversed) {
			t.Errorf("got %v, want %v", err, port.ErrTransactionAlreadyReversed)
		}
		if got != (ReverseTransactionResponse{}) {
			t.Errorf("got %+v, want zero response", got)
		}
		if fixture.unitOfWork.commitCalls != 1 {
			t.Errorf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 1)
		}
		if fixture.transactions.detail.Transaction.ReversedAt != nil {
			t.Errorf("got reversed_at %v, want nil", fixture.transactions.detail.Transaction.ReversedAt)
		}
		if fixture.balances["cash-id"].String() != "-1250" || fixture.balances["groceries-id"].String() != "1250" {
			t.Errorf("got balances %+v, want unchanged", fixture.balances)
		}
		if len(fixture.summaries) != 1 || len(fixture.entries) != 2 {
			t.Errorf("got summaries %v entries %v, want unchanged", fixture.summaries, fixture.entries)
		}
	})

	t.Run("propagates unexpected commit error", func(t *testing.T) {
		fixture := newReversalFixture(t)
		boom := errors.New("boom")
		fixture.unitOfWork.commitFn = func(ctx context.Context, plan port.LedgerPlan) error {
			return boom
		}
		useCase := NewReverseTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		_, err := useCase.Execute(context.Background(), standardReverseRequest())

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}
