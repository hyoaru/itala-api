package ledger

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	account "github.com/hyoaru/itala-api/internal/features/account"
	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

func TestRecordTransaction_Execute(t *testing.T) {
	t.Run("records two-leg transaction and projections", func(t *testing.T) {
		fixture := newRecordFixture(t)
		fixture.seedStandardAccounts()
		useCase := NewRecordTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		got, err := useCase.Execute(context.Background(), standardRequest(t))
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if _, err := uuid.Parse(got.ID); err != nil {
			t.Errorf("parse id: %v", err)
		}
		if got.Description != "Weekly groceries" {
			t.Errorf("got %v, want %v", got.Description, "Weekly groceries")
		}
		wantOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
		if !got.OccurredAt.Equal(wantOccurredAt) {
			t.Errorf("got %v, want %v", got.OccurredAt, wantOccurredAt)
		}
		if got.DisplayAmount.String() != "-1250" {
			t.Errorf("got %v, want %v", got.DisplayAmount.String(), "-1250")
		}
		if got.DisplayAccountID != "cash-id" {
			t.Errorf("got %v, want %v", got.DisplayAccountID, "cash-id")
		}
		if got.DisplayKind != entity.DisplayKindExpense {
			t.Errorf("got %v, want %v", got.DisplayKind, entity.DisplayKindExpense)
		}
		if got.DisplayAccountCount != 2 {
			t.Errorf("got %d, want %d", got.DisplayAccountCount, 2)
		}

		if fixture.unitOfWork.commitCalls != 1 {
			t.Fatalf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 1)
		}
		plan := fixture.unitOfWork.plans[0]

		if plan.UserID != "user-1" {
			t.Errorf("got %v, want %v", plan.UserID, "user-1")
		}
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
		if entity.FormatOccurredAt(plan.Transaction.OccurredAt) != "2026-11-20T01:41:00Z" {
			t.Errorf("got key time %v, want 2026-11-20T01:41:00Z", entity.FormatOccurredAt(plan.Transaction.OccurredAt))
		}

		if len(plan.Postings) != 2 {
			t.Fatalf("got %d postings, want %d", len(plan.Postings), 2)
		}
		if plan.Postings[0].ID == plan.Postings[1].ID {
			t.Errorf("got duplicate posting ids %v", plan.Postings[0].ID)
		}
		for _, posting := range plan.Postings {
			if posting.TransactionID != got.ID {
				t.Errorf("got %v, want %v", posting.TransactionID, got.ID)
			}
			if _, err := uuid.Parse(posting.ID); err != nil {
				t.Errorf("parse posting id: %v", err)
			}
		}
		if plan.Postings[0].AccountID != "cash-id" || plan.Postings[0].Amount.String() != "-1250" {
			t.Errorf("got posting %+v", plan.Postings[0])
		}
		if plan.Postings[1].AccountID != "groceries-id" || plan.Postings[1].Amount.String() != "1250" {
			t.Errorf("got posting %+v", plan.Postings[1])
		}

		if len(plan.StatementEntries) != 2 {
			t.Fatalf("got %d statement entries, want %d", len(plan.StatementEntries), 2)
		}
		for index, entry := range plan.StatementEntries {
			if entry.ID != plan.Postings[index].ID {
				t.Errorf("entry id %v, want posting id %v", entry.ID, plan.Postings[index].ID)
			}
			if entry.TransactionID != got.ID || entry.Description != "Weekly groceries" {
				t.Errorf("got entry %+v", entry)
			}
			if !entry.TransactionOccurredAt.Equal(wantOccurredAt) {
				t.Errorf("got %v, want %v", entry.TransactionOccurredAt, wantOccurredAt)
			}
			if entry.Amount.String() != plan.Postings[index].Amount.String() {
				t.Errorf("got %v, want %v", entry.Amount.String(), plan.Postings[index].Amount.String())
			}
		}

		if len(plan.BalanceDeltas) != 2 {
			t.Fatalf("got %d balance deltas, want %d", len(plan.BalanceDeltas), 2)
		}
		if plan.BalanceDeltas[0].AccountID != "cash-id" || plan.BalanceDeltas[0].Amount.String() != "-1250" {
			t.Errorf("got delta %+v", plan.BalanceDeltas[0])
		}
		if plan.BalanceDeltas[1].AccountID != "groceries-id" || plan.BalanceDeltas[1].Amount.String() != "1250" {
			t.Errorf("got delta %+v", plan.BalanceDeltas[1])
		}

		if plan.Summary.ID != got.ID || plan.Summary.TransactionID != got.ID {
			t.Errorf("got summary %+v", plan.Summary)
		}
		if plan.Summary.DisplayAmount.String() != "-1250" || plan.Summary.DisplayAccountID != "cash-id" {
			t.Errorf("got summary %+v", plan.Summary)
		}
		if plan.Summary.DisplayKind != entity.DisplayKindExpense || plan.Summary.DisplayAccountCount != 2 {
			t.Errorf("got summary %+v", plan.Summary)
		}
		if !plan.Summary.OccurredAt.Equal(wantOccurredAt) {
			t.Errorf("got %v, want %v", plan.Summary.OccurredAt, wantOccurredAt)
		}

		wantKeyHash := port.HashIdempotencyKey("user-1", port.OperationRecordTransaction, "key-1")
		if plan.Idempotency.KeyHash != wantKeyHash {
			t.Errorf("got %v, want %v", plan.Idempotency.KeyHash, wantKeyHash)
		}
		if plan.Idempotency.RequestHash == "" {
			t.Error("got empty request hash, want non-empty")
		}
		if plan.Idempotency.TransactionID != got.ID {
			t.Errorf("got %v, want %v", plan.Idempotency.TransactionID, got.ID)
		}
		if !plan.Idempotency.CreatedAt.Equal(plan.Transaction.CreatedAt) {
			t.Errorf("got %v, want %v", plan.Idempotency.CreatedAt, plan.Transaction.CreatedAt)
		}
	})

	t.Run("aggregates repeated account legs", func(t *testing.T) {
		fixture := newRecordFixture(t)
		fixture.seedStandardAccounts()
		useCase := NewRecordTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		request := standardRequest(t)
		request.Postings = []RecordTransactionPosting{
			{AccountID: "cash-id", Amount: mustDecimal(t, "25")},
			{AccountID: "cash-id", Amount: mustDecimal(t, "-25")},
		}

		if _, err := useCase.Execute(context.Background(), request); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		plan := fixture.unitOfWork.plans[0]
		if len(plan.BalanceDeltas) != 1 {
			t.Fatalf("got %d balance deltas, want %d", len(plan.BalanceDeltas), 1)
		}
		if plan.BalanceDeltas[0].AccountID != "cash-id" || !plan.BalanceDeltas[0].Amount.IsZero() {
			t.Errorf("got delta %+v, want zero cash delta", plan.BalanceDeltas[0])
		}
		if len(plan.StatementEntries) != 2 || plan.StatementEntries[0].ID == plan.StatementEntries[1].ID {
			t.Errorf("got statement entries %+v, want distinct entry ids", plan.StatementEntries)
		}
	})

	t.Run("computes display fields for expense income and transfer", func(t *testing.T) {
		cases := []struct {
			name             string
			accounts         []account.Account
			postings         func(t *testing.T) []RecordTransactionPosting
			wantAmount       string
			wantAccountID    string
			wantKind         entity.DisplayKind
			wantAccountCount int
		}{
			{
				name: "expense",
				accounts: []account.Account{
					{ID: "cash-id", Type: "asset"},
					{ID: "groceries-id", Type: "expense"},
				},
				postings: func(t *testing.T) []RecordTransactionPosting {
					return []RecordTransactionPosting{
						{AccountID: "cash-id", Amount: mustDecimal(t, "-1250.00")},
						{AccountID: "groceries-id", Amount: mustDecimal(t, "1250.00")},
					}
				},
				wantAmount:       "-1250",
				wantAccountID:    "cash-id",
				wantKind:         entity.DisplayKindExpense,
				wantAccountCount: 2,
			},
			{
				name: "income",
				accounts: []account.Account{
					{ID: "cash-id", Type: "asset"},
					{ID: "salary-id", Type: "income"},
				},
				postings: func(t *testing.T) []RecordTransactionPosting {
					return []RecordTransactionPosting{
						{AccountID: "cash-id", Amount: mustDecimal(t, "8000")},
						{AccountID: "salary-id", Amount: mustDecimal(t, "-8000")},
					}
				},
				wantAmount:       "8000",
				wantAccountID:    "cash-id",
				wantKind:         entity.DisplayKindIncome,
				wantAccountCount: 2,
			},
			{
				name: "transfer",
				accounts: []account.Account{
					{ID: "cash-id", Type: "asset"},
					{ID: "savings-id", Type: "asset"},
				},
				postings: func(t *testing.T) []RecordTransactionPosting {
					return []RecordTransactionPosting{
						{AccountID: "cash-id", Amount: mustDecimal(t, "-500")},
						{AccountID: "savings-id", Amount: mustDecimal(t, "500")},
					}
				},
				wantAmount:       "500",
				wantAccountID:    "cash-id",
				wantKind:         entity.DisplayKindTransfer,
				wantAccountCount: 2,
			},
		}

		for _, testCase := range cases {
			t.Run(testCase.name, func(t *testing.T) {
				fixture := newRecordFixture(t)
				for _, seed := range testCase.accounts {
					fixture.accounts.seed("user-1", seed)
				}
				useCase := NewRecordTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

				request := standardRequest(t)
				request.Postings = testCase.postings(t)
				got, err := useCase.Execute(context.Background(), request)
				if err != nil {
					t.Fatalf("got %v, want %v", err, nil)
				}

				if got.DisplayAmount.String() != testCase.wantAmount {
					t.Errorf("got %v, want %v", got.DisplayAmount.String(), testCase.wantAmount)
				}
				if got.DisplayAccountID != testCase.wantAccountID {
					t.Errorf("got %v, want %v", got.DisplayAccountID, testCase.wantAccountID)
				}
				if got.DisplayKind != testCase.wantKind {
					t.Errorf("got %v, want %v", got.DisplayKind, testCase.wantKind)
				}
				if got.DisplayAccountCount != testCase.wantAccountCount {
					t.Errorf("got %d, want %d", got.DisplayAccountCount, testCase.wantAccountCount)
				}
			})
		}
	})

	t.Run("rejects invalid requests without writing", func(t *testing.T) {
		cases := []struct {
			name      string
			mutate    func(t *testing.T, request *RecordTransactionRequest)
			setup     func(fixture *recordFixture)
			wantError error
		}{
			{
				name: "missing description",
				mutate: func(t *testing.T, request *RecordTransactionRequest) {
					request.Description = ""
				},
				wantError: entity.ErrInvalidDescription,
			},
			{
				name: "blank description",
				mutate: func(t *testing.T, request *RecordTransactionRequest) {
					request.Description = "   "
				},
				wantError: entity.ErrInvalidDescription,
			},
			{
				name: "missing occurred_at",
				mutate: func(t *testing.T, request *RecordTransactionRequest) {
					request.OccurredAt = ""
				},
				wantError: entity.ErrInvalidOccurredAt,
			},
			{
				name: "date-only occurred_at",
				mutate: func(t *testing.T, request *RecordTransactionRequest) {
					request.OccurredAt = "2026-11-20"
				},
				wantError: entity.ErrInvalidOccurredAt,
			},
			{
				name: "occurred_at without timezone",
				mutate: func(t *testing.T, request *RecordTransactionRequest) {
					request.OccurredAt = "2026-11-20T09:41:00"
				},
				wantError: entity.ErrInvalidOccurredAt,
			},
			{
				name: "invalid occurred_at",
				mutate: func(t *testing.T, request *RecordTransactionRequest) {
					request.OccurredAt = "not-a-date-time"
				},
				wantError: entity.ErrInvalidOccurredAt,
			},
			{
				name: "sum not zero",
				mutate: func(t *testing.T, request *RecordTransactionRequest) {
					request.Postings[0].Amount = mustDecimal(t, "-100")
					request.Postings[1].Amount = mustDecimal(t, "90")
				},
				wantError: entity.ErrInvalidPostingSum,
			},
			{
				name: "zero amount",
				mutate: func(t *testing.T, request *RecordTransactionRequest) {
					request.Postings[0].Amount = mustDecimal(t, "0.00")
					request.Postings[1].Amount = mustDecimal(t, "0")
				},
				wantError: entity.ErrInvalidPostingAmount,
			},
			{
				name: "one posting",
				mutate: func(t *testing.T, request *RecordTransactionRequest) {
					request.Postings = request.Postings[:1]
				},
				wantError: entity.ErrInvalidPostingCount,
			},
			{
				name: "three postings",
				mutate: func(t *testing.T, request *RecordTransactionRequest) {
					request.Postings = append(request.Postings, RecordTransactionPosting{AccountID: "cash-id", Amount: mustDecimal(t, "0.01")})
				},
				wantError: entity.ErrInvalidPostingCount,
			},
			{
				name: "missing idempotency key",
				mutate: func(t *testing.T, request *RecordTransactionRequest) {
					request.IdempotencyKey = ""
				},
				wantError: entity.ErrInvalidIdempotencyKey,
			},
			{
				name: "missing account",
				mutate: func(t *testing.T, request *RecordTransactionRequest) {
				},
				setup: func(fixture *recordFixture) {
					fixture.accounts.accounts = map[string]account.Account{
						"user-1\x00cash-id": {ID: "cash-id", Type: "asset"},
					}
				},
				wantError: account.ErrAccountNotFound,
			},
			{
				name:   "deleted account",
				mutate: func(t *testing.T, request *RecordTransactionRequest) {},
				setup: func(fixture *recordFixture) {
					deletedAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
					fixture.accounts.seed("user-1", account.Account{ID: "cash-id", Type: "asset"})
					fixture.accounts.seed("user-1", account.Account{ID: "groceries-id", Type: "expense", DeletedAt: &deletedAt})
				},
				wantError: account.ErrAccountDeleted,
			},
		}

		for _, testCase := range cases {
			t.Run(testCase.name, func(t *testing.T) {
				fixture := newRecordFixture(t)
				fixture.seedStandardAccounts()
				if testCase.setup != nil {
					testCase.setup(fixture)
				}
				useCase := NewRecordTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

				request := standardRequest(t)
				testCase.mutate(t, &request)
				got, err := useCase.Execute(context.Background(), request)

				if !errors.Is(err, testCase.wantError) {
					t.Errorf("got %v, want %v", err, testCase.wantError)
				}
				if got != (RecordTransactionResponse{}) {
					t.Errorf("got %+v, want zero response", got)
				}
				if fixture.unitOfWork.commitCalls != 0 {
					t.Errorf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 0)
				}
			})
		}
	})

	t.Run("replays same key and hash without duplicate write", func(t *testing.T) {
		fixture := newRecordFixture(t)
		fixture.seedStandardAccounts()
		useCase := NewRecordTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		first, err := useCase.Execute(context.Background(), standardRequest(t))
		if err != nil {
			t.Fatalf("first: got %v, want %v", err, nil)
		}
		second, err := useCase.Execute(context.Background(), standardRequest(t))
		if err != nil {
			t.Fatalf("second: got %v, want %v", err, nil)
		}

		if second.ID != first.ID {
			t.Errorf("got %v, want %v", second.ID, first.ID)
		}
		if second.Description != first.Description || second.DisplayKind != first.DisplayKind || second.DisplayAmount.String() != first.DisplayAmount.String() {
			t.Errorf("got %+v, want %+v", second, first)
		}
		if fixture.unitOfWork.commitCalls != 1 {
			t.Errorf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 1)
		}
	})

	t.Run("replays stored result without reloading accounts", func(t *testing.T) {
		fixture := newRecordFixture(t)
		fixture.seedStandardAccounts()
		useCase := NewRecordTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)
		request := standardRequest(t)

		first, err := useCase.Execute(context.Background(), request)
		if err != nil {
			t.Fatalf("seed first: got %v, want %v", err, nil)
		}

		fixture.accounts.accounts = map[string]account.Account{}
		second, err := useCase.Execute(context.Background(), request)
		if err != nil {
			t.Fatalf("replay: got %v, want %v", err, nil)
		}
		if second.ID != first.ID {
			t.Errorf("got %v, want %v", second.ID, first.ID)
		}
		if fixture.unitOfWork.commitCalls != 1 {
			t.Errorf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 1)
		}
	})

	t.Run("request hash ignores posting order", func(t *testing.T) {
		fixture := newRecordFixture(t)
		fixture.seedStandardAccounts()
		useCase := NewRecordTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		first, err := useCase.Execute(context.Background(), standardRequest(t))
		if err != nil {
			t.Fatalf("first: got %v, want %v", err, nil)
		}

		reordered := standardRequest(t)
		reordered.Postings = []RecordTransactionPosting{reordered.Postings[1], reordered.Postings[0]}
		second, err := useCase.Execute(context.Background(), reordered)
		if err != nil {
			t.Fatalf("second: got %v, want %v", err, nil)
		}

		if second.ID != first.ID {
			t.Errorf("got %v, want %v", second.ID, first.ID)
		}
		if fixture.unitOfWork.commitCalls != 1 {
			t.Errorf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 1)
		}
	})

	t.Run("same key with different request hash conflicts", func(t *testing.T) {
		fixture := newRecordFixture(t)
		fixture.seedStandardAccounts()
		useCase := NewRecordTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		if _, err := useCase.Execute(context.Background(), standardRequest(t)); err != nil {
			t.Fatalf("first: got %v, want %v", err, nil)
		}

		conflicting := standardRequest(t)
		conflicting.Description = "Different groceries"
		_, err := useCase.Execute(context.Background(), conflicting)

		if !errors.Is(err, port.ErrIdempotencyMismatch) {
			t.Errorf("got %v, want %v", err, port.ErrIdempotencyMismatch)
		}
		if fixture.unitOfWork.commitCalls != 1 {
			t.Errorf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 1)
		}
	})

	t.Run("resolves condition race through stored idempotency result", func(t *testing.T) {
		fixture := newRecordFixture(t)
		fixture.seedStandardAccounts()
		useCase := NewRecordTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		fixture.unitOfWork.commitFn = func(ctx context.Context, plan port.LedgerPlan) error {
			fixture.transactions.idempotency[plan.Idempotency.KeyHash] = plan.Idempotency
			return port.ErrConditionFailed
		}

		got, err := useCase.Execute(context.Background(), standardRequest(t))
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if _, err := uuid.Parse(got.ID); err != nil {
			t.Errorf("parse id: %v", err)
		}
		if got.DisplayKind != entity.DisplayKindExpense {
			t.Errorf("got %v, want %v", got.DisplayKind, entity.DisplayKindExpense)
		}
		if fixture.unitOfWork.commitCalls != 1 {
			t.Errorf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 1)
		}
	})

	t.Run("propagates idempotency lookup error", func(t *testing.T) {
		fixture := newRecordFixture(t)
		fixture.seedStandardAccounts()
		boom := errors.New("boom")
		fixture.transactions.findIdempotencyErr = boom
		useCase := NewRecordTransaction(fixture.transactions, fixture.unitOfWork, fixture.accounts)

		_, err := useCase.Execute(context.Background(), standardRequest(t))

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
		if fixture.unitOfWork.commitCalls != 0 {
			t.Errorf("got %d commit calls, want %d", fixture.unitOfWork.commitCalls, 0)
		}
	})
}
