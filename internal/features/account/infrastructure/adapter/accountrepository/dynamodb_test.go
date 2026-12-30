package account

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	port "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
	"github.com/hyoaru/itala-api/internal/shared/infrastructure/external/dynamodbclient"
)

type fakeDynamoDBClient struct {
	dynamodbclient.DynamoDBClient
	transactWriteItems func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error
	query              func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error)
	getItem            func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error
	batchGetItem       func(ctx context.Context, input *dynamodbclient.BatchGetItemInput, output any) error
	updateItem         func(ctx context.Context, input *dynamodbclient.UpdateItemInput) error
}

func (f *fakeDynamoDBClient) TransactWriteItems(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
	return f.transactWriteItems(ctx, input)
}

func (f *fakeDynamoDBClient) Query(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
	return f.query(ctx, input, output)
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

func (f *fakeDynamoDBClient) UpdateItem(ctx context.Context, input *dynamodbclient.UpdateItemInput) error {
	return f.updateItem(ctx, input)
}

func testAccount(now time.Time) entity.Account {
	return entity.Account{
		ID:        "account-1",
		Name:      "Cash",
		Type:      entity.AccountTypeAsset,
		Icon:      entity.AccountIconCash,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func testAccountItem(account entity.Account) findAccountItem {
	createdAt := account.CreatedAt.Format(time.RFC3339Nano)
	updatedAt := account.UpdatedAt.Format(time.RFC3339Nano)
	item := findAccountItem{
		ID:        account.ID,
		Name:      account.Name,
		Type:      string(account.Type),
		Icon:      string(account.Icon),
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}
	if account.DeletedAt != nil {
		deletedAt := account.DeletedAt.Format(time.RFC3339Nano)
		item.DeletedAt = &deletedAt
	}
	return item
}

func TestDynamoDBAccountRepository_Create(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	t.Run("writes account and name lock without balance", func(t *testing.T) {
		var captured *dynamodbclient.TransactWriteItemsInput
		client := &fakeDynamoDBClient{
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				captured = input
				return nil
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")
		account := testAccount(now)

		if err := repository.Create(context.Background(), "user-1", account); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(captured.TransactItems) != 2 {
			t.Fatalf("got %d transact items, want %d", len(captured.TransactItems), 2)
		}

		accountPut := captured.TransactItems[0].Put
		if accountPut == nil {
			t.Fatal("got nil account put, want non-nil")
		}
		if accountPut.TableName != "table" {
			t.Errorf("got %v, want %v", accountPut.TableName, "table")
		}
		if accountPut.ConditionExpression == nil || *accountPut.ConditionExpression != "attribute_not_exists(PK)" {
			t.Errorf("got %v, want attribute_not_exists(PK)", accountPut.ConditionExpression)
		}

		wantAccountItem := map[string]any{
			"PK":         "USER#user-1",
			"SK":         "ACCOUNT#account-1",
			"id":         "account-1",
			"name":       "Cash",
			"type":       "asset",
			"icon":       "cash",
			"created_at": now.Format(time.RFC3339Nano),
			"updated_at": now.Format(time.RFC3339Nano),
		}
		if len(accountPut.Item) != len(wantAccountItem) {
			t.Errorf("got %d account item attributes, want %d: %v", len(accountPut.Item), len(wantAccountItem), accountPut.Item)
		}
		for key, want := range wantAccountItem {
			if got := accountPut.Item[key]; got != want {
				t.Errorf("account item %q: got %v, want %v", key, got, want)
			}
		}
		if _, exists := accountPut.Item["balance"]; exists {
			t.Error("got balance attribute on account item, want none")
		}

		namePut := captured.TransactItems[1].Put
		if namePut == nil {
			t.Fatal("got nil name put, want non-nil")
		}
		if namePut.TableName != "table" {
			t.Errorf("got %v, want %v", namePut.TableName, "table")
		}
		if namePut.ConditionExpression == nil || *namePut.ConditionExpression != "attribute_not_exists(PK)" {
			t.Errorf("got %v, want attribute_not_exists(PK)", namePut.ConditionExpression)
		}

		wantNameItem := map[string]any{
			"PK":         "USER#user-1",
			"SK":         "ACCOUNT_NAME#cash",
			"account_id": "account-1",
		}
		if len(namePut.Item) != len(wantNameItem) {
			t.Errorf("got %d name item attributes, want %d: %v", len(namePut.Item), len(wantNameItem), namePut.Item)
		}
		for key, want := range wantNameItem {
			if got := namePut.Item[key]; got != want {
				t.Errorf("name item %q: got %v, want %v", key, got, want)
			}
		}
	})

	t.Run("omits icon when no override", func(t *testing.T) {
		var captured *dynamodbclient.TransactWriteItemsInput
		client := &fakeDynamoDBClient{
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				captured = input
				return nil
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")
		account := testAccount(now)
		account.Icon = ""

		if err := repository.Create(context.Background(), "user-1", account); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if _, exists := captured.TransactItems[0].Put.Item["icon"]; exists {
			t.Error("got icon attribute, want omitted")
		}
	})

	t.Run("normalizes lock name", func(t *testing.T) {
		var captured *dynamodbclient.TransactWriteItemsInput
		client := &fakeDynamoDBClient{
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				captured = input
				return nil
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")
		account := testAccount(now)
		account.Name = "  Ｃａｓｈ  "

		if err := repository.Create(context.Background(), "user-1", account); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if got := captured.TransactItems[1].Put.Item["SK"]; got != "ACCOUNT_NAME#cash" {
			t.Errorf("got %v, want %v", got, "ACCOUNT_NAME#cash")
		}
	})

	t.Run("condition failed maps to account exists", func(t *testing.T) {
		client := &fakeDynamoDBClient{
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				return dynamodbclient.ErrConditionFailed
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")

		err := repository.Create(context.Background(), "user-1", testAccount(now))

		if !errors.Is(err, port.ErrAccountExists) {
			t.Errorf("got %v, want %v", err, port.ErrAccountExists)
		}
	})

	t.Run("unexpected error wrapped", func(t *testing.T) {
		boom := errors.New("boom")
		client := &fakeDynamoDBClient{
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				return boom
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")

		err := repository.Create(context.Background(), "user-1", testAccount(now))

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}

func TestDynamoDBAccountRepository_Find(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	account := testAccount(now)

	t.Run("queries live accounts strongly consistently", func(t *testing.T) {
		var captured *dynamodbclient.QueryInput
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				captured = input
				items := output.(*[]findAccountItem)
				*items = append(*items, testAccountItem(account))
				return dynamodbclient.QueryOutput{}, nil
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")

		page, err := repository.Find(context.Background(), "user-1", port.AccountQuery{Limit: 40})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(page.Accounts) != 1 {
			t.Fatalf("got %d accounts, want %d", len(page.Accounts), 1)
		}
		if got := page.Accounts[0]; got.ID != account.ID || got.Type != account.Type || got.Icon != account.Icon {
			t.Errorf("got %+v, want %+v", got, account)
		}

		if captured.TableName != "table" {
			t.Errorf("got %v, want %v", captured.TableName, "table")
		}
		if captured.ConsistentRead == nil || !*captured.ConsistentRead {
			t.Errorf("got consistent read %v, want true", captured.ConsistentRead)
		}
		if captured.FilterExpression == nil || *captured.FilterExpression != "attribute_not_exists(deleted_at)" {
			t.Errorf("got filter %v, want attribute_not_exists(deleted_at)", captured.FilterExpression)
		}
		if captured.KeyConditionExpression == nil || *captured.KeyConditionExpression != "PK = :pk AND begins_with(SK, :sk)" {
			t.Errorf("got key condition %v", captured.KeyConditionExpression)
		}
		if captured.ExpressionAttributeValues[":pk"] != "USER#user-1" || captured.ExpressionAttributeValues[":sk"] != "ACCOUNT#" {
			t.Errorf("got expression values %v", captured.ExpressionAttributeValues)
		}
		if captured.Limit == nil || *captured.Limit != 40 {
			t.Errorf("got limit %v, want 40", captured.Limit)
		}
	})

	t.Run("query error wrapped", func(t *testing.T) {
		boom := errors.New("boom")
		client := &fakeDynamoDBClient{
			query: func(ctx context.Context, input *dynamodbclient.QueryInput, output any) (dynamodbclient.QueryOutput, error) {
				return dynamodbclient.QueryOutput{}, boom
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")

		_, err := repository.Find(context.Background(), "user-1", port.AccountQuery{})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}

func TestDynamoDBAccountRepository_FindOne(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	account := testAccount(now)

	t.Run("gets account strongly consistently", func(t *testing.T) {
		var captured *dynamodbclient.GetItemInput
		client := &fakeDynamoDBClient{
			getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
				captured = input
				item := output.(*findAccountItem)
				*item = testAccountItem(account)
				return nil
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")

		got, err := repository.FindOne(context.Background(), "user-1", account.ID)
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if got != account {
			t.Errorf("got %+v, want %+v", got, account)
		}
		if captured.ConsistentRead == nil || !*captured.ConsistentRead {
			t.Errorf("got consistent read %v, want true", captured.ConsistentRead)
		}
		if captured.Key["PK"] != "USER#user-1" || captured.Key["SK"] != "ACCOUNT#account-1" {
			t.Errorf("got key %v", captured.Key)
		}
	})

	t.Run("missing account", func(t *testing.T) {
		client := &fakeDynamoDBClient{
			getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
				return dynamodbclient.ErrItemNotFound
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")

		_, err := repository.FindOne(context.Background(), "user-1", "missing")

		if !errors.Is(err, port.ErrAccountNotFound) {
			t.Errorf("got %v, want %v", err, port.ErrAccountNotFound)
		}
	})

	t.Run("deleted account hidden", func(t *testing.T) {
		deletedAt := now
		deletedAccount := account
		deletedAccount.DeletedAt = &deletedAt
		client := &fakeDynamoDBClient{
			getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
				item := output.(*findAccountItem)
				*item = testAccountItem(deletedAccount)
				return nil
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")

		_, err := repository.FindOne(context.Background(), "user-1", account.ID)

		if !errors.Is(err, port.ErrAccountNotFound) {
			t.Errorf("got %v, want %v", err, port.ErrAccountNotFound)
		}
	})
}

func TestDynamoDBAccountRepository_Update(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	updatedAt := now.Add(time.Hour)
	current := testAccount(now)

	newClient := func(capture **dynamodbclient.TransactWriteItemsInput, transactErr error) *fakeDynamoDBClient {
		return &fakeDynamoDBClient{
			getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
				item := output.(*findAccountItem)
				*item = testAccountItem(current)
				return nil
			},
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				if capture != nil {
					*capture = input
				}
				return transactErr
			},
		}
	}

	t.Run("rename moves lock in one transaction", func(t *testing.T) {
		var captured *dynamodbclient.TransactWriteItemsInput
		repository := NewDynamoDBAccountRepository(newClient(&captured, nil), "table")
		updated := current
		updated.Name = "Savings"
		updated.UpdatedAt = updatedAt

		if err := repository.Update(context.Background(), "user-1", updated); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(captured.TransactItems) != 3 {
			t.Fatalf("got %d transact items, want %d", len(captured.TransactItems), 3)
		}

		accountUpdate := captured.TransactItems[0].Update
		if accountUpdate == nil {
			t.Fatal("got nil account update, want non-nil")
		}
		if accountUpdate.Key["PK"] != "USER#user-1" || accountUpdate.Key["SK"] != "ACCOUNT#account-1" {
			t.Errorf("got key %v", accountUpdate.Key)
		}
		if accountUpdate.ConditionExpression == nil || *accountUpdate.ConditionExpression != "attribute_exists(PK) AND attribute_not_exists(deleted_at) AND updated_at = :old_updated_at" {
			t.Errorf("got condition %v", accountUpdate.ConditionExpression)
		}
		if accountUpdate.UpdateExpression != "SET updated_at = :updated_at, #name = :name" {
			t.Errorf("got expression %v", accountUpdate.UpdateExpression)
		}
		if accountUpdate.ExpressionAttributeNames["#name"] != "name" {
			t.Errorf("got names %v", accountUpdate.ExpressionAttributeNames)
		}
		if accountUpdate.ExpressionAttributeValues[":name"] != "Savings" {
			t.Errorf("got values %v", accountUpdate.ExpressionAttributeValues)
		}
		if accountUpdate.ExpressionAttributeValues[":updated_at"] != updatedAt.Format(time.RFC3339Nano) {
			t.Errorf("got updated_at %v", accountUpdate.ExpressionAttributeValues[":updated_at"])
		}
		if accountUpdate.ExpressionAttributeValues[":old_updated_at"] != now.Format(time.RFC3339Nano) {
			t.Errorf("got old_updated_at %v", accountUpdate.ExpressionAttributeValues[":old_updated_at"])
		}

		nameDelete := captured.TransactItems[1].Delete
		if nameDelete == nil {
			t.Fatal("got nil name delete, want non-nil")
		}
		if nameDelete.Key["PK"] != "USER#user-1" || nameDelete.Key["SK"] != "ACCOUNT_NAME#cash" {
			t.Errorf("got key %v", nameDelete.Key)
		}
		if nameDelete.ConditionExpression == nil || *nameDelete.ConditionExpression != "account_id = :account_id" {
			t.Errorf("got condition %v", nameDelete.ConditionExpression)
		}
		if nameDelete.ExpressionAttributeValues[":account_id"] != "account-1" {
			t.Errorf("got values %v", nameDelete.ExpressionAttributeValues)
		}

		namePut := captured.TransactItems[2].Put
		if namePut == nil {
			t.Fatal("got nil name put, want non-nil")
		}
		if namePut.Item["PK"] != "USER#user-1" || namePut.Item["SK"] != "ACCOUNT_NAME#savings" || namePut.Item["account_id"] != "account-1" {
			t.Errorf("got item %v", namePut.Item)
		}
		if namePut.ConditionExpression == nil || *namePut.ConditionExpression != "attribute_not_exists(PK)" {
			t.Errorf("got condition %v", namePut.ConditionExpression)
		}
	})

	t.Run("icon only skips lock writes", func(t *testing.T) {
		var captured *dynamodbclient.TransactWriteItemsInput
		repository := NewDynamoDBAccountRepository(newClient(&captured, nil), "table")
		updated := current
		updated.Icon = entity.AccountIconBank
		updated.UpdatedAt = updatedAt

		if err := repository.Update(context.Background(), "user-1", updated); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(captured.TransactItems) != 1 {
			t.Fatalf("got %d transact items, want %d", len(captured.TransactItems), 1)
		}

		accountUpdate := captured.TransactItems[0].Update
		if accountUpdate.UpdateExpression != "SET updated_at = :updated_at, #icon = :icon" {
			t.Errorf("got expression %v", accountUpdate.UpdateExpression)
		}
		if accountUpdate.ExpressionAttributeNames["#icon"] != "icon" {
			t.Errorf("got names %v", accountUpdate.ExpressionAttributeNames)
		}
		if accountUpdate.ExpressionAttributeValues[":icon"] != "bank" {
			t.Errorf("got values %v", accountUpdate.ExpressionAttributeValues)
		}
		if _, exists := accountUpdate.ExpressionAttributeValues[":name"]; exists {
			t.Errorf("got %v, want no name value", accountUpdate.ExpressionAttributeValues)
		}
	})

	t.Run("empty icon removes override", func(t *testing.T) {
		var captured *dynamodbclient.TransactWriteItemsInput
		repository := NewDynamoDBAccountRepository(newClient(&captured, nil), "table")
		updated := current
		updated.Icon = ""
		updated.UpdatedAt = updatedAt

		if err := repository.Update(context.Background(), "user-1", updated); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(captured.TransactItems) != 1 {
			t.Fatalf("got %d transact items, want %d", len(captured.TransactItems), 1)
		}

		accountUpdate := captured.TransactItems[0].Update
		if accountUpdate.UpdateExpression != "SET updated_at = :updated_at REMOVE #icon" {
			t.Errorf("got expression %v", accountUpdate.UpdateExpression)
		}
		if _, exists := accountUpdate.ExpressionAttributeValues[":icon"]; exists {
			t.Errorf("got %v, want no icon value", accountUpdate.ExpressionAttributeValues)
		}
	})

	t.Run("same normalized name skips lock writes", func(t *testing.T) {
		var captured *dynamodbclient.TransactWriteItemsInput
		repository := NewDynamoDBAccountRepository(newClient(&captured, nil), "table")
		updated := current
		updated.Name = " CASH "
		updated.UpdatedAt = updatedAt

		if err := repository.Update(context.Background(), "user-1", updated); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(captured.TransactItems) != 1 {
			t.Fatalf("got %d transact items, want %d", len(captured.TransactItems), 1)
		}

		accountUpdate := captured.TransactItems[0].Update
		if accountUpdate.UpdateExpression != "SET updated_at = :updated_at, #name = :name" {
			t.Errorf("got expression %v", accountUpdate.UpdateExpression)
		}
		if accountUpdate.ExpressionAttributeValues[":name"] != " CASH " {
			t.Errorf("got values %v", accountUpdate.ExpressionAttributeValues)
		}
	})

	t.Run("duplicate name conflict", func(t *testing.T) {
		repository := NewDynamoDBAccountRepository(newClient(nil, dynamodbclient.ErrConditionFailed), "table")
		updated := current
		updated.Name = "Savings"
		updated.UpdatedAt = updatedAt

		err := repository.Update(context.Background(), "user-1", updated)

		if !errors.Is(err, port.ErrAccountExists) {
			t.Errorf("got %v, want %v", err, port.ErrAccountExists)
		}
	})

	t.Run("concurrent modification without lock move", func(t *testing.T) {
		repository := NewDynamoDBAccountRepository(newClient(nil, dynamodbclient.ErrConditionFailed), "table")
		updated := current
		updated.Icon = entity.AccountIconBank
		updated.UpdatedAt = updatedAt

		err := repository.Update(context.Background(), "user-1", updated)

		if !errors.Is(err, port.ErrConcurrentModification) {
			t.Errorf("got %v, want %v", err, port.ErrConcurrentModification)
		}
	})

	t.Run("missing account", func(t *testing.T) {
		client := &fakeDynamoDBClient{
			getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
				return dynamodbclient.ErrItemNotFound
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")

		err := repository.Update(context.Background(), "user-1", current)

		if !errors.Is(err, port.ErrAccountNotFound) {
			t.Errorf("got %v, want %v", err, port.ErrAccountNotFound)
		}
	})

	t.Run("unexpected error wrapped", func(t *testing.T) {
		boom := errors.New("boom")
		repository := NewDynamoDBAccountRepository(newClient(nil, boom), "table")
		updated := current
		updated.Icon = entity.AccountIconBank
		updated.UpdatedAt = updatedAt

		err := repository.Update(context.Background(), "user-1", updated)

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}

func TestDynamoDBAccountRepository_Delete(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	account := testAccount(now)

	newClient := func(capture **dynamodbclient.TransactWriteItemsInput, transactErr error) *fakeDynamoDBClient {
		return &fakeDynamoDBClient{
			getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
				item := output.(*findAccountItem)
				*item = testAccountItem(account)
				return nil
			},
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				if capture != nil {
					*capture = input
				}
				return transactErr
			},
		}
	}

	t.Run("tombstones account and deletes lock atomically", func(t *testing.T) {
		var captured *dynamodbclient.TransactWriteItemsInput
		repository := NewDynamoDBAccountRepository(newClient(&captured, nil), "table")

		if err := repository.Delete(context.Background(), "user-1", account.ID); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(captured.TransactItems) != 2 {
			t.Fatalf("got %d transact items, want %d", len(captured.TransactItems), 2)
		}

		accountUpdate := captured.TransactItems[0].Update
		if accountUpdate == nil {
			t.Fatal("got nil account update, want non-nil")
		}
		if accountUpdate.TableName != "table" {
			t.Errorf("got %v, want %v", accountUpdate.TableName, "table")
		}
		if accountUpdate.Key["PK"] != "USER#user-1" || accountUpdate.Key["SK"] != "ACCOUNT#account-1" {
			t.Errorf("got key %v", accountUpdate.Key)
		}
		if accountUpdate.UpdateExpression != "SET deleted_at = :deleted_at, updated_at = :updated_at" {
			t.Errorf("got expression %v", accountUpdate.UpdateExpression)
		}
		if accountUpdate.ConditionExpression == nil || *accountUpdate.ConditionExpression != "attribute_exists(PK) AND attribute_not_exists(deleted_at)" {
			t.Errorf("got condition %v", accountUpdate.ConditionExpression)
		}
		deletedAt, ok := accountUpdate.ExpressionAttributeValues[":deleted_at"].(string)
		if !ok || deletedAt == "" {
			t.Errorf("got deleted_at %v, want non-empty string", accountUpdate.ExpressionAttributeValues[":deleted_at"])
		}
		if accountUpdate.ExpressionAttributeValues[":updated_at"] != deletedAt {
			t.Errorf("got updated_at %v, want %v", accountUpdate.ExpressionAttributeValues[":updated_at"], deletedAt)
		}

		nameDelete := captured.TransactItems[1].Delete
		if nameDelete == nil {
			t.Fatal("got nil name delete, want non-nil")
		}
		if nameDelete.TableName != "table" {
			t.Errorf("got %v, want %v", nameDelete.TableName, "table")
		}
		if nameDelete.Key["PK"] != "USER#user-1" || nameDelete.Key["SK"] != "ACCOUNT_NAME#cash" {
			t.Errorf("got key %v", nameDelete.Key)
		}
		if nameDelete.ConditionExpression == nil || *nameDelete.ConditionExpression != "account_id = :account_id" {
			t.Errorf("got condition %v", nameDelete.ConditionExpression)
		}
		if nameDelete.ExpressionAttributeValues[":account_id"] != "account-1" {
			t.Errorf("got values %v", nameDelete.ExpressionAttributeValues)
		}
	})

	t.Run("missing account", func(t *testing.T) {
		client := &fakeDynamoDBClient{
			getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
				return dynamodbclient.ErrItemNotFound
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")

		err := repository.Delete(context.Background(), "user-1", account.ID)

		if !errors.Is(err, port.ErrAccountNotFound) {
			t.Errorf("got %v, want %v", err, port.ErrAccountNotFound)
		}
	})

	t.Run("already deleted account conflicts", func(t *testing.T) {
		deletedAt := now
		deletedAccount := account
		deletedAccount.DeletedAt = &deletedAt
		client := &fakeDynamoDBClient{
			getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
				item := output.(*findAccountItem)
				*item = testAccountItem(deletedAccount)
				return nil
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")

		err := repository.Delete(context.Background(), "user-1", account.ID)

		if !errors.Is(err, port.ErrAccountDeleted) {
			t.Errorf("got %v, want %v", err, port.ErrAccountDeleted)
		}
	})

	t.Run("condition failed maps to deleted", func(t *testing.T) {
		repository := NewDynamoDBAccountRepository(newClient(nil, dynamodbclient.ErrConditionFailed), "table")

		err := repository.Delete(context.Background(), "user-1", account.ID)

		if !errors.Is(err, port.ErrAccountDeleted) {
			t.Errorf("got %v, want %v", err, port.ErrAccountDeleted)
		}
	})

	t.Run("unexpected error wrapped", func(t *testing.T) {
		boom := errors.New("boom")
		repository := NewDynamoDBAccountRepository(newClient(nil, boom), "table")

		err := repository.Delete(context.Background(), "user-1", account.ID)

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}

func TestFindAccountItem_toDomain(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	timestamp := now.Format(time.RFC3339Nano)

	t.Run("parses full account", func(t *testing.T) {
		item := findAccountItem{
			ID:        "account-1",
			Name:      "Cash",
			Type:      "asset",
			Icon:      "cash",
			CreatedAt: timestamp,
			UpdatedAt: timestamp,
		}

		got, err := item.toDomain()
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if got.ID != "account-1" || got.Name != "Cash" || got.Type != entity.AccountTypeAsset || got.Icon != entity.AccountIconCash {
			t.Errorf("got %+v", got)
		}
		if !got.CreatedAt.Equal(now) || !got.UpdatedAt.Equal(now) {
			t.Errorf("got timestamps %v %v, want %v", got.CreatedAt, got.UpdatedAt, now)
		}
	})

	t.Run("parses empty optional icon and deleted timestamp", func(t *testing.T) {
		deletedAt := now.Add(time.Hour).Format(time.RFC3339Nano)
		item := findAccountItem{
			ID:        "account-1",
			Name:      "Cash",
			Type:      "asset",
			DeletedAt: &deletedAt,
			CreatedAt: timestamp,
			UpdatedAt: timestamp,
		}

		got, err := item.toDomain()
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if got.Icon != "" {
			t.Errorf("got %v, want empty icon", got.Icon)
		}
		if got.DeletedAt == nil || !got.DeletedAt.Equal(now.Add(time.Hour)) {
			t.Errorf("got deleted_at %v, want %v", got.DeletedAt, now.Add(time.Hour))
		}
	})

	t.Run("rejects invalid type", func(t *testing.T) {
		item := findAccountItem{Type: "Asset", CreatedAt: timestamp, UpdatedAt: timestamp}

		if _, err := item.toDomain(); err == nil {
			t.Error("got nil error, want non-nil")
		}
	})

	t.Run("rejects invalid icon", func(t *testing.T) {
		item := findAccountItem{Type: "asset", Icon: "star", CreatedAt: timestamp, UpdatedAt: timestamp}

		if _, err := item.toDomain(); err == nil {
			t.Error("got nil error, want non-nil")
		}
	})

	t.Run("rejects invalid created_at", func(t *testing.T) {
		item := findAccountItem{Type: "asset", CreatedAt: "nope", UpdatedAt: timestamp}

		if _, err := item.toDomain(); err == nil {
			t.Error("got nil error, want non-nil")
		}
	})

	t.Run("rejects invalid updated_at", func(t *testing.T) {
		item := findAccountItem{Type: "asset", CreatedAt: timestamp, UpdatedAt: "nope"}

		if _, err := item.toDomain(); err == nil {
			t.Error("got nil error, want non-nil")
		}
	})

	t.Run("rejects invalid deleted_at", func(t *testing.T) {
		invalid := "nope"
		item := findAccountItem{Type: "asset", DeletedAt: &invalid, CreatedAt: timestamp, UpdatedAt: timestamp}

		if _, err := item.toDomain(); err == nil {
			t.Error("got nil error, want non-nil")
		}
	})
}

func TestDynamoDBAccountRepository_FindByIDs(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	t.Run("batch gets unique ids strongly consistently and includes tombstones", func(t *testing.T) {
		var captured *dynamodbclient.BatchGetItemInput
		deletedAt := now.Add(time.Hour)
		live := testAccount(now)
		live.ID = "live-id"
		deleted := testAccount(now)
		deleted.ID = "deleted-id"
		deleted.DeletedAt = &deletedAt
		client := &fakeDynamoDBClient{
			batchGetItem: func(ctx context.Context, input *dynamodbclient.BatchGetItemInput, output any) error {
				captured = input
				items := output.(*[]findAccountItem)
				*items = []findAccountItem{testAccountItem(live), testAccountItem(deleted)}
				return nil
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")

		got, err := repository.FindByIDs(context.Background(), "user-1", []string{"live-id", "deleted-id", "live-id", ""})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if captured == nil {
			t.Fatal("got nil batch get input, want non-nil")
		}
		if captured.TableName != "table" {
			t.Errorf("got table %q, want %q", captured.TableName, "table")
		}
		if captured.ConsistentRead == nil || !*captured.ConsistentRead {
			t.Errorf("got consistent read %v, want true", captured.ConsistentRead)
		}
		if len(captured.Keys) != 2 {
			t.Fatalf("got %d keys, want %d", len(captured.Keys), 2)
		}
		if captured.Keys[0]["PK"] != "USER#user-1" || captured.Keys[0]["SK"] != "ACCOUNT#live-id" {
			t.Errorf("got first key %v", captured.Keys[0])
		}
		if captured.Keys[1]["PK"] != "USER#user-1" || captured.Keys[1]["SK"] != "ACCOUNT#deleted-id" {
			t.Errorf("got second key %v", captured.Keys[1])
		}
		if len(got) != 2 {
			t.Fatalf("got %d accounts, want %d", len(got), 2)
		}
		if got["live-id"].ID != "live-id" || got["live-id"].Name != "Cash" {
			t.Errorf("got live account %+v", got["live-id"])
		}
		if got["deleted-id"].DeletedAt == nil || !got["deleted-id"].DeletedAt.Equal(deletedAt) {
			t.Errorf("got tombstoned account %+v, want deleted_at %v", got["deleted-id"], deletedAt)
		}
	})

	t.Run("omits missing account items without error", func(t *testing.T) {
		live := testAccount(now)
		live.ID = "live-id"
		client := &fakeDynamoDBClient{
			batchGetItem: func(ctx context.Context, input *dynamodbclient.BatchGetItemInput, output any) error {
				items := output.(*[]findAccountItem)
				*items = []findAccountItem{testAccountItem(live)}
				return nil
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")

		got, err := repository.FindByIDs(context.Background(), "user-1", []string{"live-id", "missing-id"})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if len(got) != 1 || got["live-id"].ID != "live-id" {
			t.Errorf("got %+v, want only live-id", got)
		}
		if _, exists := got["missing-id"]; exists {
			t.Error("got missing-id in map, want omitted")
		}
	})

	t.Run("chunks more than 100 unique ids with strong reads", func(t *testing.T) {
		var calls []*dynamodbclient.BatchGetItemInput
		client := &fakeDynamoDBClient{
			batchGetItem: func(ctx context.Context, input *dynamodbclient.BatchGetItemInput, output any) error {
				calls = append(calls, input)
				return nil
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")
		ids := make([]string, 0, 205)
		for index := 0; index < 205; index++ {
			ids = append(ids, fmt.Sprintf("account-%03d", index))
		}
		ids = append(ids, "account-000")

		got, err := repository.FindByIDs(context.Background(), "user-1", ids)
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if len(got) != 0 {
			t.Errorf("got %d accounts, want 0", len(got))
		}
		if len(calls) != 3 {
			t.Fatalf("got %d batch calls, want %d", len(calls), 3)
		}
		wantSizes := []int{100, 100, 5}
		for index, call := range calls {
			if call.ConsistentRead == nil || !*call.ConsistentRead {
				t.Errorf("call %d: got consistent read %v, want true", index, call.ConsistentRead)
			}
			if len(call.Keys) != wantSizes[index] {
				t.Errorf("call %d: got %d keys, want %d", index, len(call.Keys), wantSizes[index])
			}
		}
	})

	t.Run("empty ids skips batch get", func(t *testing.T) {
		calls := 0
		client := &fakeDynamoDBClient{
			batchGetItem: func(ctx context.Context, input *dynamodbclient.BatchGetItemInput, output any) error {
				calls++
				return nil
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")

		got, err := repository.FindByIDs(context.Background(), "user-1", []string{})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}
		if len(got) != 0 {
			t.Errorf("got %+v, want empty map", got)
		}
		if calls != 0 {
			t.Errorf("got %d calls, want %d", calls, 0)
		}
	})

	t.Run("batch get error wrapped", func(t *testing.T) {
		boom := errors.New("boom")
		client := &fakeDynamoDBClient{
			batchGetItem: func(ctx context.Context, input *dynamodbclient.BatchGetItemInput, output any) error {
				return boom
			},
		}
		repository := NewDynamoDBAccountRepository(client, "table")

		_, err := repository.FindByIDs(context.Background(), "user-1", []string{"account-1"})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
	})
}
