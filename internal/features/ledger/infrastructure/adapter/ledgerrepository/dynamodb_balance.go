package ledger

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"

	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
	"github.com/hyoaru/itala-api/internal/shared/domain/valueobject"
	"github.com/hyoaru/itala-api/internal/shared/infrastructure/external/dynamodbclient"
)

type DynamoDBBalanceRepository struct {
	client    dynamodbclient.DynamoDBClient
	tableName string
}

func NewDynamoDBBalanceRepository(client dynamodbclient.DynamoDBClient, tableName string) *DynamoDBBalanceRepository {
	return &DynamoDBBalanceRepository{client: client, tableName: tableName}
}

type balanceItem struct {
	AccountID string                `dynamodbav:"account_id"`
	Balance   attributevalue.Number `dynamodbav:"balance"`
	UpdatedAt string                `dynamodbav:"updated_at"`
}

func (i balanceItem) toDomain() (entity.Balance, error) {
	balanceAmount, err := valueobject.NewDecimal(i.Balance.String())
	if err != nil {
		return entity.Balance{}, fmt.Errorf("parse balance: %w", err)
	}
	updatedAt, err := time.Parse(time.RFC3339Nano, i.UpdatedAt)
	if err != nil {
		return entity.Balance{}, fmt.Errorf("parse balance updated_at: %w", err)
	}

	return entity.Balance{
		AccountID: i.AccountID,
		Balance:   balanceAmount,
		UpdatedAt: updatedAt,
	}, nil
}

func (r *DynamoDBBalanceRepository) FindOne(ctx context.Context, userID string, accountID string) (entity.Balance, error) {
	var item balanceItem
	err := r.client.GetItem(ctx, &dynamodbclient.GetItemInput{
		TableName: r.tableName,
		Key: map[string]any{
			"PK": fmt.Sprintf("USER#%s", userID),
			"SK": fmt.Sprintf("BALANCE#%s", accountID),
		},
		ConsistentRead: aws.Bool(true),
	}, &item)
	if err != nil {
		if errors.Is(err, dynamodbclient.ErrItemNotFound) {
			return entity.Balance{}, port.ErrBalanceNotFound
		}
		return entity.Balance{}, fmt.Errorf("find balance: %w", err)
	}

	balance, err := item.toDomain()
	if err != nil {
		return entity.Balance{}, err
	}

	return balance, nil
}

func (r *DynamoDBBalanceRepository) FindMany(
	ctx context.Context,
	userID string,
	accountIDs []string,
) (map[string]entity.Balance, error) {
	zero, err := valueobject.NewDecimal("0")
	if err != nil {
		return nil, fmt.Errorf("create zero balance: %w", err)
	}

	balances := make(map[string]entity.Balance, len(accountIDs))
	seen := make(map[string]struct{}, len(accountIDs))
	keys := make([]map[string]any, 0, len(accountIDs))
	for _, accountID := range accountIDs {
		balances[accountID] = entity.Balance{AccountID: accountID, Balance: zero}
		if _, exists := seen[accountID]; exists {
			continue
		}
		seen[accountID] = struct{}{}
		keys = append(keys, map[string]any{
			"PK": fmt.Sprintf("USER#%s", userID),
			"SK": fmt.Sprintf("BALANCE#%s", accountID),
		})
	}

	if len(keys) == 0 {
		return balances, nil
	}

	var items []balanceItem
	err = r.client.BatchGetItem(ctx, &dynamodbclient.BatchGetItemInput{
		TableName:      r.tableName,
		Keys:           keys,
		ConsistentRead: aws.Bool(true),
	}, &items)
	if err != nil {
		return nil, fmt.Errorf("find balances: %w", err)
	}

	for _, item := range items {
		balance, err := item.toDomain()
		if err != nil {
			return nil, err
		}
		balances[item.AccountID] = balance
	}

	return balances, nil
}
