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

	balanceAmount, err := valueobject.NewDecimal(item.Balance.String())
	if err != nil {
		return entity.Balance{}, fmt.Errorf("parse balance: %w", err)
	}
	updatedAt, err := time.Parse(time.RFC3339Nano, item.UpdatedAt)
	if err != nil {
		return entity.Balance{}, fmt.Errorf("parse balance updated_at: %w", err)
	}

	return entity.Balance{
		AccountID: item.AccountID,
		Balance:   balanceAmount,
		UpdatedAt: updatedAt,
	}, nil
}
