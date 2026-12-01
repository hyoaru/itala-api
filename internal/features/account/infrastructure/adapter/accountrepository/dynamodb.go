package account

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"

	port "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
	"github.com/hyoaru/itala-api/internal/shared/infrastructure/external/dynamodbclient"
)

type DynamoDBAccountRepository struct {
	client    dynamodbclient.DynamoDBClient
	tableName string
}

func NewDynamoDBAccountRepository(client dynamodbclient.DynamoDBClient, tableName string) *DynamoDBAccountRepository {
	return &DynamoDBAccountRepository{client: client, tableName: tableName}
}

type accountItem struct {
	ID        string  `dynamodbav:"id"`
	Name      string  `dynamodbav:"name"`
	Type      string  `dynamodbav:"type"`
	DeletedAt *string `dynamodbav:"deleted_at"`
	CreatedAt string  `dynamodbav:"created_at"`
	UpdatedAt string  `dynamodbav:"updated_at"`
}

func (i accountItem) toDomain() (entity.Account, error) {
	accountType, err := entity.ParseAccountType(i.Type)
	if err != nil {
		return entity.Account{}, fmt.Errorf("parse type: %w", err)
	}

	createdAt, err := time.Parse(time.RFC3339Nano, i.CreatedAt)
	if err != nil {
		return entity.Account{}, fmt.Errorf("parse created_at: %w", err)
	}

	updatedAt, err := time.Parse(time.RFC3339Nano, i.UpdatedAt)
	if err != nil {
		return entity.Account{}, fmt.Errorf("parse updated_at: %w", err)
	}

	var deletedAt *time.Time
	if i.DeletedAt != nil {
		parsed, err := time.Parse(time.RFC3339Nano, *i.DeletedAt)
		if err != nil {
			return entity.Account{}, fmt.Errorf("parse deleted_at: %w", err)
		}
		deletedAt = &parsed
	}

	return entity.Account{
		ID:        i.ID,
		Name:      i.Name,
		Type:      accountType,
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
		DeletedAt: deletedAt,
	}, nil
}

func (r *DynamoDBAccountRepository) Create(ctx context.Context, userID string, account entity.Account) error {
	nameCondition := "attribute_not_exists(PK)"
	transactItems := []dynamodbclient.TransactWriteItem{
		{
			Put: &dynamodbclient.TransactPut{
				TableName: r.tableName,
				Item: map[string]any{
					"PK":         fmt.Sprintf("USER#%s", userID),
					"SK":         fmt.Sprintf("ACCOUNT#%s", account.ID),
					"id":         account.ID,
					"name":       account.Name,
					"type":       account.Type.String(),
					"created_at": account.CreatedAt.Format(time.RFC3339Nano),
					"updated_at": account.UpdatedAt.Format(time.RFC3339Nano),
				},
				ConditionExpression: aws.String("attribute_not_exists(PK)"),
			},
		},
		{
			Put: &dynamodbclient.TransactPut{
				TableName: r.tableName,
				Item: map[string]any{
					"PK":         fmt.Sprintf("USER#%s", userID),
					"SK":         fmt.Sprintf("ACCOUNT_NAME#%s", entity.NormalizeName(account.Name)),
					"account_id": account.ID,
				},
				ConditionExpression: &nameCondition,
			},
		},
	}

	if err := r.client.TransactWriteItems(ctx, &dynamodbclient.TransactWriteItemsInput{TransactItems: transactItems}); err != nil {
		if errors.Is(err, dynamodbclient.ErrConditionFailed) {
			return port.ErrAccountExists
		}

		return fmt.Errorf("create account: %w", err)
	}

	return nil
}

func (r *DynamoDBAccountRepository) Find(ctx context.Context, userID string, query port.AccountQuery) (port.AccountPage, error) {
	filters := []string{"attribute_not_exists(deleted_at)"}
	expressionValues := map[string]any{
		":pk": fmt.Sprintf("USER#%s", userID),
		":sk": "ACCOUNT#",
	}
	expressionNames := map[string]string{}

	if query.Name != nil {
		filters = append(filters, "#name = :name")
		expressionNames["#name"] = "name"
		expressionValues[":name"] = *query.Name
	}

	var startKey map[string]any
	if query.Cursor != nil {
		decodedCursor, err := base64.RawURLEncoding.DecodeString(*query.Cursor)
		if err != nil {
			return port.AccountPage{}, fmt.Errorf("decode cursor: %w", err)
		}
		if err := json.Unmarshal(decodedCursor, &startKey); err != nil {
			return port.AccountPage{}, fmt.Errorf("unmarshal start key: %w", err)
		}
	}

	queryInput := &dynamodbclient.QueryInput{
		TableName:                 r.tableName,
		Limit:                     aws.Int32(query.Limit),
		ScanIndexForward:          aws.Bool(true),
		KeyConditionExpression:    aws.String("PK = :pk AND begins_with(SK, :sk)"),
		FilterExpression:          aws.String(strings.Join(filters, " AND ")),
		ExpressionAttributeValues: expressionValues,
		ExclusiveStartKey:         startKey,
	}
	if len(expressionNames) > 0 {
		queryInput.ExpressionAttributeNames = expressionNames
	}

	var items []accountItem
	metadata, err := r.client.Query(ctx, queryInput, &items)
	if err != nil {
		return port.AccountPage{}, fmt.Errorf("find accounts: %w", err)
	}

	accounts := make([]entity.Account, 0, len(items))
	for _, item := range items {
		account, err := item.toDomain()
		if err != nil {
			return port.AccountPage{}, err
		}
		accounts = append(accounts, account)
	}

	if metadata.LastEvaluatedKey == nil {
		return port.AccountPage{Accounts: accounts}, nil
	}

	encodedNextCursor, err := json.Marshal(metadata.LastEvaluatedKey)
	if err != nil {
		return port.AccountPage{}, fmt.Errorf("marshal next cursor: %w", err)
	}

	nextCursor := base64.RawURLEncoding.EncodeToString(encodedNextCursor)
	return port.AccountPage{Accounts: accounts, NextCursor: &nextCursor}, nil
}

func (r *DynamoDBAccountRepository) FindOne(ctx context.Context, userID string, id string) (entity.Account, error) {
	item, err := r.getAccount(ctx, userID, id)
	if err != nil {
		return entity.Account{}, err
	}

	account, err := item.toDomain()
	if err != nil {
		return entity.Account{}, err
	}

	if account.DeletedAt != nil {
		return entity.Account{}, port.ErrAccountNotFound
	}

	return account, nil
}

func (r *DynamoDBAccountRepository) Rename(ctx context.Context, userID string, id string, name string, updatedAt time.Time) error {
	current, err := r.getAccount(ctx, userID, id)
	if err != nil {
		return err
	}

	if current.DeletedAt != nil {
		return port.ErrAccountDeleted
	}

	pk := fmt.Sprintf("USER#%s", userID)
	accountKey := map[string]any{"PK": pk, "SK": fmt.Sprintf("ACCOUNT#%s", id)}

	if entity.NormalizeName(current.Name) == entity.NormalizeName(name) {
		condition := "updated_at = :old_updated_at AND attribute_not_exists(deleted_at)"
		expression := "SET #name = :name, updated_at = :updated_at"
		expressionValues := map[string]any{
			":name":           name,
			":updated_at":     updatedAt.Format(time.RFC3339Nano),
			":old_updated_at": current.UpdatedAt,
		}

		if err := r.client.UpdateItem(ctx, &dynamodbclient.UpdateItemInput{
			TableName:                 r.tableName,
			Key:                       accountKey,
			UpdateExpression:          expression,
			ConditionExpression:       &condition,
			ExpressionAttributeNames:  map[string]string{"#name": "name"},
			ExpressionAttributeValues: expressionValues,
		}); err != nil {
			if errors.Is(err, dynamodbclient.ErrConditionFailed) {
				return port.ErrConcurrentModification
			}

			return fmt.Errorf("rename account: %w", err)
		}

		return nil
	}

	updateCondition := "updated_at = :old_updated_at AND attribute_not_exists(deleted_at)"
	deleteCondition := "account_id = :account_id"
	putCondition := "attribute_not_exists(PK)"
	transactItems := []dynamodbclient.TransactWriteItem{
		{
			Update: &dynamodbclient.TransactUpdate{
				TableName:                r.tableName,
				Key:                      accountKey,
				UpdateExpression:         "SET #name = :name, updated_at = :updated_at",
				ConditionExpression:      &updateCondition,
				ExpressionAttributeNames: map[string]string{"#name": "name"},
				ExpressionAttributeValues: map[string]any{
					":name":           name,
					":updated_at":     updatedAt.Format(time.RFC3339Nano),
					":old_updated_at": current.UpdatedAt,
				},
			},
		},
		{
			Delete: &dynamodbclient.TransactDelete{
				TableName: r.tableName,
				Key: map[string]any{
					"PK": pk,
					"SK": fmt.Sprintf("ACCOUNT_NAME#%s", entity.NormalizeName(current.Name)),
				},
				ConditionExpression:       &deleteCondition,
				ExpressionAttributeValues: map[string]any{":account_id": id},
			},
		},
		{
			Put: &dynamodbclient.TransactPut{
				TableName: r.tableName,
				Item: map[string]any{
					"PK":         pk,
					"SK":         fmt.Sprintf("ACCOUNT_NAME#%s", entity.NormalizeName(name)),
					"account_id": id,
				},
				ConditionExpression: &putCondition,
			},
		},
	}

	if err := r.client.TransactWriteItems(ctx, &dynamodbclient.TransactWriteItemsInput{TransactItems: transactItems}); err != nil {
		if errors.Is(err, dynamodbclient.ErrConditionFailed) {
			return port.ErrAccountExists
		}

		return fmt.Errorf("rename account: %w", err)
	}

	return nil
}

func (r *DynamoDBAccountRepository) Delete(ctx context.Context, userID string, id string, deletedAt time.Time) error {
	current, err := r.getAccount(ctx, userID, id)
	if err != nil {
		return err
	}

	if current.DeletedAt != nil {
		return port.ErrAccountDeleted
	}

	pk := fmt.Sprintf("USER#%s", userID)
	now := deletedAt.Format(time.RFC3339Nano)
	lockCondition := "account_id = :account_id"
	transactItems := []dynamodbclient.TransactWriteItem{
		{
			Update: &dynamodbclient.TransactUpdate{
				TableName: r.tableName,
				Key: map[string]any{
					"PK": pk,
					"SK": fmt.Sprintf("ACCOUNT#%s", id),
				},
				UpdateExpression:    "SET deleted_at = :deleted_at, updated_at = :updated_at",
				ConditionExpression: aws.String("attribute_exists(PK) AND attribute_not_exists(deleted_at)"),
				ExpressionAttributeValues: map[string]any{
					":deleted_at": now,
					":updated_at": now,
				},
			},
		},
		{
			Delete: &dynamodbclient.TransactDelete{
				TableName: r.tableName,
				Key: map[string]any{
					"PK": pk,
					"SK": fmt.Sprintf("ACCOUNT_NAME#%s", entity.NormalizeName(current.Name)),
				},
				ConditionExpression:       &lockCondition,
				ExpressionAttributeValues: map[string]any{":account_id": id},
			},
		},
	}

	if err := r.client.TransactWriteItems(ctx, &dynamodbclient.TransactWriteItemsInput{TransactItems: transactItems}); err != nil {
		if errors.Is(err, dynamodbclient.ErrConditionFailed) {
			return port.ErrAccountDeleted
		}

		return fmt.Errorf("delete account: %w", err)
	}

	return nil
}

func (r *DynamoDBAccountRepository) getAccount(ctx context.Context, userID string, id string) (accountItem, error) {
	key := map[string]any{
		"PK": fmt.Sprintf("USER#%s", userID),
		"SK": fmt.Sprintf("ACCOUNT#%s", id),
	}

	var item accountItem
	if err := r.client.GetItem(ctx, &dynamodbclient.GetItemInput{TableName: r.tableName, Key: key}, &item); err != nil {
		if errors.Is(err, dynamodbclient.ErrItemNotFound) {
			return accountItem{}, port.ErrAccountNotFound
		}

		return accountItem{}, fmt.Errorf("find account: %w", err)
	}

	return item, nil
}
