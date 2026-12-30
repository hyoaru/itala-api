package ledger

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"

	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
	"github.com/hyoaru/itala-api/internal/shared/domain/valueobject"
	"github.com/hyoaru/itala-api/internal/shared/infrastructure/external/dynamodbclient"
)

type fakeDynamoDBClient struct {
	dynamodbclient.DynamoDBClient

	transactWriteItems func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error
	getItem            func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error
	batchGetItem       func(ctx context.Context, input *dynamodbclient.BatchGetItemInput, output any) error
	query              func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error)
}

func (f *fakeDynamoDBClient) TransactWriteItems(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
	return f.transactWriteItems(ctx, input)
}

func (f *fakeDynamoDBClient) GetItem(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
	return f.getItem(ctx, input, output)
}

func (f *fakeDynamoDBClient) BatchGetItem(
	ctx context.Context,
	input *dynamodbclient.BatchGetItemInput,
	output any,
) error {
	return f.batchGetItem(ctx, input, output)
}

func (f *fakeDynamoDBClient) Query(
	ctx context.Context,
	input *dynamodbclient.QueryInput,
	output any,
) (dynamodbclient.QueryOutput, error) {
	return f.query(ctx, input, output)
}

func testDecimal(t *testing.T, value string) valueobject.Decimal {
	t.Helper()

	decimal, err := valueobject.NewDecimal(value)
	if err != nil {
		t.Fatalf("new decimal %q: %v", value, err)
	}
	return decimal
}

func assertDecimal(t *testing.T, got any, want string) {
	t.Helper()

	decimal, ok := got.(dynamodbclient.Decimal)
	if !ok {
		t.Errorf("got %T (%v), want dynamodbclient.Decimal", got, got)
		return
	}
	if valueobject.Decimal(decimal).String() != want {
		t.Errorf("got %v, want %v", valueobject.Decimal(decimal).String(), want)
	}
}

func assertItem(t *testing.T, got map[string]any, want map[string]any) {
	t.Helper()

	if len(got) != len(want) {
		t.Errorf("got %d attributes, want %d: %v", len(got), len(want), got)
	}
	for key, wantValue := range want {
		if value, ok := wantValue.(string); ok {
			if gotValue, ok := got[key].(string); ok && gotValue == value {
				continue
			}
		}
		if got[key] == nil && wantValue == nil {
			continue
		}
		if gotValue, ok := got[key].(string); ok {
			if wantValue, ok := wantValue.(string); ok && gotValue == wantValue {
				continue
			}
		}
		if gotValue, ok := got[key].(int); ok {
			if wantValue, ok := wantValue.(int); ok && gotValue == wantValue {
				continue
			}
		}
		if gotValue, ok := got[key].(int64); ok {
			if wantValue, ok := wantValue.(int64); ok && gotValue == wantValue {
				continue
			}
		}
		if _, ok := got[key].(dynamodbclient.Decimal); ok {
			if wantValue, ok := wantValue.(string); ok {
				assertDecimal(t, got[key], wantValue)
				continue
			}
		}
		t.Errorf("item %q: got %v, want %v", key, got[key], wantValue)
	}
}

func testPlan(t *testing.T) port.LedgerPlan {
	t.Helper()

	occurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
	createdAt := occurredAt.Add(2 * time.Second)

	return port.LedgerPlan{
		UserID: "user-1",
		Transaction: entity.Transaction{
			ID:          "txn-1",
			Description: "Weekly groceries",
			OccurredAt:  occurredAt,
			CreatedAt:   createdAt,
		},
		Postings: []entity.Posting{
			{ID: "post-1", TransactionID: "txn-1", AccountID: "cash-id", Amount: testDecimal(t, "-1250")},
			{ID: "post-2", TransactionID: "txn-1", AccountID: "groceries-id", Amount: testDecimal(t, "1250")},
		},
		Summary: entity.TransactionSummary{
			ID:                  "txn-1",
			TransactionID:       "txn-1",
			Description:         "Weekly groceries",
			OccurredAt:          occurredAt,
			DisplayAmount:       testDecimal(t, "-1250"),
			DisplayAccountID:    "cash-id",
			DisplayKind:         entity.DisplayKindExpense,
			DisplayAccountCount: 2,
		},
		StatementEntries: []entity.AccountStatementEntry{
			{
				ID:                    "post-1",
				TransactionID:         "txn-1",
				AccountID:             "cash-id",
				Amount:                testDecimal(t, "-1250"),
				Description:           "Weekly groceries",
				TransactionOccurredAt: occurredAt,
			},
			{
				ID:                    "post-2",
				TransactionID:         "txn-1",
				AccountID:             "groceries-id",
				Amount:                testDecimal(t, "1250"),
				Description:           "Weekly groceries",
				TransactionOccurredAt: occurredAt,
			},
		},
		BalanceDeltas: []port.BalanceDelta{
			{AccountID: "cash-id", Amount: testDecimal(t, "-1250")},
			{AccountID: "groceries-id", Amount: testDecimal(t, "1250")},
		},
		Idempotency: port.IdempotencyRecord{
			KeyHash:       "hash-1",
			RequestHash:   "request-hash-1",
			TransactionID: "txn-1",
			CreatedAt:     createdAt,
		},
	}
}

func TestDynamoDBUnitOfWork_Commit(t *testing.T) {
	t.Run("writes the full ledger item set in one transaction", func(t *testing.T) {
		calls := 0
		var captured *dynamodbclient.TransactWriteItemsInput
		client := &fakeDynamoDBClient{
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				calls++
				captured = input
				return nil
			},
		}
		unitOfWork := NewDynamoDBUnitOfWork(client, "table")
		plan := testPlan(t)

		if err := unitOfWork.Commit(context.Background(), plan); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if calls != 1 {
			t.Fatalf("got %d transact calls, want %d", calls, 1)
		}
		if len(captured.TransactItems) != 9 {
			t.Fatalf("got %d transact items, want %d", len(captured.TransactItems), 9)
		}

		headerPut := captured.TransactItems[0].Put
		if headerPut == nil {
			t.Fatal("got nil header put, want non-nil")
		}
		if headerPut.TableName != "table" {
			t.Errorf("got %v, want %v", headerPut.TableName, "table")
		}
		if headerPut.ConditionExpression == nil || *headerPut.ConditionExpression != "attribute_not_exists(PK)" {
			t.Errorf("got condition %v, want attribute_not_exists(PK)", headerPut.ConditionExpression)
		}
		assertItem(t, headerPut.Item, map[string]any{
			"PK":          "USER#user-1",
			"SK":          "TRANSACTION#2026-11-20T01:41:00Z#txn-1",
			"id":          "txn-1",
			"description": "Weekly groceries",
			"occurred_at": "2026-11-20T01:41:00Z",
			"created_at":  "2026-11-20T01:41:02Z",
		})

		for index, posting := range plan.Postings {
			put := captured.TransactItems[1+index].Put
			if put == nil {
				t.Fatalf("posting %d: got nil put, want non-nil", index)
			}
			if put.ConditionExpression != nil {
				t.Errorf("posting %d: got condition %v, want nil", index, put.ConditionExpression)
			}
			want := map[string]any{
				"PK":             "USER#user-1",
				"SK":             "TRANSACTION#2026-11-20T01:41:00Z#txn-1#POSTING#" + posting.ID,
				"id":             posting.ID,
				"transaction_id": "txn-1",
				"account_id":     posting.AccountID,
			}
			if len(put.Item) != len(want)+1 {
				t.Errorf("posting %d: got %d attributes, want %d", index, len(put.Item), len(want)+1)
			}
			for key, value := range want {
				if put.Item[key] != value {
					t.Errorf("posting %d %q: got %v, want %v", index, key, put.Item[key], value)
				}
			}
			assertDecimal(t, put.Item["amount"], posting.Amount.String())
		}

		summaryPut := captured.TransactItems[3].Put
		if summaryPut == nil {
			t.Fatal("got nil summary put, want non-nil")
		}
		if summaryPut.ConditionExpression != nil {
			t.Errorf("got condition %v, want nil", summaryPut.ConditionExpression)
		}
		wantSummary := map[string]any{
			"PK":                    "USER#user-1",
			"SK":                    "TRANSACTION_SUMMARY#2026-11-20T01:41:00Z#txn-1",
			"id":                    "txn-1",
			"transaction_id":        "txn-1",
			"description":           "Weekly groceries",
			"occurred_at":           "2026-11-20T01:41:00Z",
			"display_account_id":    "cash-id",
			"display_kind":          "expense",
			"display_account_count": 2,
		}
		if len(summaryPut.Item) != len(wantSummary)+1 {
			t.Errorf("got %d summary attributes, want %d", len(summaryPut.Item), len(wantSummary)+1)
		}
		for key, value := range wantSummary {
			if summaryPut.Item[key] != value {
				t.Errorf("summary %q: got %v, want %v", key, summaryPut.Item[key], value)
			}
		}
		assertDecimal(t, summaryPut.Item["display_amount"], "-1250")

		for index, entry := range plan.StatementEntries {
			put := captured.TransactItems[4+index].Put
			if put == nil {
				t.Fatalf("entry %d: got nil put, want non-nil", index)
			}
			want := map[string]any{
				"PK":                      "USER#user-1",
				"SK":                      "ACCOUNT_STATEMENT_ENTRY#" + entry.AccountID + "#2026-11-20T01:41:00Z#" + entry.ID,
				"id":                      entry.ID,
				"transaction_id":          "txn-1",
				"account_id":              entry.AccountID,
				"description":             "Weekly groceries",
				"transaction_occurred_at": "2026-11-20T01:41:00Z",
			}
			if len(put.Item) != len(want)+1 {
				t.Errorf("entry %d: got %d attributes, want %d", index, len(put.Item), len(want)+1)
			}
			for key, value := range want {
				if put.Item[key] != value {
					t.Errorf("entry %d %q: got %v, want %v", index, key, put.Item[key], value)
				}
			}
			assertDecimal(t, put.Item["amount"], entry.Amount.String())
		}

		for index, delta := range plan.BalanceDeltas {
			update := captured.TransactItems[6+index].Update
			if update == nil {
				t.Fatalf("delta %d: got nil update, want non-nil", index)
			}
			if update.ConditionExpression != nil {
				t.Errorf("delta %d: got condition %v, want nil", index, update.ConditionExpression)
			}
			if update.Key["PK"] != "USER#user-1" || update.Key["SK"] != "BALANCE#"+delta.AccountID {
				t.Errorf("delta %d: got key %v", index, update.Key)
			}
			if update.UpdateExpression != "SET account_id = if_not_exists(account_id, :account_id), updated_at = if_not_exists(updated_at, :updated_at) ADD #balance :delta" {
				t.Errorf("delta %d: got expression %v", index, update.UpdateExpression)
			}
			if update.ExpressionAttributeNames["#balance"] != "balance" {
				t.Errorf("delta %d: got names %v", index, update.ExpressionAttributeNames)
			}
			if update.ExpressionAttributeValues[":account_id"] != delta.AccountID {
				t.Errorf("delta %d: got account_id %v", index, update.ExpressionAttributeValues[":account_id"])
			}
			if update.ExpressionAttributeValues[":updated_at"] != "2026-11-20T01:41:02Z" {
				t.Errorf("delta %d: got updated_at %v", index, update.ExpressionAttributeValues[":updated_at"])
			}
			assertDecimal(t, update.ExpressionAttributeValues[":delta"], delta.Amount.String())
		}

		idempotencyPut := captured.TransactItems[8].Put
		if idempotencyPut == nil {
			t.Fatal("got nil idempotency put, want non-nil")
		}
		if idempotencyPut.ConditionExpression == nil || *idempotencyPut.ConditionExpression != "attribute_not_exists(PK)" {
			t.Errorf("got condition %v, want attribute_not_exists(PK)", idempotencyPut.ConditionExpression)
		}
		assertItem(t, idempotencyPut.Item, map[string]any{
			"PK":             "IDEMPOTENCY#hash-1",
			"SK":             "#RESULT",
			"request_hash":   "request-hash-1",
			"transaction_id": "txn-1",
			"created_at":     "2026-11-20T01:41:02Z",
		})
	})

	t.Run("condition failure maps to condition failed with one call", func(t *testing.T) {
		calls := 0
		client := &fakeDynamoDBClient{
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				calls++
				return dynamodbclient.ErrConditionFailed
			},
		}
		unitOfWork := NewDynamoDBUnitOfWork(client, "table")

		err := unitOfWork.Commit(context.Background(), testPlan(t))

		if !errors.Is(err, port.ErrConditionFailed) {
			t.Errorf("got %v, want %v", err, port.ErrConditionFailed)
		}
		if calls != 1 {
			t.Errorf("got %d calls, want %d", calls, 1)
		}
	})

	t.Run("unexpected error wrapped", func(t *testing.T) {
		boom := errors.New("boom")
		client := &fakeDynamoDBClient{
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				return boom
			},
		}
		unitOfWork := NewDynamoDBUnitOfWork(client, "table")

		err := unitOfWork.Commit(context.Background(), testPlan(t))

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}

func splitTestPlan(t *testing.T) port.LedgerPlan {
	t.Helper()

	occurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
	createdAt := occurredAt.Add(2 * time.Second)

	return port.LedgerPlan{
		UserID: "user-1",
		Transaction: entity.Transaction{
			ID:          "txn-split",
			Description: "Split shopping",
			OccurredAt:  occurredAt,
			CreatedAt:   createdAt,
		},
		Postings: []entity.Posting{
			{ID: "post-1", TransactionID: "txn-split", AccountID: "cash-id", Amount: testDecimal(t, "-850")},
			{ID: "post-2", TransactionID: "txn-split", AccountID: "cash-id", Amount: testDecimal(t, "100")},
			{ID: "post-3", TransactionID: "txn-split", AccountID: "groceries-id", Amount: testDecimal(t, "500")},
			{ID: "post-4", TransactionID: "txn-split", AccountID: "transport-id", Amount: testDecimal(t, "250")},
		},
		Summary: entity.TransactionSummary{
			ID:                  "txn-split",
			TransactionID:       "txn-split",
			Description:         "Split shopping",
			OccurredAt:          occurredAt,
			DisplayAmount:       testDecimal(t, "-750"),
			DisplayAccountID:    "cash-id",
			DisplayKind:         entity.DisplayKindSplit,
			DisplayAccountCount: 3,
		},
		StatementEntries: []entity.AccountStatementEntry{
			{ID: "post-1", TransactionID: "txn-split", AccountID: "cash-id", Amount: testDecimal(t, "-850"), Description: "Split shopping", TransactionOccurredAt: occurredAt},
			{ID: "post-2", TransactionID: "txn-split", AccountID: "cash-id", Amount: testDecimal(t, "100"), Description: "Split shopping", TransactionOccurredAt: occurredAt},
			{ID: "post-3", TransactionID: "txn-split", AccountID: "groceries-id", Amount: testDecimal(t, "500"), Description: "Split shopping", TransactionOccurredAt: occurredAt},
			{ID: "post-4", TransactionID: "txn-split", AccountID: "transport-id", Amount: testDecimal(t, "250"), Description: "Split shopping", TransactionOccurredAt: occurredAt},
		},
		BalanceDeltas: []port.BalanceDelta{
			{AccountID: "cash-id", Amount: testDecimal(t, "-750")},
			{AccountID: "groceries-id", Amount: testDecimal(t, "500")},
			{AccountID: "transport-id", Amount: testDecimal(t, "250")},
		},
		Idempotency: port.IdempotencyRecord{
			KeyHash:       "split-hash-1",
			RequestHash:   "split-request-hash-1",
			TransactionID: "txn-split",
			CreatedAt:     createdAt,
		},
	}
}

func TestDynamoDBUnitOfWork_CommitSplit(t *testing.T) {
	t.Run("writes split item set with unique entry keys and aggregated balance adds", func(t *testing.T) {
		calls := 0
		var captured *dynamodbclient.TransactWriteItemsInput
		client := &fakeDynamoDBClient{
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				calls++
				captured = input
				return nil
			},
		}
		unitOfWork := NewDynamoDBUnitOfWork(client, "table")
		plan := splitTestPlan(t)

		if err := unitOfWork.Commit(context.Background(), plan); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if calls != 1 {
			t.Fatalf("got %d transact calls, want %d", calls, 1)
		}
		if len(captured.TransactItems) != 14 {
			t.Fatalf("got %d transact items, want %d", len(captured.TransactItems), 14)
		}

		summaryPut := captured.TransactItems[5].Put
		if summaryPut == nil {
			t.Fatal("got nil summary put, want non-nil")
		}
		wantSummary := map[string]any{
			"PK":                    "USER#user-1",
			"SK":                    "TRANSACTION_SUMMARY#2026-11-20T01:41:00Z#txn-split",
			"id":                    "txn-split",
			"transaction_id":        "txn-split",
			"description":           "Split shopping",
			"occurred_at":           "2026-11-20T01:41:00Z",
			"display_account_id":    "cash-id",
			"display_kind":          "split",
			"display_account_count": 3,
		}
		if len(summaryPut.Item) != len(wantSummary)+1 {
			t.Errorf("got %d summary attributes, want %d", len(summaryPut.Item), len(wantSummary)+1)
		}
		for key, value := range wantSummary {
			if summaryPut.Item[key] != value {
				t.Errorf("summary %q: got %v, want %v", key, summaryPut.Item[key], value)
			}
		}
		assertDecimal(t, summaryPut.Item["display_amount"], "-750")

		entryKeys := make(map[string]struct{}, len(plan.StatementEntries))
		for index, entry := range plan.StatementEntries {
			put := captured.TransactItems[6+index].Put
			if put == nil {
				t.Fatalf("entry %d: got nil put, want non-nil", index)
			}
			wantSK := "ACCOUNT_STATEMENT_ENTRY#" + entry.AccountID + "#2026-11-20T01:41:00Z#" + entry.ID
			if put.Item["SK"] != wantSK {
				t.Errorf("entry %d SK: got %v, want %v", index, put.Item["SK"], wantSK)
			}
			if _, exists := entryKeys[wantSK]; exists {
				t.Errorf("got duplicate statement entry key %v", wantSK)
			}
			entryKeys[wantSK] = struct{}{}
			assertDecimal(t, put.Item["amount"], entry.Amount.String())
		}
		if len(entryKeys) != 4 {
			t.Errorf("got %d statement entry keys, want %d", len(entryKeys), 4)
		}

		balanceKeys := make(map[string]struct{}, len(plan.BalanceDeltas))
		for index, delta := range plan.BalanceDeltas {
			update := captured.TransactItems[10+index].Update
			if update == nil {
				t.Fatalf("delta %d: got nil update, want non-nil", index)
			}
			wantSK := "BALANCE#" + delta.AccountID
			if update.Key["PK"] != "USER#user-1" || update.Key["SK"] != wantSK {
				t.Errorf("delta %d: got key %v, want SK %v", index, update.Key, wantSK)
			}
			if _, exists := balanceKeys[wantSK]; exists {
				t.Errorf("got duplicate balance update key %v", wantSK)
			}
			balanceKeys[wantSK] = struct{}{}
			assertDecimal(t, update.ExpressionAttributeValues[":delta"], delta.Amount.String())
		}
		if len(balanceKeys) != 3 {
			t.Errorf("got %d balance updates, want %d", len(balanceKeys), 3)
		}

		idempotencyPut := captured.TransactItems[13].Put
		if idempotencyPut == nil {
			t.Fatal("got nil idempotency put, want non-nil")
		}
		if idempotencyPut.Item["PK"] != "IDEMPOTENCY#split-hash-1" {
			t.Errorf("got idempotency key %v", idempotencyPut.Item["PK"])
		}
	})

	t.Run("commits 32-leg plan within dynamodb transaction item limit", func(t *testing.T) {
		occurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
		createdAt := occurredAt.Add(2 * time.Second)
		plan := port.LedgerPlan{
			UserID: "user-1",
			Transaction: entity.Transaction{
				ID:          "txn-max",
				Description: "Maximum split",
				OccurredAt:  occurredAt,
				CreatedAt:   createdAt,
			},
			Summary: entity.TransactionSummary{
				ID:                  "txn-max",
				TransactionID:       "txn-max",
				Description:         "Maximum split",
				OccurredAt:          occurredAt,
				DisplayAmount:       testDecimal(t, "-16"),
				DisplayAccountID:    "account-00",
				DisplayKind:         entity.DisplayKindSplit,
				DisplayAccountCount: entity.MaxPostings,
			},
			Idempotency: port.IdempotencyRecord{
				KeyHash:       "max-hash-1",
				RequestHash:   "max-request-hash-1",
				TransactionID: "txn-max",
				CreatedAt:     createdAt,
			},
		}
		for index := 0; index < entity.MaxPostings; index++ {
			accountID := fmt.Sprintf("account-%02d", index)
			amount := "-1"
			if index >= entity.MaxPostings/2 {
				amount = "1"
			}
			postingID := fmt.Sprintf("post-%02d", index)
			plan.Postings = append(plan.Postings, entity.Posting{
				ID:            postingID,
				TransactionID: "txn-max",
				AccountID:     accountID,
				Amount:        testDecimal(t, amount),
			})
			plan.StatementEntries = append(plan.StatementEntries, entity.AccountStatementEntry{
				ID:                    postingID,
				TransactionID:         "txn-max",
				AccountID:             accountID,
				Amount:                testDecimal(t, amount),
				Description:           "Maximum split",
				TransactionOccurredAt: occurredAt,
			})
			plan.BalanceDeltas = append(plan.BalanceDeltas, port.BalanceDelta{
				AccountID: accountID,
				Amount:    testDecimal(t, amount),
			})
		}

		var captured *dynamodbclient.TransactWriteItemsInput
		client := &fakeDynamoDBClient{
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				captured = input
				return nil
			},
		}
		unitOfWork := NewDynamoDBUnitOfWork(client, "table")

		if err := unitOfWork.Commit(context.Background(), plan); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if len(captured.TransactItems) != 99 {
			t.Errorf("got %d transact items, want %d", len(captured.TransactItems), 99)
		}
		if len(captured.TransactItems) > 100 {
			t.Errorf("got %d transact items, want at most 100", len(captured.TransactItems))
		}
	})
}

func TestDynamoDBTransactionRepository_FindOne(t *testing.T) {
	occurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
	createdAt := occurredAt.Add(2 * time.Second)
	reversedAt := occurredAt.Add(time.Hour)
	reversedBy := "reversal-1"
	reversedByOccurredAt := occurredAt.Add(time.Hour)

	t.Run("queries strongly consistently and parses header before postings", func(t *testing.T) {
		var captured *dynamodbclient.QueryInput
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				captured = input
				items := output.(*[]ledgerItem)
				*items = []ledgerItem{
					{
						SK:                      "TRANSACTION#2026-11-20T01:41:00Z#txn-1",
						ID:                      "txn-1",
						Description:             "Weekly groceries",
						OccurredAt:              "2026-11-20T01:41:00Z",
						CreatedAt:               "2026-11-20T01:41:02Z",
						ReversedAt:              stringPointer("2026-11-20T02:41:00Z"),
						ReversedByTransactionID: &reversedBy,
						ReversedByOccurredAt:    stringPointer("2026-11-20T02:41:00Z"),
					},
					{
						SK:            "TRANSACTION#2026-11-20T01:41:00Z#txn-1#POSTING#post-1",
						ID:            "post-1",
						TransactionID: "txn-1",
						AccountID:     "cash-id",
						Amount:        attributevalue.Number("-1250"),
					},
					{
						SK:            "TRANSACTION#2026-11-20T01:41:00Z#txn-1#POSTING#post-2",
						ID:            "post-2",
						TransactionID: "txn-1",
						AccountID:     "groceries-id",
						Amount:        attributevalue.Number("1250"),
					},
				}
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		got, err := repository.FindOne(context.Background(), "user-1", "txn-1", occurredAt)
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if captured.TableName != "table" {
			t.Errorf("got %v, want %v", captured.TableName, "table")
		}
		if captured.ConsistentRead == nil || !*captured.ConsistentRead {
			t.Errorf("got consistent read %v, want true", captured.ConsistentRead)
		}
		if captured.ScanIndexForward == nil || !*captured.ScanIndexForward {
			t.Errorf("got scan forward %v, want true", captured.ScanIndexForward)
		}
		if captured.KeyConditionExpression == nil || *captured.KeyConditionExpression != "PK = :pk AND begins_with(SK, :prefix)" {
			t.Errorf("got key condition %v", captured.KeyConditionExpression)
		}
		if captured.ExpressionAttributeValues[":pk"] != "USER#user-1" {
			t.Errorf("got :pk %v", captured.ExpressionAttributeValues[":pk"])
		}
		if captured.ExpressionAttributeValues[":prefix"] != "TRANSACTION#2026-11-20T01:41:00Z#txn-1" {
			t.Errorf("got :prefix %v", captured.ExpressionAttributeValues[":prefix"])
		}

		if got.Transaction.ID != "txn-1" || got.Transaction.Description != "Weekly groceries" {
			t.Errorf("got transaction %+v", got.Transaction)
		}
		if !got.Transaction.OccurredAt.Equal(occurredAt) {
			t.Errorf("got %v, want %v", got.Transaction.OccurredAt, occurredAt)
		}
		if !got.Transaction.CreatedAt.Equal(createdAt) {
			t.Errorf("got %v, want %v", got.Transaction.CreatedAt, createdAt)
		}
		if got.Transaction.ReversedAt == nil || !got.Transaction.ReversedAt.Equal(reversedAt) {
			t.Errorf("got reversed_at %v, want %v", got.Transaction.ReversedAt, reversedAt)
		}
		if got.Transaction.ReversedByTransactionID != reversedBy {
			t.Errorf("got %v, want %v", got.Transaction.ReversedByTransactionID, reversedBy)
		}
		if got.Transaction.ReversedByOccurredAt == nil || !got.Transaction.ReversedByOccurredAt.Equal(reversedByOccurredAt) {
			t.Errorf("got reversed_by_occurred_at %v, want %v", got.Transaction.ReversedByOccurredAt, reversedByOccurredAt)
		}
		if len(got.Postings) != 2 {
			t.Fatalf("got %d postings, want %d", len(got.Postings), 2)
		}
		if got.Postings[0].ID != "post-1" || got.Postings[0].AccountID != "cash-id" || got.Postings[0].Amount.String() != "-1250" {
			t.Errorf("got posting %+v", got.Postings[0])
		}
		if got.Postings[1].ID != "post-2" || got.Postings[1].AccountID != "groceries-id" || got.Postings[1].Amount.String() != "1250" {
			t.Errorf("got posting %+v", got.Postings[1])
		}
	})

	t.Run("parses reversal back-links on reversal header", func(t *testing.T) {
		reversalOccurredAt := time.Date(2026, 11, 22, 2, 15, 0, 0, time.UTC)
		reversesID := "orig-id"
		reversesOccurredAt := "2026-11-20T01:41:00Z"
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				items := output.(*[]ledgerItem)
				*items = []ledgerItem{
					{
						SK:                    "TRANSACTION#2026-11-22T02:15:00Z#rev-id",
						ID:                    "rev-id",
						Description:           "Weekly groceries",
						OccurredAt:            "2026-11-22T02:15:00Z",
						CreatedAt:             "2026-11-22T02:15:02Z",
						ReversesTransactionID: &reversesID,
						ReversesOccurredAt:    &reversesOccurredAt,
					},
					{
						SK:            "TRANSACTION#2026-11-22T02:15:00Z#rev-id#POSTING#rev-post-1",
						ID:            "rev-post-1",
						TransactionID: "rev-id",
						AccountID:     "cash-id",
						Amount:        attributevalue.Number("1250"),
					},
				}
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		got, err := repository.FindOne(context.Background(), "user-1", "rev-id", reversalOccurredAt)
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if got.Transaction.ReversesTransactionID != "orig-id" {
			t.Errorf("got reverses_transaction_id %q, want orig-id", got.Transaction.ReversesTransactionID)
		}
		if got.Transaction.ReversesOccurredAt == nil || !got.Transaction.ReversesOccurredAt.Equal(occurredAt) {
			t.Errorf("got reverses_occurred_at %v, want %v", got.Transaction.ReversesOccurredAt, occurredAt)
		}
		if got.Transaction.ReversedByOccurredAt != nil || got.Transaction.ReversedByTransactionID != "" || got.Transaction.ReversedAt != nil {
			t.Errorf("got unexpected reversed markers %+v", got.Transaction)
		}
		if len(got.Postings) != 1 || got.Postings[0].Amount.String() != "1250" {
			t.Errorf("got reversal postings %+v", got.Postings)
		}
	})

	t.Run("missing header maps to transaction not found", func(t *testing.T) {
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				items := output.(*[]ledgerItem)
				*items = []ledgerItem{
					{
						SK:            "TRANSACTION#2026-11-20T01:41:00Z#txn-1#POSTING#post-1",
						ID:            "post-1",
						TransactionID: "txn-1",
						AccountID:     "cash-id",
						Amount:        attributevalue.Number("-1250"),
					},
				}
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		_, err := repository.FindOne(context.Background(), "user-1", "txn-1", occurredAt)

		if !errors.Is(err, port.ErrTransactionNotFound) {
			t.Errorf("got %v, want %v", err, port.ErrTransactionNotFound)
		}
	})

	t.Run("query error wrapped", func(t *testing.T) {
		boom := errors.New("boom")
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				return dynamodbclient.QueryOutput{}, boom
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		_, err := repository.FindOne(context.Background(), "user-1", "txn-1", occurredAt)

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}

func TestDynamoDBTransactionRepository_ListSummaries(t *testing.T) {
	newestOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
	olderOccurredAt := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)

	t.Run("queries summaries descending strongly consistently", func(t *testing.T) {
		var captured *dynamodbclient.QueryInput
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				captured = input
				items := output.(*[]transactionSummaryItem)
				*items = []transactionSummaryItem{
					{
						ID:                  "txn-2",
						TransactionID:       "txn-2",
						Description:         "Newest",
						OccurredAt:          "2026-11-20T01:41:00Z",
						DisplayAmount:       attributevalue.Number("-1250"),
						DisplayAccountID:    "cash-id",
						DisplayKind:         "expense",
						DisplayAccountCount: 2,
					},
					{
						ID:                  "txn-1",
						TransactionID:       "txn-1",
						Description:         "Older",
						OccurredAt:          "2026-11-19T12:00:00Z",
						DisplayAmount:       attributevalue.Number("8000"),
						DisplayAccountID:    "cash-id",
						DisplayKind:         "income",
						DisplayAccountCount: 2,
					},
				}
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		got, err := repository.ListSummaries(context.Background(), "user-1", port.TransactionSummaryQuery{Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if captured.TableName != "table" {
			t.Errorf("got %v, want %v", captured.TableName, "table")
		}
		if captured.IndexName != nil {
			t.Errorf("got index %v, want nil", captured.IndexName)
		}
		if captured.ConsistentRead == nil || !*captured.ConsistentRead {
			t.Errorf("got consistent read %v, want true", captured.ConsistentRead)
		}
		if captured.ScanIndexForward == nil || *captured.ScanIndexForward {
			t.Errorf("got scan forward %v, want false", captured.ScanIndexForward)
		}
		if captured.Limit == nil || *captured.Limit != 40 {
			t.Errorf("got limit %v, want 40", captured.Limit)
		}
		if captured.KeyConditionExpression == nil || *captured.KeyConditionExpression != "PK = :pk AND begins_with(SK, :sk)" {
			t.Errorf("got key condition %v", captured.KeyConditionExpression)
		}
		if captured.ExpressionAttributeValues[":pk"] != "USER#user-1" {
			t.Errorf("got :pk %v", captured.ExpressionAttributeValues[":pk"])
		}
		if captured.ExpressionAttributeValues[":sk"] != "TRANSACTION_SUMMARY#" {
			t.Errorf("got :sk %v", captured.ExpressionAttributeValues[":sk"])
		}
		if captured.FilterExpression != nil {
			t.Errorf("got filter %v, want nil", captured.FilterExpression)
		}
		if got.NextCursor != nil {
			t.Errorf("got cursor %v, want %v", got.NextCursor, nil)
		}
		if len(got.Summaries) != 2 {
			t.Fatalf("got %d summaries, want %d", len(got.Summaries), 2)
		}
		if got.Summaries[0].ID != "txn-2" || got.Summaries[1].ID != "txn-1" {
			t.Errorf("got order %q, %q, want %q, %q", got.Summaries[0].ID, got.Summaries[1].ID, "txn-2", "txn-1")
		}
		if got.Summaries[0].TransactionID != "txn-2" || got.Summaries[0].Description != "Newest" {
			t.Errorf("got summary %+v", got.Summaries[0])
		}
		if !got.Summaries[0].OccurredAt.Equal(newestOccurredAt) {
			t.Errorf("got %v, want %v", got.Summaries[0].OccurredAt, newestOccurredAt)
		}
		if got.Summaries[0].DisplayAmount.String() != "-1250" {
			t.Errorf("got %v, want %v", got.Summaries[0].DisplayAmount.String(), "-1250")
		}
		if got.Summaries[0].DisplayAccountID != "cash-id" || got.Summaries[0].DisplayKind != entity.DisplayKindExpense || got.Summaries[0].DisplayAccountCount != 2 {
			t.Errorf("got summary %+v", got.Summaries[0])
		}
		if !got.Summaries[1].OccurredAt.Equal(olderOccurredAt) {
			t.Errorf("got %v, want %v", got.Summaries[1].OccurredAt, olderOccurredAt)
		}
		if got.Summaries[1].DisplayKind != entity.DisplayKindIncome || got.Summaries[1].DisplayAmount.String() != "8000" {
			t.Errorf("got summary %+v", got.Summaries[1])
		}
	})

	t.Run("empty result returns empty list and no cursor", func(t *testing.T) {
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		got, err := repository.ListSummaries(context.Background(), "user-1", port.TransactionSummaryQuery{Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if len(got.Summaries) != 0 {
			t.Fatalf("got %d summaries, want %d", len(got.Summaries), 0)
		}
		if got.NextCursor != nil {
			t.Errorf("got cursor %v, want %v", got.NextCursor, nil)
		}
	})

	t.Run("cursor round trips as last evaluated key", func(t *testing.T) {
		calls := 0
		var captured []*dynamodbclient.QueryInput
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				calls++
				captured = append(captured, input)
				if calls == 1 {
					items := output.(*[]transactionSummaryItem)
					*items = []transactionSummaryItem{
						{
							ID:                  "txn-2",
							TransactionID:       "txn-2",
							Description:         "Newest",
							OccurredAt:          "2026-11-20T01:41:00Z",
							DisplayAmount:       attributevalue.Number("-1250"),
							DisplayAccountID:    "cash-id",
							DisplayKind:         "expense",
							DisplayAccountCount: 2,
						},
					}
					return dynamodbclient.QueryOutput{
						LastEvaluatedKey: map[string]any{
							"PK": "USER#user-1",
							"SK": "TRANSACTION_SUMMARY#2026-11-20T01:41:00Z#txn-2",
						},
					}, nil
				}
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		first, err := repository.ListSummaries(context.Background(), "user-1", port.TransactionSummaryQuery{Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if first.NextCursor == nil {
			t.Fatal("got nil cursor, want non-nil")
		}

		_, err = repository.ListSummaries(context.Background(), "user-1", port.TransactionSummaryQuery{
			Limit:  40,
			Cursor: first.NextCursor,
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if calls != 2 {
			t.Fatalf("got %d calls, want %d", calls, 2)
		}
		if captured[0].ExclusiveStartKey != nil {
			t.Errorf("first call start key %v, want nil", captured[0].ExclusiveStartKey)
		}
		startKey := captured[1].ExclusiveStartKey
		if startKey["PK"] != "USER#user-1" || startKey["SK"] != "TRANSACTION_SUMMARY#2026-11-20T01:41:00Z#txn-2" {
			t.Errorf("got start key %v", startKey)
		}
	})

	t.Run("invalid cursor", func(t *testing.T) {
		calls := 0
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				calls++
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")
		cursor := "not-base64"

		_, err := repository.ListSummaries(context.Background(), "user-1", port.TransactionSummaryQuery{
			Limit:  40,
			Cursor: &cursor,
		})

		if !errors.Is(err, port.ErrInvalidCursor) {
			t.Errorf("got %v, want %v", err, port.ErrInvalidCursor)
		}
		if calls != 0 {
			t.Errorf("got %d calls, want %d", calls, 0)
		}
	})

	t.Run("query error wrapped", func(t *testing.T) {
		boom := errors.New("boom")
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				return dynamodbclient.QueryOutput{}, boom
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		_, err := repository.ListSummaries(context.Background(), "user-1", port.TransactionSummaryQuery{Limit: 40})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}

func TestDynamoDBTransactionRepository_ListStatementEntries(t *testing.T) {
	newestOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
	olderOccurredAt := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)

	t.Run("queries account statement entries descending strongly consistently", func(t *testing.T) {
		var captured *dynamodbclient.QueryInput
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				captured = input
				items := output.(*[]statementEntryItem)
				*items = []statementEntryItem{
					{
						ID:                    "entry-2",
						TransactionID:         "txn-2",
						AccountID:             "cash-id",
						Amount:                attributevalue.Number("-1250"),
						Description:           "Weekly groceries",
						TransactionOccurredAt: "2026-11-20T01:41:00Z",
					},
					{
						ID:                    "entry-1",
						TransactionID:         "txn-1",
						AccountID:             "cash-id",
						Amount:                attributevalue.Number("8000"),
						Description:           "Salary",
						TransactionOccurredAt: "2026-11-19T12:00:00Z",
					},
				}
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		got, err := repository.ListStatementEntries(context.Background(), "user-1", "cash-id", port.StatementEntryQuery{Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if captured.TableName != "table" {
			t.Errorf("got %v, want %v", captured.TableName, "table")
		}
		if captured.IndexName != nil {
			t.Errorf("got index %v, want nil", captured.IndexName)
		}
		if captured.ConsistentRead == nil || !*captured.ConsistentRead {
			t.Errorf("got consistent read %v, want true", captured.ConsistentRead)
		}
		if captured.ScanIndexForward == nil || *captured.ScanIndexForward {
			t.Errorf("got scan forward %v, want false", captured.ScanIndexForward)
		}
		if captured.Limit == nil || *captured.Limit != 40 {
			t.Errorf("got limit %v, want 40", captured.Limit)
		}
		if captured.KeyConditionExpression == nil || *captured.KeyConditionExpression != "PK = :pk AND begins_with(SK, :sk)" {
			t.Errorf("got key condition %v", captured.KeyConditionExpression)
		}
		if captured.ExpressionAttributeValues[":pk"] != "USER#user-1" {
			t.Errorf("got :pk %v", captured.ExpressionAttributeValues[":pk"])
		}
		if captured.ExpressionAttributeValues[":sk"] != "ACCOUNT_STATEMENT_ENTRY#cash-id#" {
			t.Errorf("got :sk %v", captured.ExpressionAttributeValues[":sk"])
		}
		if captured.FilterExpression != nil {
			t.Errorf("got filter %v, want nil", captured.FilterExpression)
		}
		if got.NextCursor != nil {
			t.Errorf("got cursor %v, want %v", got.NextCursor, nil)
		}
		if len(got.Entries) != 2 {
			t.Fatalf("got %d entries, want %d", len(got.Entries), 2)
		}
		if got.Entries[0].ID != "entry-2" || got.Entries[1].ID != "entry-1" {
			t.Errorf("got order %q, %q, want %q, %q", got.Entries[0].ID, got.Entries[1].ID, "entry-2", "entry-1")
		}
		if got.Entries[0].ID == got.Entries[1].ID {
			t.Error("got duplicate entry ids, want unique ids")
		}
		if got.Entries[0].TransactionID != "txn-2" || got.Entries[0].AccountID != "cash-id" || got.Entries[0].Description != "Weekly groceries" {
			t.Errorf("got entry %+v", got.Entries[0])
		}
		if got.Entries[0].Amount.String() != "-1250" {
			t.Errorf("got %v, want %v", got.Entries[0].Amount.String(), "-1250")
		}
		if !got.Entries[0].TransactionOccurredAt.Equal(newestOccurredAt) {
			t.Errorf("got %v, want %v", got.Entries[0].TransactionOccurredAt, newestOccurredAt)
		}
		if got.Entries[1].Amount.String() != "8000" {
			t.Errorf("got %v, want %v", got.Entries[1].Amount.String(), "8000")
		}
		if !got.Entries[1].TransactionOccurredAt.Equal(olderOccurredAt) {
			t.Errorf("got %v, want %v", got.Entries[1].TransactionOccurredAt, olderOccurredAt)
		}
	})

	t.Run("scopes query prefix to account", func(t *testing.T) {
		var prefixes []string
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				prefixes = append(prefixes, input.ExpressionAttributeValues[":sk"].(string))
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		if _, err := repository.ListStatementEntries(context.Background(), "user-1", "cash-id", port.StatementEntryQuery{Limit: 40}); err != nil {
			t.Fatalf("cash: got %v, want %v", err, nil)
		}
		if _, err := repository.ListStatementEntries(context.Background(), "user-1", "groceries-id", port.StatementEntryQuery{Limit: 40}); err != nil {
			t.Fatalf("groceries: got %v, want %v", err, nil)
		}

		if len(prefixes) != 2 {
			t.Fatalf("got %d queries, want %d", len(prefixes), 2)
		}
		if prefixes[0] != "ACCOUNT_STATEMENT_ENTRY#cash-id#" {
			t.Errorf("got prefix %q, want %q", prefixes[0], "ACCOUNT_STATEMENT_ENTRY#cash-id#")
		}
		if prefixes[1] != "ACCOUNT_STATEMENT_ENTRY#groceries-id#" {
			t.Errorf("got prefix %q, want %q", prefixes[1], "ACCOUNT_STATEMENT_ENTRY#groceries-id#")
		}
	})

	t.Run("empty result returns empty list and no cursor", func(t *testing.T) {
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		got, err := repository.ListStatementEntries(context.Background(), "user-1", "cash-id", port.StatementEntryQuery{Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if len(got.Entries) != 0 {
			t.Fatalf("got %d entries, want %d", len(got.Entries), 0)
		}
		if got.NextCursor != nil {
			t.Errorf("got cursor %v, want %v", got.NextCursor, nil)
		}
	})

	t.Run("cursor round trips as last evaluated key", func(t *testing.T) {
		calls := 0
		var captured []*dynamodbclient.QueryInput
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				calls++
				captured = append(captured, input)
				if calls == 1 {
					items := output.(*[]statementEntryItem)
					*items = []statementEntryItem{
						{
							ID:                    "entry-2",
							TransactionID:         "txn-2",
							AccountID:             "cash-id",
							Amount:                attributevalue.Number("-1250"),
							Description:           "Weekly groceries",
							TransactionOccurredAt: "2026-11-20T01:41:00Z",
						},
					}
					return dynamodbclient.QueryOutput{
						LastEvaluatedKey: map[string]any{
							"PK": "USER#user-1",
							"SK": "ACCOUNT_STATEMENT_ENTRY#cash-id#2026-11-20T01:41:00Z#entry-2",
						},
					}, nil
				}
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		first, err := repository.ListStatementEntries(context.Background(), "user-1", "cash-id", port.StatementEntryQuery{Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if first.NextCursor == nil {
			t.Fatal("got nil cursor, want non-nil")
		}
		decoded, err := port.DecodeCursor(*first.NextCursor)
		if err != nil {
			t.Fatalf("decode cursor: %v", err)
		}
		if decoded["SK"] != "ACCOUNT_STATEMENT_ENTRY#cash-id#2026-11-20T01:41:00Z#entry-2" {
			t.Errorf("got decoded cursor %v", decoded)
		}

		_, err = repository.ListStatementEntries(context.Background(), "user-1", "cash-id", port.StatementEntryQuery{
			Limit:  40,
			Cursor: first.NextCursor,
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if calls != 2 {
			t.Fatalf("got %d calls, want %d", calls, 2)
		}
		if captured[0].ExclusiveStartKey != nil {
			t.Errorf("first call start key %v, want nil", captured[0].ExclusiveStartKey)
		}
		startKey := captured[1].ExclusiveStartKey
		if startKey["PK"] != "USER#user-1" || startKey["SK"] != "ACCOUNT_STATEMENT_ENTRY#cash-id#2026-11-20T01:41:00Z#entry-2" {
			t.Errorf("got start key %v", startKey)
		}
	})

	t.Run("invalid cursor", func(t *testing.T) {
		calls := 0
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				calls++
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")
		cursor := "not-base64"

		_, err := repository.ListStatementEntries(context.Background(), "user-1", "cash-id", port.StatementEntryQuery{
			Limit:  40,
			Cursor: &cursor,
		})

		if !errors.Is(err, port.ErrInvalidCursor) {
			t.Errorf("got %v, want %v", err, port.ErrInvalidCursor)
		}
		if calls != 0 {
			t.Errorf("got %d calls, want %d", calls, 0)
		}
	})

	t.Run("query error wrapped", func(t *testing.T) {
		boom := errors.New("boom")
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				return dynamodbclient.QueryOutput{}, boom
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		_, err := repository.ListStatementEntries(context.Background(), "user-1", "cash-id", port.StatementEntryQuery{Limit: 40})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}

func TestDynamoDBTransactionRepository_FindSummary(t *testing.T) {
	occurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)

	t.Run("gets summary strongly consistently", func(t *testing.T) {
		var captured *dynamodbclient.GetItemInput
		client := &fakeDynamoDBClient{
			getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
				captured = input
				item := output.(*transactionSummaryItem)
				item.ID = "txn-1"
				item.TransactionID = "txn-1"
				item.Description = "Weekly groceries"
				item.OccurredAt = "2026-11-20T01:41:00Z"
				item.DisplayAmount = attributevalue.Number("-1250")
				item.DisplayAccountID = "cash-id"
				item.DisplayKind = "expense"
				item.DisplayAccountCount = 2
				return nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		got, err := repository.FindSummary(context.Background(), "user-1", "txn-1", occurredAt)
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if captured.TableName != "table" {
			t.Errorf("got %v, want %v", captured.TableName, "table")
		}
		if captured.ConsistentRead == nil || !*captured.ConsistentRead {
			t.Errorf("got consistent read %v, want true", captured.ConsistentRead)
		}
		if captured.Key["PK"] != "USER#user-1" || captured.Key["SK"] != "TRANSACTION_SUMMARY#2026-11-20T01:41:00Z#txn-1" {
			t.Errorf("got key %v", captured.Key)
		}
		if got.ID != "txn-1" || got.DisplayAmount.String() != "-1250" || got.DisplayKind != entity.DisplayKindExpense {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("missing summary maps to transaction not found", func(t *testing.T) {
		client := &fakeDynamoDBClient{
			getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
				return dynamodbclient.ErrItemNotFound
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		_, err := repository.FindSummary(context.Background(), "user-1", "txn-1", occurredAt)

		if !errors.Is(err, port.ErrTransactionNotFound) {
			t.Errorf("got %v, want %v", err, port.ErrTransactionNotFound)
		}
	})

	t.Run("get error wrapped", func(t *testing.T) {
		boom := errors.New("boom")
		client := &fakeDynamoDBClient{
			getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
				return boom
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		_, err := repository.FindSummary(context.Background(), "user-1", "txn-1", occurredAt)

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}

func TestDynamoDBTransactionRepository_ListReversedEntries(t *testing.T) {
	originalOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
	reversalOccurredAt := time.Date(2026, 11, 22, 2, 15, 0, 0, time.UTC)

	t.Run("queries paired reversed entries descending strongly consistently", func(t *testing.T) {
		var captured *dynamodbclient.QueryInput
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				captured = input
				items := output.(*[]reversedEntryItem)
				*items = []reversedEntryItem{
					{
						OriginalID:                  "orig-2",
						OriginalOccurredAt:          "2026-11-25T08:00:00Z",
						ReversalID:                  "rev-2",
						ReversalOccurredAt:          "2026-11-26T08:00:00Z",
						Description:                 "Newer groceries",
						OriginalDisplayAmount:       attributevalue.Number("-500"),
						OriginalDisplayAccountID:    "cash-id",
						OriginalDisplayKind:         "expense",
						OriginalDisplayAccountCount: 2,
						ReversalDisplayAmount:       attributevalue.Number("500"),
						ReversalDisplayAccountID:    "cash-id",
						ReversalKind:                "reversal",
						ReversalDisplayAccountCount: 2,
					},
					{
						OriginalID:                  "orig-1",
						OriginalOccurredAt:          "2026-11-20T01:41:00Z",
						ReversalID:                  "rev-1",
						ReversalOccurredAt:          "2026-11-22T02:15:00Z",
						Description:                 "Weekly groceries",
						OriginalDisplayAmount:       attributevalue.Number("-1250"),
						OriginalDisplayAccountID:    "cash-id",
						OriginalDisplayKind:         "expense",
						OriginalDisplayAccountCount: 2,
						ReversalDisplayAmount:       attributevalue.Number("1250"),
						ReversalDisplayAccountID:    "cash-id",
						ReversalKind:                "reversal",
						ReversalDisplayAccountCount: 2,
					},
				}
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		got, err := repository.ListReversedEntries(context.Background(), "user-1", port.ReversedEntryQuery{Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if captured.TableName != "table" {
			t.Errorf("got %v, want %v", captured.TableName, "table")
		}
		if captured.IndexName != nil {
			t.Errorf("got index %v, want nil", captured.IndexName)
		}
		if captured.ConsistentRead == nil || !*captured.ConsistentRead {
			t.Errorf("got consistent read %v, want true", captured.ConsistentRead)
		}
		if captured.ScanIndexForward == nil || *captured.ScanIndexForward {
			t.Errorf("got scan forward %v, want false", captured.ScanIndexForward)
		}
		if captured.Limit == nil || *captured.Limit != 40 {
			t.Errorf("got limit %v, want 40", captured.Limit)
		}
		if captured.KeyConditionExpression == nil || *captured.KeyConditionExpression != "PK = :pk AND begins_with(SK, :sk)" {
			t.Errorf("got key condition %v", captured.KeyConditionExpression)
		}
		if captured.ExpressionAttributeValues[":pk"] != "USER#user-1" {
			t.Errorf("got :pk %v", captured.ExpressionAttributeValues[":pk"])
		}
		if captured.ExpressionAttributeValues[":sk"] != "REVERSED_ENTRY#" {
			t.Errorf("got :sk %v", captured.ExpressionAttributeValues[":sk"])
		}
		if captured.FilterExpression != nil {
			t.Errorf("got filter %v, want nil", captured.FilterExpression)
		}
		if got.NextCursor != nil {
			t.Errorf("got cursor %v, want %v", got.NextCursor, nil)
		}
		if len(got.Entries) != 2 {
			t.Fatalf("got %d entries, want %d", len(got.Entries), 2)
		}
		first := got.Entries[0]
		if first.OriginalID != "orig-2" || first.ReversalID != "rev-2" || first.Description != "Newer groceries" {
			t.Errorf("got first entry %+v", first)
		}
		if !first.OriginalOccurredAt.Equal(time.Date(2026, 11, 25, 8, 0, 0, 0, time.UTC)) ||
			!first.ReversalOccurredAt.Equal(time.Date(2026, 11, 26, 8, 0, 0, 0, time.UTC)) {
			t.Errorf("got first occurred_at %+v", first)
		}
		if first.OriginalDisplayAmount.String() != "-500" || first.ReversalDisplayAmount.String() != "500" ||
			first.OriginalDisplayKind != entity.DisplayKindExpense || first.ReversalKind != entity.ReversalKind ||
			first.OriginalDisplayAccountCount != 2 || first.ReversalDisplayAccountCount != 2 {
			t.Errorf("got first display fields %+v", first)
		}
		second := got.Entries[1]
		if second.OriginalID != "orig-1" || second.ReversalID != "rev-1" {
			t.Errorf("got second entry %+v", second)
		}
		if !second.OriginalOccurredAt.Equal(originalOccurredAt) || !second.ReversalOccurredAt.Equal(reversalOccurredAt) {
			t.Errorf("got second occurred_at %+v", second)
		}
	})

	t.Run("empty result returns empty list and no cursor", func(t *testing.T) {
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		got, err := repository.ListReversedEntries(context.Background(), "user-1", port.ReversedEntryQuery{Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if len(got.Entries) != 0 {
			t.Fatalf("got %d entries, want %d", len(got.Entries), 0)
		}
		if got.NextCursor != nil {
			t.Errorf("got cursor %v, want %v", got.NextCursor, nil)
		}
	})

	t.Run("cursor round trips as last evaluated key", func(t *testing.T) {
		calls := 0
		var captured []*dynamodbclient.QueryInput
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				calls++
				captured = append(captured, input)
				if calls == 1 {
					return dynamodbclient.QueryOutput{
						LastEvaluatedKey: map[string]any{
							"PK": "USER#user-1",
							"SK": "REVERSED_ENTRY#2026-11-20T01:41:00Z#orig-1",
						},
					}, nil
				}
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		first, err := repository.ListReversedEntries(context.Background(), "user-1", port.ReversedEntryQuery{Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if first.NextCursor == nil {
			t.Fatal("got nil cursor, want non-nil")
		}
		decoded, err := port.DecodeCursor(*first.NextCursor)
		if err != nil {
			t.Fatalf("decode cursor: %v", err)
		}
		if decoded["SK"] != "REVERSED_ENTRY#2026-11-20T01:41:00Z#orig-1" {
			t.Errorf("got decoded cursor %v", decoded)
		}

		_, err = repository.ListReversedEntries(context.Background(), "user-1", port.ReversedEntryQuery{
			Limit:  40,
			Cursor: first.NextCursor,
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if calls != 2 {
			t.Fatalf("got %d calls, want %d", calls, 2)
		}
		if captured[0].ExclusiveStartKey != nil {
			t.Errorf("first call start key %v, want nil", captured[0].ExclusiveStartKey)
		}
		startKey := captured[1].ExclusiveStartKey
		if startKey["PK"] != "USER#user-1" || startKey["SK"] != "REVERSED_ENTRY#2026-11-20T01:41:00Z#orig-1" {
			t.Errorf("got start key %v", startKey)
		}
	})

	t.Run("invalid cursor", func(t *testing.T) {
		calls := 0
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				calls++
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")
		cursor := "not-base64"

		_, err := repository.ListReversedEntries(context.Background(), "user-1", port.ReversedEntryQuery{
			Limit:  40,
			Cursor: &cursor,
		})

		if !errors.Is(err, port.ErrInvalidCursor) {
			t.Errorf("got %v, want %v", err, port.ErrInvalidCursor)
		}
		if calls != 0 {
			t.Errorf("got %d calls, want %d", calls, 0)
		}
	})

	t.Run("query error wrapped", func(t *testing.T) {
		boom := errors.New("boom")
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				return dynamodbclient.QueryOutput{}, boom
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		_, err := repository.ListReversedEntries(context.Background(), "user-1", port.ReversedEntryQuery{Limit: 40})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}

func TestDynamoDBTransactionRepository_FindIdempotencyResult(t *testing.T) {
	createdAt := time.Date(2026, 11, 20, 1, 41, 2, 0, time.UTC)

	t.Run("gets result strongly consistently", func(t *testing.T) {
		var captured *dynamodbclient.GetItemInput
		client := &fakeDynamoDBClient{
			getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
				captured = input
				item := output.(*idempotencyItem)
				item.RequestHash = "request-hash-1"
				item.TransactionID = "txn-1"
				item.CreatedAt = createdAt.Format(time.RFC3339Nano)
				return nil
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		got, err := repository.FindIdempotencyResult(context.Background(), "hash-1")
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if captured.TableName != "table" {
			t.Errorf("got %v, want %v", captured.TableName, "table")
		}
		if captured.ConsistentRead == nil || !*captured.ConsistentRead {
			t.Errorf("got consistent read %v, want true", captured.ConsistentRead)
		}
		if captured.Key["PK"] != "IDEMPOTENCY#hash-1" || captured.Key["SK"] != "#RESULT" {
			t.Errorf("got key %v", captured.Key)
		}
		if got.KeyHash != "hash-1" || got.RequestHash != "request-hash-1" || got.TransactionID != "txn-1" {
			t.Errorf("got %+v", got)
		}
		if !got.CreatedAt.Equal(createdAt) {
			t.Errorf("got %v, want %v", got.CreatedAt, createdAt)
		}
	})

	t.Run("missing result", func(t *testing.T) {
		client := &fakeDynamoDBClient{
			getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
				return dynamodbclient.ErrItemNotFound
			},
		}
		repository := NewDynamoDBTransactionRepository(client, "table")

		_, err := repository.FindIdempotencyResult(context.Background(), "hash-1")

		if !errors.Is(err, port.ErrIdempotencyNotFound) {
			t.Errorf("got %v, want %v", err, port.ErrIdempotencyNotFound)
		}
	})
}

func TestDynamoDBBalanceRepository_FindOne(t *testing.T) {
	updatedAt := time.Date(2026, 11, 20, 1, 41, 2, 0, time.UTC)

	t.Run("gets balance strongly consistently", func(t *testing.T) {
		var captured *dynamodbclient.GetItemInput
		client := &fakeDynamoDBClient{
			getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
				captured = input
				item := output.(*balanceItem)
				item.AccountID = "cash-id"
				item.Balance = attributevalue.Number("1250.50")
				item.UpdatedAt = updatedAt.Format(time.RFC3339Nano)
				return nil
			},
		}
		repository := NewDynamoDBBalanceRepository(client, "table")

		got, err := repository.FindOne(context.Background(), "user-1", "cash-id")
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if captured.ConsistentRead == nil || !*captured.ConsistentRead {
			t.Errorf("got consistent read %v, want true", captured.ConsistentRead)
		}
		if captured.Key["PK"] != "USER#user-1" || captured.Key["SK"] != "BALANCE#cash-id" {
			t.Errorf("got key %v", captured.Key)
		}
		if got.AccountID != "cash-id" || got.Balance.String() != "1250.5" {
			t.Errorf("got %+v", got)
		}
		if !got.UpdatedAt.Equal(updatedAt) {
			t.Errorf("got %v, want %v", got.UpdatedAt, updatedAt)
		}
	})

	t.Run("missing balance", func(t *testing.T) {
		client := &fakeDynamoDBClient{
			getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
				return dynamodbclient.ErrItemNotFound
			},
		}
		repository := NewDynamoDBBalanceRepository(client, "table")

		_, err := repository.FindOne(context.Background(), "user-1", "missing")

		if !errors.Is(err, port.ErrBalanceNotFound) {
			t.Errorf("got %v, want %v", err, port.ErrBalanceNotFound)
		}
	})
}

func TestDynamoDBBalanceRepository_FindMany(t *testing.T) {
	updatedAt := time.Date(2026, 11, 20, 1, 41, 2, 0, time.UTC)

	t.Run("batch gets balances strongly consistently and maps missing keys to zero", func(t *testing.T) {
		var captured *dynamodbclient.BatchGetItemInput
		client := &fakeDynamoDBClient{
			batchGetItem: func(
				ctx context.Context,
				input *dynamodbclient.BatchGetItemInput,
				output any,
			) error {
				captured = input
				items := output.(*[]balanceItem)
				*items = append(*items, balanceItem{
					AccountID: "cash-id",
					Balance:   attributevalue.Number("-1250.50"),
					UpdatedAt: updatedAt.Format(time.RFC3339Nano),
				})
				return nil
			},
		}
		repository := NewDynamoDBBalanceRepository(client, "table")

		got, err := repository.FindMany(context.Background(), "user-1", []string{"cash-id", "groceries-id"})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if captured.TableName != "table" {
			t.Errorf("got %v, want %v", captured.TableName, "table")
		}
		if captured.ConsistentRead == nil || !*captured.ConsistentRead {
			t.Errorf("got consistent read %v, want true", captured.ConsistentRead)
		}
		if len(captured.Keys) != 2 {
			t.Fatalf("got %d keys, want %d: %v", len(captured.Keys), 2, captured.Keys)
		}
		if captured.Keys[0]["PK"] != "USER#user-1" || captured.Keys[0]["SK"] != "BALANCE#cash-id" {
			t.Errorf("got key %v", captured.Keys[0])
		}
		if captured.Keys[1]["PK"] != "USER#user-1" || captured.Keys[1]["SK"] != "BALANCE#groceries-id" {
			t.Errorf("got key %v", captured.Keys[1])
		}

		if len(got) != 2 {
			t.Fatalf("got %d balances, want %d", len(got), 2)
		}
		if cash := got["cash-id"]; cash.AccountID != "cash-id" || cash.Balance.String() != "-1250.5" || !cash.UpdatedAt.Equal(updatedAt) {
			t.Errorf("got cash balance %+v", cash)
		}
		if groceries := got["groceries-id"]; groceries.AccountID != "groceries-id" || groceries.Balance.String() != "0" || !groceries.UpdatedAt.IsZero() {
			t.Errorf("got missing balance %+v, want zero", groceries)
		}
	})

	t.Run("deduplicates batch keys", func(t *testing.T) {
		var captured *dynamodbclient.BatchGetItemInput
		client := &fakeDynamoDBClient{
			batchGetItem: func(
				ctx context.Context,
				input *dynamodbclient.BatchGetItemInput,
				output any,
			) error {
				captured = input
				return nil
			},
		}
		repository := NewDynamoDBBalanceRepository(client, "table")

		got, err := repository.FindMany(context.Background(), "user-1", []string{"cash-id", "cash-id", "groceries-id"})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(captured.Keys) != 2 {
			t.Fatalf("got %d keys, want %d: %v", len(captured.Keys), 2, captured.Keys)
		}
		if len(got) != 2 {
			t.Fatalf("got %d balances, want %d", len(got), 2)
		}
		if got["cash-id"].Balance.String() != "0" || got["groceries-id"].Balance.String() != "0" {
			t.Errorf("got balances %+v, want zeroes", got)
		}
	})

	t.Run("empty account ids skips batch get", func(t *testing.T) {
		calls := 0
		client := &fakeDynamoDBClient{
			batchGetItem: func(
				ctx context.Context,
				input *dynamodbclient.BatchGetItemInput,
				output any,
			) error {
				calls++
				return nil
			},
		}
		repository := NewDynamoDBBalanceRepository(client, "table")

		got, err := repository.FindMany(context.Background(), "user-1", nil)
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if calls != 0 {
			t.Errorf("got %d batch calls, want %d", calls, 0)
		}
		if got == nil || len(got) != 0 {
			t.Errorf("got %v, want empty non-nil map", got)
		}
	})

	t.Run("batch get error wrapped", func(t *testing.T) {
		boom := errors.New("boom")
		client := &fakeDynamoDBClient{
			batchGetItem: func(
				ctx context.Context,
				input *dynamodbclient.BatchGetItemInput,
				output any,
			) error {
				return boom
			},
		}
		repository := NewDynamoDBBalanceRepository(client, "table")

		_, err := repository.FindMany(context.Background(), "user-1", []string{"cash-id"})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}

func reversalTestPlan(t *testing.T) port.LedgerPlan {
	t.Helper()

	originalOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
	occurredAt := time.Date(2026, 12, 2, 10, 15, 0, 0, time.UTC)
	createdAt := occurredAt.Add(2 * time.Second)

	return port.LedgerPlan{
		UserID: "user-1",
		Transaction: entity.Transaction{
			ID:                    "reversal-1",
			Description:           "Weekly groceries",
			OccurredAt:            occurredAt,
			CreatedAt:             createdAt,
			ReversesTransactionID: "orig-id",
			ReversesOccurredAt:    &originalOccurredAt,
		},
		Postings: []entity.Posting{
			{ID: "rev-post-1", TransactionID: "reversal-1", AccountID: "cash-id", Amount: testDecimal(t, "1250")},
			{ID: "rev-post-2", TransactionID: "reversal-1", AccountID: "groceries-id", Amount: testDecimal(t, "-1250")},
		},
		BalanceDeltas: []port.BalanceDelta{
			{AccountID: "cash-id", Amount: testDecimal(t, "1250")},
			{AccountID: "groceries-id", Amount: testDecimal(t, "-1250")},
		},
		Reversal: &port.ReversalPlan{
			OriginalID:         "orig-id",
			OriginalOccurredAt: originalOccurredAt,
			ReversedAt:         createdAt,
			OriginalPostings: []entity.Posting{
				{ID: "post-1", TransactionID: "orig-id", AccountID: "cash-id", Amount: testDecimal(t, "-1250")},
				{ID: "post-2", TransactionID: "orig-id", AccountID: "groceries-id", Amount: testDecimal(t, "1250")},
			},
			ReversedEntry: entity.ReversedEntry{
				OriginalID:                  "orig-id",
				OriginalOccurredAt:          originalOccurredAt,
				ReversalID:                  "reversal-1",
				ReversalOccurredAt:          occurredAt,
				Description:                 "Weekly groceries",
				OriginalDisplayAmount:       testDecimal(t, "-1250"),
				OriginalDisplayAccountID:    "cash-id",
				OriginalDisplayKind:         entity.DisplayKindExpense,
				OriginalDisplayAccountCount: 2,
				ReversalDisplayAmount:       testDecimal(t, "1250"),
				ReversalDisplayAccountID:    "cash-id",
				ReversalKind:                entity.ReversalKind,
				ReversalDisplayAccountCount: 2,
			},
		},
	}
}

func TestDynamoDBUnitOfWork_CommitReversal(t *testing.T) {
	t.Run("writes reversal item set with guard and deletes in one transaction", func(t *testing.T) {
		calls := 0
		var captured *dynamodbclient.TransactWriteItemsInput
		client := &fakeDynamoDBClient{
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				calls++
				captured = input
				return nil
			},
		}
		unitOfWork := NewDynamoDBUnitOfWork(client, "table")
		plan := reversalTestPlan(t)

		if err := unitOfWork.Commit(context.Background(), plan); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if calls != 1 {
			t.Fatalf("got %d transact calls, want %d", calls, 1)
		}
		if len(captured.TransactItems) != 10 {
			t.Fatalf("got %d transact items, want %d", len(captured.TransactItems), 10)
		}

		puts, updates, deletes := 0, 0, 0
		for _, item := range captured.TransactItems {
			if item.Put != nil {
				puts++
			}
			if item.Update != nil {
				updates++
			}
			if item.Delete != nil {
				deletes++
			}
		}
		if puts != 4 || updates != 3 || deletes != 3 {
			t.Errorf("got puts %d updates %d deletes %d, want 4 3 3", puts, updates, deletes)
		}
		for index, item := range captured.TransactItems {
			if item.Update != nil && item.Update.Key["SK"] != nil {
				if sk, ok := item.Update.Key["SK"].(string); ok && len(sk) >= len("ACCOUNT#") && sk[:len("ACCOUNT#")] == "ACCOUNT#" {
					t.Errorf("update %d: got account item mutation %v, want tombstone retained", index, item.Update.Key)
				}
			}
			if item.Delete != nil && item.Delete.Key["SK"] != nil {
				if sk, ok := item.Delete.Key["SK"].(string); ok && len(sk) >= len("ACCOUNT#") && sk[:len("ACCOUNT#")] == "ACCOUNT#" {
					t.Errorf("delete %d: got account item mutation %v, want tombstone retained", index, item.Delete.Key)
				}
			}
		}

		headerPut := captured.TransactItems[0].Put
		if headerPut == nil {
			t.Fatal("got nil header put, want non-nil")
		}
		if headerPut.ConditionExpression == nil || *headerPut.ConditionExpression != "attribute_not_exists(PK)" {
			t.Errorf("got condition %v, want attribute_not_exists(PK)", headerPut.ConditionExpression)
		}
		assertItem(t, headerPut.Item, map[string]any{
			"PK":                      "USER#user-1",
			"SK":                      "TRANSACTION#2026-12-02T10:15:00Z#reversal-1",
			"id":                      "reversal-1",
			"description":             "Weekly groceries",
			"occurred_at":             "2026-12-02T10:15:00Z",
			"created_at":              "2026-12-02T10:15:02Z",
			"reverses_transaction_id": "orig-id",
			"reverses_occurred_at":    "2026-11-20T01:41:00Z",
		})

		for index, posting := range plan.Postings {
			put := captured.TransactItems[1+index].Put
			if put == nil {
				t.Fatalf("posting %d: got nil put, want non-nil", index)
			}
			if put.ConditionExpression != nil {
				t.Errorf("posting %d: got condition %v, want nil", index, put.ConditionExpression)
			}
			want := map[string]any{
				"PK":             "USER#user-1",
				"SK":             "TRANSACTION#2026-12-02T10:15:00Z#reversal-1#POSTING#" + posting.ID,
				"id":             posting.ID,
				"transaction_id": "reversal-1",
				"account_id":     posting.AccountID,
			}
			if len(put.Item) != len(want)+1 {
				t.Errorf("posting %d: got %d attributes, want %d", index, len(put.Item), len(want)+1)
			}
			for key, value := range want {
				if put.Item[key] != value {
					t.Errorf("posting %d %q: got %v, want %v", index, key, put.Item[key], value)
				}
			}
			assertDecimal(t, put.Item["amount"], posting.Amount.String())
		}

		for index, delta := range plan.BalanceDeltas {
			update := captured.TransactItems[3+index].Update
			if update == nil {
				t.Fatalf("delta %d: got nil update, want non-nil", index)
			}
			if update.ConditionExpression != nil {
				t.Errorf("delta %d: got condition %v, want nil", index, update.ConditionExpression)
			}
			if update.Key["PK"] != "USER#user-1" || update.Key["SK"] != "BALANCE#"+delta.AccountID {
				t.Errorf("delta %d: got key %v", index, update.Key)
			}
			if update.UpdateExpression != "SET account_id = if_not_exists(account_id, :account_id), updated_at = if_not_exists(updated_at, :updated_at) ADD #balance :delta" {
				t.Errorf("delta %d: got expression %v", index, update.UpdateExpression)
			}
			if update.ExpressionAttributeNames["#balance"] != "balance" {
				t.Errorf("delta %d: got names %v", index, update.ExpressionAttributeNames)
			}
			if update.ExpressionAttributeValues[":account_id"] != delta.AccountID {
				t.Errorf("delta %d: got account_id %v", index, update.ExpressionAttributeValues[":account_id"])
			}
			if update.ExpressionAttributeValues[":updated_at"] != "2026-12-02T10:15:02Z" {
				t.Errorf("delta %d: got updated_at %v", index, update.ExpressionAttributeValues[":updated_at"])
			}
			assertDecimal(t, update.ExpressionAttributeValues[":delta"], delta.Amount.String())
		}

		originalUpdate := captured.TransactItems[5].Update
		if originalUpdate == nil {
			t.Fatal("got nil original update, want non-nil")
		}
		if originalUpdate.Key["PK"] != "USER#user-1" || originalUpdate.Key["SK"] != "TRANSACTION#2026-11-20T01:41:00Z#orig-id" {
			t.Errorf("got original key %v", originalUpdate.Key)
		}
		if originalUpdate.UpdateExpression != "SET reversed_at = :reversed_at, reversed_by_transaction_id = :reversed_by_transaction_id, reversed_by_occurred_at = :reversed_by_occurred_at" {
			t.Errorf("got update expression %v", originalUpdate.UpdateExpression)
		}
		if originalUpdate.ConditionExpression == nil || *originalUpdate.ConditionExpression != "attribute_not_exists(reversed_at)" {
			t.Errorf("got condition %v, want attribute_not_exists(reversed_at)", originalUpdate.ConditionExpression)
		}
		if originalUpdate.ExpressionAttributeValues[":reversed_at"] != "2026-12-02T10:15:02Z" {
			t.Errorf("got reversed_at %v", originalUpdate.ExpressionAttributeValues[":reversed_at"])
		}
		if originalUpdate.ExpressionAttributeValues[":reversed_by_transaction_id"] != "reversal-1" {
			t.Errorf("got reversed_by_transaction_id %v", originalUpdate.ExpressionAttributeValues[":reversed_by_transaction_id"])
		}
		if originalUpdate.ExpressionAttributeValues[":reversed_by_occurred_at"] != "2026-12-02T10:15:00Z" {
			t.Errorf("got reversed_by_occurred_at %v", originalUpdate.ExpressionAttributeValues[":reversed_by_occurred_at"])
		}

		summaryDelete := captured.TransactItems[6].Delete
		if summaryDelete == nil {
			t.Fatal("got nil summary delete, want non-nil")
		}
		if summaryDelete.ConditionExpression != nil {
			t.Errorf("got summary delete condition %v, want nil", summaryDelete.ConditionExpression)
		}
		if summaryDelete.Key["PK"] != "USER#user-1" || summaryDelete.Key["SK"] != "TRANSACTION_SUMMARY#2026-11-20T01:41:00Z#orig-id" {
			t.Errorf("got summary delete key %v", summaryDelete.Key)
		}

		for index, posting := range plan.Reversal.OriginalPostings {
			deleteItem := captured.TransactItems[7+index].Delete
			if deleteItem == nil {
				t.Fatalf("entry %d: got nil delete, want non-nil", index)
			}
			if deleteItem.ConditionExpression != nil {
				t.Errorf("entry %d: got condition %v, want nil", index, deleteItem.ConditionExpression)
			}
			wantSK := "ACCOUNT_STATEMENT_ENTRY#" + posting.AccountID + "#2026-11-20T01:41:00Z#" + posting.ID
			if deleteItem.Key["PK"] != "USER#user-1" || deleteItem.Key["SK"] != wantSK {
				t.Errorf("entry %d: got key %v, want SK %v", index, deleteItem.Key, wantSK)
			}
		}

		reversedPut := captured.TransactItems[9].Put
		if reversedPut == nil {
			t.Fatal("got nil paired reversed entry put, want non-nil")
		}
		if reversedPut.ConditionExpression != nil {
			t.Errorf("got paired reversed entry condition %v, want nil", reversedPut.ConditionExpression)
		}
		assertItem(t, reversedPut.Item, map[string]any{
			"PK":                             "USER#user-1",
			"SK":                             "REVERSED_ENTRY#2026-11-20T01:41:00Z#orig-id",
			"original_id":                    "orig-id",
			"original_occurred_at":           "2026-11-20T01:41:00Z",
			"reversal_id":                    "reversal-1",
			"reversal_occurred_at":           "2026-12-02T10:15:00Z",
			"description":                    "Weekly groceries",
			"original_display_amount":        "-1250",
			"original_display_account_id":    "cash-id",
			"original_display_kind":          "expense",
			"original_display_account_count": 2,
			"reversal_display_amount":        "1250",
			"reversal_display_account_id":    "cash-id",
			"reversal_kind":                  "reversal",
			"reversal_display_account_count": 2,
		})
	})

	t.Run("keeps 32-leg reversal with paired projection within transaction item limit", func(t *testing.T) {
		originalOccurredAt := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
		occurredAt := time.Date(2026, 12, 2, 10, 15, 0, 0, time.UTC)
		createdAt := occurredAt.Add(2 * time.Second)
		plan := port.LedgerPlan{
			UserID: "user-1",
			Transaction: entity.Transaction{
				ID:          "reversal-max",
				Description: "Maximum split",
				OccurredAt:  occurredAt,
				CreatedAt:   createdAt,
			},
			Reversal: &port.ReversalPlan{
				OriginalID:         "orig-max",
				OriginalOccurredAt: originalOccurredAt,
				ReversedAt:         createdAt,
				ReversedEntry: entity.ReversedEntry{
					OriginalID:                  "orig-max",
					OriginalOccurredAt:          originalOccurredAt,
					ReversalID:                  "reversal-max",
					ReversalOccurredAt:          occurredAt,
					Description:                 "Maximum split",
					OriginalDisplayAmount:       testDecimal(t, "-16"),
					OriginalDisplayAccountID:    "account-00",
					OriginalDisplayKind:         entity.DisplayKindSplit,
					OriginalDisplayAccountCount: entity.MaxPostings,
					ReversalDisplayAmount:       testDecimal(t, "16"),
					ReversalDisplayAccountID:    "account-00",
					ReversalKind:                entity.ReversalKind,
					ReversalDisplayAccountCount: entity.MaxPostings,
				},
			},
		}
		for index := 0; index < entity.MaxPostings; index++ {
			accountID := fmt.Sprintf("account-%02d", index)
			amount := "1"
			if index >= entity.MaxPostings/2 {
				amount = "-1"
			}
			postingID := fmt.Sprintf("rev-post-%02d", index)
			plan.Postings = append(plan.Postings, entity.Posting{
				ID:            postingID,
				TransactionID: "reversal-max",
				AccountID:     accountID,
				Amount:        testDecimal(t, amount),
			})
			plan.BalanceDeltas = append(plan.BalanceDeltas, port.BalanceDelta{
				AccountID: accountID,
				Amount:    testDecimal(t, amount),
			})
			plan.Reversal.OriginalPostings = append(plan.Reversal.OriginalPostings, entity.Posting{
				ID:            fmt.Sprintf("post-%02d", index),
				TransactionID: "orig-max",
				AccountID:     accountID,
				Amount:        testDecimal(t, "1"),
			})
		}
		var captured *dynamodbclient.TransactWriteItemsInput
		client := &fakeDynamoDBClient{
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				captured = input
				return nil
			},
		}
		unitOfWork := NewDynamoDBUnitOfWork(client, "table")

		if err := unitOfWork.Commit(context.Background(), plan); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if len(captured.TransactItems) != 100 {
			t.Errorf("got %d transact items, want %d", len(captured.TransactItems), 100)
		}
		if len(captured.TransactItems) > 100 {
			t.Errorf("got %d transact items, want at most 100", len(captured.TransactItems))
		}
		lastPut := captured.TransactItems[len(captured.TransactItems)-1].Put
		if lastPut == nil {
			t.Fatal("got nil paired reversed entry put, want non-nil")
		}
		if lastPut.Item["SK"] != "REVERSED_ENTRY#2026-11-20T01:41:00Z#orig-max" {
			t.Errorf("got paired SK %v", lastPut.Item["SK"])
		}
	})

	t.Run("condition failure maps to condition failed with one call", func(t *testing.T) {
		calls := 0
		client := &fakeDynamoDBClient{
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				calls++
				return dynamodbclient.ErrConditionFailed
			},
		}
		unitOfWork := NewDynamoDBUnitOfWork(client, "table")

		err := unitOfWork.Commit(context.Background(), reversalTestPlan(t))

		if !errors.Is(err, port.ErrConditionFailed) {
			t.Errorf("got %v, want %v", err, port.ErrConditionFailed)
		}
		if calls != 1 {
			t.Errorf("got %d calls, want %d", calls, 1)
		}
	})

	t.Run("unexpected error wrapped", func(t *testing.T) {
		boom := errors.New("boom")
		client := &fakeDynamoDBClient{
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				return boom
			},
		}
		unitOfWork := NewDynamoDBUnitOfWork(client, "table")

		err := unitOfWork.Commit(context.Background(), reversalTestPlan(t))

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}

func stringPointer(value string) *string {
	return &value
}
