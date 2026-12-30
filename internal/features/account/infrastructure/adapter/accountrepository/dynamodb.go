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

type findAccountItem struct {
	ID        string  `dynamodbav:"id"`
	Name      string  `dynamodbav:"name"`
	Type      string  `dynamodbav:"type"`
	Icon      string  `dynamodbav:"icon"`
	DeletedAt *string `dynamodbav:"deleted_at"`
	CreatedAt string  `dynamodbav:"created_at"`
	UpdatedAt string  `dynamodbav:"updated_at"`
}

func (i findAccountItem) toDomain() (entity.Account, error) {
	accountType, err := entity.ParseAccountType(i.Type)
	if err != nil {
		return entity.Account{}, fmt.Errorf("parse type: %w", err)
	}

	icon, err := entity.ParseAccountIcon(i.Icon)
	if err != nil {
		return entity.Account{}, fmt.Errorf("parse icon: %w", err)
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
		Icon:      icon,
		DeletedAt: deletedAt,
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}, nil
}

func (r *DynamoDBAccountRepository) Create(ctx context.Context, userID string, account entity.Account) error {
	pk := fmt.Sprintf("USER#%s", userID)
	accountItem := map[string]any{
		"PK":         pk,
		"SK":         fmt.Sprintf("ACCOUNT#%s", account.ID),
		"id":         account.ID,
		"name":       account.Name,
		"type":       string(account.Type),
		"created_at": account.CreatedAt.Format(time.RFC3339Nano),
		"updated_at": account.UpdatedAt.Format(time.RFC3339Nano),
	}
	if account.Icon != "" {
		accountItem["icon"] = string(account.Icon)
	}

	transactItems := []dynamodbclient.TransactWriteItem{
		{
			Put: &dynamodbclient.TransactPut{
				TableName:           r.tableName,
				Item:                accountItem,
				ConditionExpression: aws.String("attribute_not_exists(PK)"),
			},
		},
		{
			Put: &dynamodbclient.TransactPut{
				TableName: r.tableName,
				Item: map[string]any{
					"PK":         pk,
					"SK":         fmt.Sprintf("ACCOUNT_NAME#%s", entity.NormalizeName(account.Name)),
					"account_id": account.ID,
				},
				ConditionExpression: aws.String("attribute_not_exists(PK)"),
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
	queryInput := &dynamodbclient.QueryInput{
		TableName:              r.tableName,
		ConsistentRead:         aws.Bool(true),
		ScanIndexForward:       aws.Bool(true),
		KeyConditionExpression: aws.String("PK = :pk AND begins_with(SK, :sk)"),
		FilterExpression:       aws.String("attribute_not_exists(deleted_at)"),
		ExpressionAttributeValues: map[string]any{
			":pk": fmt.Sprintf("USER#%s", userID),
			":sk": "ACCOUNT#",
		},
	}

	if query.Limit > 0 {
		queryInput.Limit = aws.Int32(query.Limit)
	}

	if query.Cursor != nil {
		decodedCursor, err := base64.RawURLEncoding.DecodeString(*query.Cursor)
		if err != nil {
			return port.AccountPage{}, fmt.Errorf("decode cursor: %w", err)
		}

		var startKey map[string]any
		if err := json.Unmarshal(decodedCursor, &startKey); err != nil {
			return port.AccountPage{}, fmt.Errorf("unmarshal start key: %w", err)
		}

		queryInput.ExclusiveStartKey = startKey
	}

	var queryItems []findAccountItem
	metadata, err := r.client.Query(ctx, queryInput, &queryItems)
	if err != nil {
		return port.AccountPage{}, fmt.Errorf("find accounts: %w", err)
	}

	accounts := make([]entity.Account, 0, len(queryItems))
	for _, item := range queryItems {
		if item.DeletedAt != nil {
			continue
		}

		account, err := item.toDomain()
		if err != nil {
			return port.AccountPage{}, fmt.Errorf("parse account: %w", err)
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

func (r *DynamoDBAccountRepository) findItem(ctx context.Context, userID string, id string) (findAccountItem, error) {
	key := map[string]any{
		"PK": fmt.Sprintf("USER#%s", userID),
		"SK": fmt.Sprintf("ACCOUNT#%s", id),
	}

	var item findAccountItem
	err := r.client.GetItem(ctx, &dynamodbclient.GetItemInput{
		TableName:      r.tableName,
		Key:            key,
		ConsistentRead: aws.Bool(true),
	}, &item)
	if err != nil {
		if errors.Is(err, dynamodbclient.ErrItemNotFound) {
			return findAccountItem{}, port.ErrAccountNotFound
		}

		return findAccountItem{}, fmt.Errorf("find account: %w", err)
	}

	return item, nil
}

func (r *DynamoDBAccountRepository) FindOne(ctx context.Context, userID string, id string) (entity.Account, error) {
	item, err := r.findItem(ctx, userID, id)
	if err != nil {
		return entity.Account{}, err
	}

	if item.DeletedAt != nil {
		return entity.Account{}, port.ErrAccountNotFound
	}

	account, err := item.toDomain()
	if err != nil {
		return entity.Account{}, fmt.Errorf("parse account: %w", err)
	}

	return account, nil
}

func (r *DynamoDBAccountRepository) FindByIDs(ctx context.Context, userID string, ids []string) (map[string]entity.Account, error) {
	accounts := make(map[string]entity.Account, len(ids))
	seen := make(map[string]struct{}, len(ids))
	keys := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		keys = append(keys, map[string]any{
			"PK": fmt.Sprintf("USER#%s", userID),
			"SK": fmt.Sprintf("ACCOUNT#%s", id),
		})
	}

	for start := 0; start < len(keys); start += 100 {
		end := min(start+100, len(keys))
		var items []findAccountItem
		err := r.client.BatchGetItem(ctx, &dynamodbclient.BatchGetItemInput{
			TableName:      r.tableName,
			Keys:           keys[start:end],
			ConsistentRead: aws.Bool(true),
		}, &items)
		if err != nil {
			return nil, fmt.Errorf("find accounts by ids: %w", err)
		}

		for _, item := range items {
			account, err := item.toDomain()
			if err != nil {
				return nil, fmt.Errorf("parse account: %w", err)
			}
			accounts[account.ID] = account
		}
	}

	return accounts, nil
}

func (r *DynamoDBAccountRepository) Update(ctx context.Context, userID string, account entity.Account) error {
	current, err := r.FindOne(ctx, userID, account.ID)
	if err != nil {
		return err
	}

	pk := fmt.Sprintf("USER#%s", userID)
	updatedAt := account.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}

	setClauses := []string{"updated_at = :updated_at"}
	removeClauses := []string{}
	expressionNames := map[string]string{}
	expressionValues := map[string]any{
		":updated_at":     updatedAt.Format(time.RFC3339Nano),
		":old_updated_at": current.UpdatedAt.Format(time.RFC3339Nano),
	}

	if account.Name != current.Name {
		setClauses = append(setClauses, "#name = :name")
		expressionNames["#name"] = "name"
		expressionValues[":name"] = account.Name
	}

	if account.Icon != current.Icon {
		expressionNames["#icon"] = "icon"
		if account.Icon == "" {
			removeClauses = append(removeClauses, "#icon")
		} else {
			setClauses = append(setClauses, "#icon = :icon")
			expressionValues[":icon"] = string(account.Icon)
		}
	}

	updateExpression := "SET " + strings.Join(setClauses, ", ")
	if len(removeClauses) > 0 {
		updateExpression += " REMOVE " + strings.Join(removeClauses, ", ")
	}

	conditionExpression := "attribute_exists(PK) AND attribute_not_exists(deleted_at) AND updated_at = :old_updated_at"

	transactItems := []dynamodbclient.TransactWriteItem{
		{
			Update: &dynamodbclient.TransactUpdate{
				TableName:                 r.tableName,
				Key:                       map[string]any{"PK": pk, "SK": fmt.Sprintf("ACCOUNT#%s", account.ID)},
				UpdateExpression:          updateExpression,
				ConditionExpression:       aws.String(conditionExpression),
				ExpressionAttributeNames:  expressionNames,
				ExpressionAttributeValues: expressionValues,
			},
		},
	}

	lockMoved := entity.NormalizeName(current.Name) != entity.NormalizeName(account.Name)
	if lockMoved {
		transactItems = append(transactItems,
			dynamodbclient.TransactWriteItem{
				Delete: &dynamodbclient.TransactDelete{
					TableName:           r.tableName,
					Key:                 map[string]any{"PK": pk, "SK": fmt.Sprintf("ACCOUNT_NAME#%s", entity.NormalizeName(current.Name))},
					ConditionExpression: aws.String("account_id = :account_id"),
					ExpressionAttributeValues: map[string]any{
						":account_id": account.ID,
					},
				},
			},
			dynamodbclient.TransactWriteItem{
				Put: &dynamodbclient.TransactPut{
					TableName: r.tableName,
					Item: map[string]any{
						"PK":         pk,
						"SK":         fmt.Sprintf("ACCOUNT_NAME#%s", entity.NormalizeName(account.Name)),
						"account_id": account.ID,
					},
					ConditionExpression: aws.String("attribute_not_exists(PK)"),
				},
			},
		)
	}

	if err := r.client.TransactWriteItems(ctx, &dynamodbclient.TransactWriteItemsInput{TransactItems: transactItems}); err != nil {
		if errors.Is(err, dynamodbclient.ErrConditionFailed) {
			if lockMoved {
				return port.ErrAccountExists
			}
			return port.ErrConcurrentModification
		}

		return fmt.Errorf("update account: %w", err)
	}

	return nil
}

func (r *DynamoDBAccountRepository) Delete(ctx context.Context, userID string, id string) error {
	item, err := r.findItem(ctx, userID, id)
	if err != nil {
		return err
	}

	if item.DeletedAt != nil {
		return port.ErrAccountDeleted
	}

	accountID := item.ID
	if accountID == "" {
		accountID = id
	}

	pk := fmt.Sprintf("USER#%s", userID)
	now := time.Now().UTC().Format(time.RFC3339Nano)

	transactItems := []dynamodbclient.TransactWriteItem{
		{
			Update: &dynamodbclient.TransactUpdate{
				TableName:           r.tableName,
				Key:                 map[string]any{"PK": pk, "SK": fmt.Sprintf("ACCOUNT#%s", id)},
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
				TableName:           r.tableName,
				Key:                 map[string]any{"PK": pk, "SK": fmt.Sprintf("ACCOUNT_NAME#%s", entity.NormalizeName(item.Name))},
				ConditionExpression: aws.String("account_id = :account_id"),
				ExpressionAttributeValues: map[string]any{
					":account_id": accountID,
				},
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
