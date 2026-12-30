package ledger

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"

	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
	"github.com/hyoaru/itala-api/internal/shared/infrastructure/external/dynamodbclient"
)

type DynamoDBUnitOfWork struct {
	client    dynamodbclient.DynamoDBClient
	tableName string
}

func NewDynamoDBUnitOfWork(client dynamodbclient.DynamoDBClient, tableName string) *DynamoDBUnitOfWork {
	return &DynamoDBUnitOfWork{client: client, tableName: tableName}
}

func (u *DynamoDBUnitOfWork) Commit(ctx context.Context, plan port.LedgerPlan) error {
	if plan.Reversal != nil {
		return u.commitReversal(ctx, plan)
	}
	return u.commitCreate(ctx, plan)
}

func (u *DynamoDBUnitOfWork) commitCreate(ctx context.Context, plan port.LedgerPlan) error {
	userPK := fmt.Sprintf("USER#%s", plan.UserID)
	occurredAt := entity.FormatOccurredAt(plan.Transaction.OccurredAt)
	createdAt := plan.Transaction.CreatedAt.UTC().Format(time.RFC3339Nano)

	headerItem := map[string]any{
		"PK":          userPK,
		"SK":          fmt.Sprintf("TRANSACTION#%s#%s", occurredAt, plan.Transaction.ID),
		"id":          plan.Transaction.ID,
		"description": plan.Transaction.Description,
		"occurred_at": occurredAt,
		"created_at":  createdAt,
	}
	if plan.Transaction.ReversedAt != nil {
		headerItem["reversed_at"] = plan.Transaction.ReversedAt.UTC().Format(time.RFC3339Nano)
	}
	if plan.Transaction.ReversedByTransactionID != "" {
		headerItem["reversed_by_transaction_id"] = plan.Transaction.ReversedByTransactionID
	}

	items := make([]dynamodbclient.TransactWriteItem, 0, len(plan.Postings)*2+len(plan.BalanceDeltas)+4)
	items = append(items, dynamodbclient.TransactWriteItem{
		Put: &dynamodbclient.TransactPut{
			TableName:           u.tableName,
			Item:                headerItem,
			ConditionExpression: aws.String("attribute_not_exists(PK)"),
		},
	})

	for _, posting := range plan.Postings {
		items = append(items, dynamodbclient.TransactWriteItem{
			Put: &dynamodbclient.TransactPut{
				TableName: u.tableName,
				Item: map[string]any{
					"PK":             userPK,
					"SK":             fmt.Sprintf("TRANSACTION#%s#%s#POSTING#%s", occurredAt, plan.Transaction.ID, posting.ID),
					"id":             posting.ID,
					"transaction_id": posting.TransactionID,
					"account_id":     posting.AccountID,
					"amount":         dynamodbclient.Decimal(posting.Amount),
				},
			},
		})
	}

	summaryOccurredAt := entity.FormatOccurredAt(plan.Summary.OccurredAt)
	items = append(items, dynamodbclient.TransactWriteItem{
		Put: &dynamodbclient.TransactPut{
			TableName: u.tableName,
			Item: map[string]any{
				"PK":                    userPK,
				"SK":                    fmt.Sprintf("TRANSACTION_SUMMARY#%s#%s", summaryOccurredAt, plan.Summary.ID),
				"id":                    plan.Summary.ID,
				"transaction_id":        plan.Summary.TransactionID,
				"description":           plan.Summary.Description,
				"occurred_at":           summaryOccurredAt,
				"display_amount":        dynamodbclient.Decimal(plan.Summary.DisplayAmount),
				"display_account_id":    plan.Summary.DisplayAccountID,
				"display_kind":          string(plan.Summary.DisplayKind),
				"display_account_count": plan.Summary.DisplayAccountCount,
			},
		},
	})

	for _, entry := range plan.StatementEntries {
		entryOccurredAt := entity.FormatOccurredAt(entry.TransactionOccurredAt)
		items = append(items, dynamodbclient.TransactWriteItem{
			Put: &dynamodbclient.TransactPut{
				TableName: u.tableName,
				Item: map[string]any{
					"PK":                      userPK,
					"SK":                      fmt.Sprintf("ACCOUNT_STATEMENT_ENTRY#%s#%s#%s", entry.AccountID, entryOccurredAt, entry.ID),
					"id":                      entry.ID,
					"transaction_id":          entry.TransactionID,
					"account_id":              entry.AccountID,
					"amount":                  dynamodbclient.Decimal(entry.Amount),
					"description":             entry.Description,
					"transaction_occurred_at": entryOccurredAt,
				},
			},
		})
	}

	for _, delta := range plan.BalanceDeltas {
		items = append(items, dynamodbclient.TransactWriteItem{
			Update: &dynamodbclient.TransactUpdate{
				TableName:        u.tableName,
				Key:              map[string]any{"PK": userPK, "SK": fmt.Sprintf("BALANCE#%s", delta.AccountID)},
				UpdateExpression: "SET account_id = if_not_exists(account_id, :account_id), updated_at = if_not_exists(updated_at, :updated_at) ADD #balance :delta",
				ExpressionAttributeNames: map[string]string{
					"#balance": "balance",
				},
				ExpressionAttributeValues: map[string]any{
					":account_id": delta.AccountID,
					":updated_at": createdAt,
					":delta":      dynamodbclient.Decimal(delta.Amount),
				},
			},
		})
	}

	items = append(items, dynamodbclient.TransactWriteItem{
		Put: &dynamodbclient.TransactPut{
			TableName: u.tableName,
			Item: map[string]any{
				"PK":             fmt.Sprintf("IDEMPOTENCY#%s", plan.Idempotency.KeyHash),
				"SK":             "#RESULT",
				"request_hash":   plan.Idempotency.RequestHash,
				"transaction_id": plan.Idempotency.TransactionID,
				"created_at":     plan.Idempotency.CreatedAt.UTC().Format(time.RFC3339Nano),
			},
			ConditionExpression: aws.String("attribute_not_exists(PK)"),
		},
	})

	return u.commitItems(ctx, items)
}

func (u *DynamoDBUnitOfWork) commitReversal(ctx context.Context, plan port.LedgerPlan) error {
	userPK := fmt.Sprintf("USER#%s", plan.UserID)
	occurredAt := entity.FormatOccurredAt(plan.Transaction.OccurredAt)
	createdAt := plan.Transaction.CreatedAt.UTC().Format(time.RFC3339Nano)
	originalOccurredAt := entity.FormatOccurredAt(plan.Reversal.OriginalOccurredAt)

	items := make([]dynamodbclient.TransactWriteItem, 0, len(plan.Postings)+len(plan.BalanceDeltas)+len(plan.Reversal.OriginalPostings)+4)
	items = append(items, dynamodbclient.TransactWriteItem{
		Put: &dynamodbclient.TransactPut{
			TableName: u.tableName,
			Item: map[string]any{
				"PK":                      userPK,
				"SK":                      fmt.Sprintf("TRANSACTION#%s#%s", occurredAt, plan.Transaction.ID),
				"id":                      plan.Transaction.ID,
				"description":             plan.Transaction.Description,
				"occurred_at":             occurredAt,
				"created_at":              createdAt,
				"reverses_transaction_id": plan.Reversal.OriginalID,
				"reverses_occurred_at":    originalOccurredAt,
			},
			ConditionExpression: aws.String("attribute_not_exists(PK)"),
		},
	})

	for _, posting := range plan.Postings {
		items = append(items, dynamodbclient.TransactWriteItem{
			Put: &dynamodbclient.TransactPut{
				TableName: u.tableName,
				Item: map[string]any{
					"PK":             userPK,
					"SK":             fmt.Sprintf("TRANSACTION#%s#%s#POSTING#%s", occurredAt, plan.Transaction.ID, posting.ID),
					"id":             posting.ID,
					"transaction_id": posting.TransactionID,
					"account_id":     posting.AccountID,
					"amount":         dynamodbclient.Decimal(posting.Amount),
				},
			},
		})
	}

	for _, delta := range plan.BalanceDeltas {
		items = append(items, dynamodbclient.TransactWriteItem{
			Update: &dynamodbclient.TransactUpdate{
				TableName:        u.tableName,
				Key:              map[string]any{"PK": userPK, "SK": fmt.Sprintf("BALANCE#%s", delta.AccountID)},
				UpdateExpression: "SET account_id = if_not_exists(account_id, :account_id), updated_at = if_not_exists(updated_at, :updated_at) ADD #balance :delta",
				ExpressionAttributeNames: map[string]string{
					"#balance": "balance",
				},
				ExpressionAttributeValues: map[string]any{
					":account_id": delta.AccountID,
					":updated_at": createdAt,
					":delta":      dynamodbclient.Decimal(delta.Amount),
				},
			},
		})
	}

	items = append(items, dynamodbclient.TransactWriteItem{
		Update: &dynamodbclient.TransactUpdate{
			TableName:        u.tableName,
			Key:              map[string]any{"PK": userPK, "SK": fmt.Sprintf("TRANSACTION#%s#%s", originalOccurredAt, plan.Reversal.OriginalID)},
			UpdateExpression: "SET reversed_at = :reversed_at, reversed_by_transaction_id = :reversed_by_transaction_id, reversed_by_occurred_at = :reversed_by_occurred_at",
			ExpressionAttributeValues: map[string]any{
				":reversed_at":                plan.Reversal.ReversedAt.UTC().Format(time.RFC3339Nano),
				":reversed_by_transaction_id": plan.Transaction.ID,
				":reversed_by_occurred_at":    occurredAt,
			},
			ConditionExpression: aws.String("attribute_not_exists(reversed_at)"),
		},
	})

	items = append(items, dynamodbclient.TransactWriteItem{
		Delete: &dynamodbclient.TransactDelete{
			TableName: u.tableName,
			Key: map[string]any{
				"PK": userPK,
				"SK": fmt.Sprintf("TRANSACTION_SUMMARY#%s#%s", originalOccurredAt, plan.Reversal.OriginalID),
			},
		},
	})

	for _, posting := range plan.Reversal.OriginalPostings {
		items = append(items, dynamodbclient.TransactWriteItem{
			Delete: &dynamodbclient.TransactDelete{
				TableName: u.tableName,
				Key: map[string]any{
					"PK": userPK,
					"SK": fmt.Sprintf("ACCOUNT_STATEMENT_ENTRY#%s#%s#%s", posting.AccountID, originalOccurredAt, posting.ID),
				},
			},
		})
	}

	reversedEntry := plan.Reversal.ReversedEntry
	items = append(items, dynamodbclient.TransactWriteItem{
		Put: &dynamodbclient.TransactPut{
			TableName: u.tableName,
			Item: map[string]any{
				"PK":                             userPK,
				"SK":                             fmt.Sprintf("REVERSED_ENTRY#%s#%s", originalOccurredAt, reversedEntry.OriginalID),
				"original_id":                    reversedEntry.OriginalID,
				"original_occurred_at":           entity.FormatOccurredAt(reversedEntry.OriginalOccurredAt),
				"reversal_id":                    reversedEntry.ReversalID,
				"reversal_occurred_at":           entity.FormatOccurredAt(reversedEntry.ReversalOccurredAt),
				"description":                    reversedEntry.Description,
				"original_display_amount":        dynamodbclient.Decimal(reversedEntry.OriginalDisplayAmount),
				"original_display_account_id":    reversedEntry.OriginalDisplayAccountID,
				"original_display_kind":          string(reversedEntry.OriginalDisplayKind),
				"original_display_account_count": reversedEntry.OriginalDisplayAccountCount,
				"reversal_display_amount":        dynamodbclient.Decimal(reversedEntry.ReversalDisplayAmount),
				"reversal_display_account_id":    reversedEntry.ReversalDisplayAccountID,
				"reversal_kind":                  reversedEntry.ReversalKind,
				"reversal_display_account_count": reversedEntry.ReversalDisplayAccountCount,
			},
		},
	})

	return u.commitItems(ctx, items)
}

func (u *DynamoDBUnitOfWork) commitItems(ctx context.Context, items []dynamodbclient.TransactWriteItem) error {
	if err := u.client.TransactWriteItems(ctx, &dynamodbclient.TransactWriteItemsInput{TransactItems: items}); err != nil {
		if errors.Is(err, dynamodbclient.ErrConditionFailed) {
			return port.ErrConditionFailed
		}
		return fmt.Errorf("commit ledger plan: %w", err)
	}

	return nil
}
