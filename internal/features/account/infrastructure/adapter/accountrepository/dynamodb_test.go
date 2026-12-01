package account

import (
	"context"
	"errors"
	"testing"
	"time"

	port "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
	"github.com/hyoaru/itala-api/internal/shared/infrastructure/external/dynamodbclient"
)

type fakeDynamoDBClient struct {
	dynamodbclient.DynamoDBClient
	transactWriteItems func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error
	getItem            func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error
}

func (f *fakeDynamoDBClient) TransactWriteItems(
	ctx context.Context,
	input *dynamodbclient.TransactWriteItemsInput,
) error {
	return f.transactWriteItems(ctx, input)
}

func (f *fakeDynamoDBClient) GetItem(
	ctx context.Context,
	input *dynamodbclient.GetItemInput,
	output any,
) error {
	return f.getItem(ctx, input, output)
}

func TestDynamoDBAccountRepository_Create(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	account := entity.Account{
		ID:        "account-1",
		Name:      "Cash",
		Type:      entity.AccountTypeAsset,
		CreatedAt: now,
		UpdatedAt: now,
	}

	t.Run("writes account and normalized name lock", func(t *testing.T) {
		var captured *dynamodbclient.TransactWriteItemsInput

		repository := NewDynamoDBAccountRepository(&fakeDynamoDBClient{
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				captured = input
				return nil
			},
		}, "table")

		if err := repository.Create(context.Background(), "user-1", account); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(captured.TransactItems) != 2 {
			t.Fatalf("got %d items, want 2", len(captured.TransactItems))
		}

		accountPut := captured.TransactItems[0].Put
		if accountPut == nil {
			t.Fatal("got nil account put")
		}

		wantAccountItem := map[string]any{
			"PK":         "USER#user-1",
			"SK":         "ACCOUNT#account-1",
			"id":         "account-1",
			"name":       "Cash",
			"type":       "asset",
			"created_at": now.Format(time.RFC3339Nano),
			"updated_at": now.Format(time.RFC3339Nano),
		}

		for key, want := range wantAccountItem {
			if got := accountPut.Item[key]; got != want {
				t.Errorf("account item %q: got %v, want %v", key, got, want)
			}
		}

		if _, ok := accountPut.Item["balance"]; ok {
			t.Error("got balance attribute, want none")
		}

		namePut := captured.TransactItems[1].Put
		if namePut == nil {
			t.Fatal("got nil name put")
		}

		if got := namePut.Item["SK"]; got != "ACCOUNT_NAME#cash" {
			t.Errorf("got %v, want %v", got, "ACCOUNT_NAME#cash")
		}

		if got := namePut.Item["account_id"]; got != "account-1" {
			t.Errorf("got %v, want %v", got, "account-1")
		}

		if namePut.ConditionExpression == nil || *namePut.ConditionExpression != "attribute_not_exists(PK)" {
			t.Errorf("got %v, want attribute_not_exists(PK)", namePut.ConditionExpression)
		}
	})

	t.Run("maps condition failure to duplicate", func(t *testing.T) {
		repository := NewDynamoDBAccountRepository(&fakeDynamoDBClient{
			transactWriteItems: func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
				return dynamodbclient.ErrConditionFailed
			},
		}, "table")

		err := repository.Create(context.Background(), "user-1", account)
		if !errors.Is(err, port.ErrAccountExists) {
			t.Errorf("got %v, want %v", err, port.ErrAccountExists)
		}
	})
}

func TestDynamoDBAccountRepository_Delete(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	deletedAt := now.Add(time.Hour)

	client := &fakeDynamoDBClient{
		getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
			*output.(*accountItem) = accountItem{
				ID:        "account-1",
				Name:      "Cash",
				Type:      "asset",
				CreatedAt: now.Format(time.RFC3339Nano),
				UpdatedAt: now.Format(time.RFC3339Nano),
			}
			return nil
		},
	}

	var captured *dynamodbclient.TransactWriteItemsInput
	client.transactWriteItems = func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
		captured = input
		return nil
	}

	repository := NewDynamoDBAccountRepository(client, "table")
	if err := repository.Delete(context.Background(), "user-1", "account-1", deletedAt); err != nil {
		t.Fatalf("got %v, want %v", err, nil)
	}

	if len(captured.TransactItems) != 2 {
		t.Fatalf("got %d items, want 2", len(captured.TransactItems))
	}

	update := captured.TransactItems[0].Update
	if update == nil {
		t.Fatal("got nil account update")
	}

	if got := update.ExpressionAttributeValues[":deleted_at"]; got != deletedAt.Format(time.RFC3339Nano) {
		t.Errorf("got %v, want %v", got, deletedAt.Format(time.RFC3339Nano))
	}

	if update.ConditionExpression == nil || *update.ConditionExpression != "attribute_exists(PK) AND attribute_not_exists(deleted_at)" {
		t.Errorf("got %v, want existence and not-deleted condition", update.ConditionExpression)
	}

	deleteItem := captured.TransactItems[1].Delete
	if deleteItem == nil {
		t.Fatal("got nil name lock delete")
	}

	if got := deleteItem.Key["SK"]; got != "ACCOUNT_NAME#cash" {
		t.Errorf("got %v, want %v", got, "ACCOUNT_NAME#cash")
	}

	if deleteItem.ConditionExpression == nil || *deleteItem.ConditionExpression != "account_id = :account_id" {
		t.Errorf("got %v, want account_id guard", deleteItem.ConditionExpression)
	}

	if got := deleteItem.ExpressionAttributeValues[":account_id"]; got != "account-1" {
		t.Errorf("got %v, want %v", got, "account-1")
	}
}

func TestDynamoDBAccountRepository_FindOne(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	t.Run("hides deleted account", func(t *testing.T) {
		deletedAt := now.Format(time.RFC3339Nano)
		repository := NewDynamoDBAccountRepository(&fakeDynamoDBClient{
			getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
				*output.(*accountItem) = accountItem{
					ID:        "account-1",
					Name:      "Cash",
					Type:      "asset",
					CreatedAt: now.Format(time.RFC3339Nano),
					UpdatedAt: now.Format(time.RFC3339Nano),
					DeletedAt: &deletedAt,
				}
				return nil
			},
		}, "table")

		_, err := repository.FindOne(context.Background(), "user-1", "account-1")
		if !errors.Is(err, port.ErrAccountNotFound) {
			t.Errorf("got %v, want %v", err, port.ErrAccountNotFound)
		}
	})
}

func TestDynamoDBAccountRepository_Rename(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	renamedAt := now.Add(time.Hour)

	client := &fakeDynamoDBClient{
		getItem: func(ctx context.Context, input *dynamodbclient.GetItemInput, output any) error {
			*output.(*accountItem) = accountItem{
				ID:        "account-1",
				Name:      "Cash",
				Type:      "asset",
				CreatedAt: now.Format(time.RFC3339Nano),
				UpdatedAt: now.Format(time.RFC3339Nano),
			}
			return nil
		},
	}

	var captured *dynamodbclient.TransactWriteItemsInput
	client.transactWriteItems = func(ctx context.Context, input *dynamodbclient.TransactWriteItemsInput) error {
		captured = input
		return nil
	}

	repository := NewDynamoDBAccountRepository(client, "table")
	if err := repository.Rename(context.Background(), "user-1", "account-1", "Savings", renamedAt); err != nil {
		t.Fatalf("got %v, want %v", err, nil)
	}

	if len(captured.TransactItems) != 3 {
		t.Fatalf("got %d items, want 3", len(captured.TransactItems))
	}

	update := captured.TransactItems[0].Update
	if update == nil {
		t.Fatal("got nil account update")
	}

	if got := update.ExpressionAttributeValues[":name"]; got != "Savings" {
		t.Errorf("got %v, want %v", got, "Savings")
	}

	if update.ConditionExpression == nil || *update.ConditionExpression != "updated_at = :old_updated_at AND attribute_not_exists(deleted_at)" {
		t.Errorf("got %v, want timestamp and not-deleted condition", update.ConditionExpression)
	}

	deleteItem := captured.TransactItems[1].Delete
	if deleteItem == nil {
		t.Fatal("got nil old lock delete")
	}

	if got := deleteItem.Key["SK"]; got != "ACCOUNT_NAME#cash" {
		t.Errorf("got %v, want %v", got, "ACCOUNT_NAME#cash")
	}

	if got := deleteItem.ExpressionAttributeValues[":account_id"]; got != "account-1" {
		t.Errorf("got %v, want %v", got, "account-1")
	}

	put := captured.TransactItems[2].Put
	if put == nil {
		t.Fatal("got nil new lock put")
	}

	if got := put.Item["SK"]; got != "ACCOUNT_NAME#savings" {
		t.Errorf("got %v, want %v", got, "ACCOUNT_NAME#savings")
	}
}
