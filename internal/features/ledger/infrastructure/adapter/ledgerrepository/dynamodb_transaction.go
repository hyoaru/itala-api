package ledger

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"

	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
	"github.com/hyoaru/itala-api/internal/shared/domain/valueobject"
	"github.com/hyoaru/itala-api/internal/shared/infrastructure/external/dynamodbclient"
)

type DynamoDBTransactionRepository struct {
	client    dynamodbclient.DynamoDBClient
	tableName string
}

func NewDynamoDBTransactionRepository(client dynamodbclient.DynamoDBClient, tableName string) *DynamoDBTransactionRepository {
	return &DynamoDBTransactionRepository{client: client, tableName: tableName}
}

type ledgerItem struct {
	SK                      string                `dynamodbav:"SK"`
	ID                      string                `dynamodbav:"id"`
	TransactionID           string                `dynamodbav:"transaction_id"`
	AccountID               string                `dynamodbav:"account_id"`
	Description             string                `dynamodbav:"description"`
	OccurredAt              string                `dynamodbav:"occurred_at"`
	CreatedAt               string                `dynamodbav:"created_at"`
	Amount                  attributevalue.Number `dynamodbav:"amount"`
	ReversedAt              *string               `dynamodbav:"reversed_at"`
	ReversedByTransactionID *string               `dynamodbav:"reversed_by_transaction_id"`
	ReversedByOccurredAt    *string               `dynamodbav:"reversed_by_occurred_at"`
	ReversesTransactionID   *string               `dynamodbav:"reverses_transaction_id"`
	ReversesOccurredAt      *string               `dynamodbav:"reverses_occurred_at"`
}

type idempotencyItem struct {
	TransactionID string `dynamodbav:"transaction_id"`
	RequestHash   string `dynamodbav:"request_hash"`
	CreatedAt     string `dynamodbav:"created_at"`
}

type transactionSummaryItem struct {
	ID                  string                `dynamodbav:"id"`
	TransactionID       string                `dynamodbav:"transaction_id"`
	Description         string                `dynamodbav:"description"`
	OccurredAt          string                `dynamodbav:"occurred_at"`
	DisplayAmount       attributevalue.Number `dynamodbav:"display_amount"`
	DisplayAccountID    string                `dynamodbav:"display_account_id"`
	DisplayKind         string                `dynamodbav:"display_kind"`
	DisplayAccountCount int                   `dynamodbav:"display_account_count"`
}

type statementEntryItem struct {
	ID                    string                `dynamodbav:"id"`
	TransactionID         string                `dynamodbav:"transaction_id"`
	AccountID             string                `dynamodbav:"account_id"`
	Amount                attributevalue.Number `dynamodbav:"amount"`
	Description           string                `dynamodbav:"description"`
	TransactionOccurredAt string                `dynamodbav:"transaction_occurred_at"`
}

type reversedEntryItem struct {
	OriginalID                  string                `dynamodbav:"original_id"`
	OriginalOccurredAt          string                `dynamodbav:"original_occurred_at"`
	ReversalID                  string                `dynamodbav:"reversal_id"`
	ReversalOccurredAt          string                `dynamodbav:"reversal_occurred_at"`
	Description                 string                `dynamodbav:"description"`
	OriginalDisplayAmount       attributevalue.Number `dynamodbav:"original_display_amount"`
	OriginalDisplayAccountID    string                `dynamodbav:"original_display_account_id"`
	OriginalDisplayKind         string                `dynamodbav:"original_display_kind"`
	OriginalDisplayAccountCount int                   `dynamodbav:"original_display_account_count"`
	ReversalDisplayAmount       attributevalue.Number `dynamodbav:"reversal_display_amount"`
	ReversalDisplayAccountID    string                `dynamodbav:"reversal_display_account_id"`
	ReversalKind                string                `dynamodbav:"reversal_kind"`
	ReversalDisplayAccountCount int                   `dynamodbav:"reversal_display_account_count"`
}

func (i statementEntryItem) toDomain() (entity.AccountStatementEntry, error) {
	amount, err := valueobject.NewDecimal(i.Amount.String())
	if err != nil {
		return entity.AccountStatementEntry{}, fmt.Errorf("parse statement entry amount: %w", err)
	}

	transactionOccurredAt, err := entity.ParseOccurredAt(i.TransactionOccurredAt)
	if err != nil {
		return entity.AccountStatementEntry{}, fmt.Errorf("parse statement entry transaction_occurred_at: %w", err)
	}

	return entity.AccountStatementEntry{
		ID:                    i.ID,
		TransactionID:         i.TransactionID,
		AccountID:             i.AccountID,
		Amount:                amount,
		Description:           i.Description,
		TransactionOccurredAt: transactionOccurredAt,
	}, nil
}

func (i transactionSummaryItem) toDomain() (entity.TransactionSummary, error) {
	occurredAt, err := entity.ParseOccurredAt(i.OccurredAt)
	if err != nil {
		return entity.TransactionSummary{}, fmt.Errorf("parse summary occurred_at: %w", err)
	}

	displayAmount, err := valueobject.NewDecimal(i.DisplayAmount.String())
	if err != nil {
		return entity.TransactionSummary{}, fmt.Errorf("parse summary display_amount: %w", err)
	}

	return entity.TransactionSummary{
		ID:                  i.ID,
		TransactionID:       i.TransactionID,
		Description:         i.Description,
		OccurredAt:          occurredAt,
		DisplayAmount:       displayAmount,
		DisplayAccountID:    i.DisplayAccountID,
		DisplayKind:         entity.DisplayKind(i.DisplayKind),
		DisplayAccountCount: i.DisplayAccountCount,
	}, nil
}

func (i reversedEntryItem) toDomain() (entity.ReversedEntry, error) {
	originalOccurredAt, err := entity.ParseOccurredAt(i.OriginalOccurredAt)
	if err != nil {
		return entity.ReversedEntry{}, fmt.Errorf("parse reversed entry original_occurred_at: %w", err)
	}

	reversalOccurredAt, err := entity.ParseOccurredAt(i.ReversalOccurredAt)
	if err != nil {
		return entity.ReversedEntry{}, fmt.Errorf("parse reversed entry reversal_occurred_at: %w", err)
	}

	originalDisplayAmount, err := valueobject.NewDecimal(i.OriginalDisplayAmount.String())
	if err != nil {
		return entity.ReversedEntry{}, fmt.Errorf("parse reversed entry original_display_amount: %w", err)
	}

	reversalDisplayAmount, err := valueobject.NewDecimal(i.ReversalDisplayAmount.String())
	if err != nil {
		return entity.ReversedEntry{}, fmt.Errorf("parse reversed entry reversal_display_amount: %w", err)
	}

	return entity.ReversedEntry{
		OriginalID:                  i.OriginalID,
		OriginalOccurredAt:          originalOccurredAt,
		ReversalID:                  i.ReversalID,
		ReversalOccurredAt:          reversalOccurredAt,
		Description:                 i.Description,
		OriginalDisplayAmount:       originalDisplayAmount,
		OriginalDisplayAccountID:    i.OriginalDisplayAccountID,
		OriginalDisplayKind:         entity.DisplayKind(i.OriginalDisplayKind),
		OriginalDisplayAccountCount: i.OriginalDisplayAccountCount,
		ReversalDisplayAmount:       reversalDisplayAmount,
		ReversalDisplayAccountID:    i.ReversalDisplayAccountID,
		ReversalKind:                i.ReversalKind,
		ReversalDisplayAccountCount: i.ReversalDisplayAccountCount,
	}, nil
}

func (r *DynamoDBTransactionRepository) FindIdempotencyResult(ctx context.Context, keyHash string) (port.IdempotencyRecord, error) {
	var item idempotencyItem
	err := r.client.GetItem(ctx, &dynamodbclient.GetItemInput{
		TableName: r.tableName,
		Key: map[string]any{
			"PK": fmt.Sprintf("IDEMPOTENCY#%s", keyHash),
			"SK": "#RESULT",
		},
		ConsistentRead: aws.Bool(true),
	}, &item)
	if err != nil {
		if errors.Is(err, dynamodbclient.ErrItemNotFound) {
			return port.IdempotencyRecord{}, port.ErrIdempotencyNotFound
		}
		return port.IdempotencyRecord{}, fmt.Errorf("find idempotency result: %w", err)
	}

	createdAt, err := time.Parse(time.RFC3339Nano, item.CreatedAt)
	if err != nil {
		return port.IdempotencyRecord{}, fmt.Errorf("parse idempotency created_at: %w", err)
	}

	return port.IdempotencyRecord{
		KeyHash:       keyHash,
		RequestHash:   item.RequestHash,
		TransactionID: item.TransactionID,
		CreatedAt:     createdAt,
	}, nil
}

func (r *DynamoDBTransactionRepository) FindSummary(
	ctx context.Context,
	userID string,
	id string,
	occurredAt time.Time,
) (entity.TransactionSummary, error) {
	var item transactionSummaryItem
	err := r.client.GetItem(ctx, &dynamodbclient.GetItemInput{
		TableName: r.tableName,
		Key: map[string]any{
			"PK": fmt.Sprintf("USER#%s", userID),
			"SK": fmt.Sprintf("TRANSACTION_SUMMARY#%s#%s", entity.FormatOccurredAt(occurredAt), id),
		},
		ConsistentRead: aws.Bool(true),
	}, &item)
	if err != nil {
		if errors.Is(err, dynamodbclient.ErrItemNotFound) {
			return entity.TransactionSummary{}, port.ErrTransactionNotFound
		}
		return entity.TransactionSummary{}, fmt.Errorf("find transaction summary: %w", err)
	}

	summary, err := item.toDomain()
	if err != nil {
		return entity.TransactionSummary{}, err
	}

	return summary, nil
}

func (r *DynamoDBTransactionRepository) FindOne(
	ctx context.Context,
	userID string,
	id string,
	occurredAt time.Time,
) (port.TransactionDetail, error) {
	prefix := fmt.Sprintf("TRANSACTION#%s#%s", entity.FormatOccurredAt(occurredAt), id)

	var items []ledgerItem
	_, err := r.client.Query(ctx, &dynamodbclient.QueryInput{
		TableName:              r.tableName,
		ConsistentRead:         aws.Bool(true),
		ScanIndexForward:       aws.Bool(true),
		KeyConditionExpression: aws.String("PK = :pk AND begins_with(SK, :prefix)"),
		ExpressionAttributeValues: map[string]any{
			":pk":     fmt.Sprintf("USER#%s", userID),
			":prefix": prefix,
		},
	}, &items)
	if err != nil {
		return port.TransactionDetail{}, fmt.Errorf("find transaction detail: %w", err)
	}

	var transaction entity.Transaction
	found := false
	postings := make([]entity.Posting, 0, len(items))

	for _, item := range items {
		switch {
		case item.SK == prefix:
			occurredAtValue, err := entity.ParseOccurredAt(item.OccurredAt)
			if err != nil {
				return port.TransactionDetail{}, fmt.Errorf("parse transaction occurred_at: %w", err)
			}
			createdAtValue, err := time.Parse(time.RFC3339Nano, item.CreatedAt)
			if err != nil {
				return port.TransactionDetail{}, fmt.Errorf("parse transaction created_at: %w", err)
			}
			var reversedAt *time.Time
			if item.ReversedAt != nil {
				parsed, err := time.Parse(time.RFC3339Nano, *item.ReversedAt)
				if err != nil {
					return port.TransactionDetail{}, fmt.Errorf("parse reversed_at: %w", err)
				}
				reversedAt = &parsed
			}
			reversedBy := ""
			if item.ReversedByTransactionID != nil {
				reversedBy = *item.ReversedByTransactionID
			}
			var reversedByOccurredAt *time.Time
			if item.ReversedByOccurredAt != nil {
				parsed, err := entity.ParseOccurredAt(*item.ReversedByOccurredAt)
				if err != nil {
					return port.TransactionDetail{}, fmt.Errorf("parse reversed_by_occurred_at: %w", err)
				}
				reversedByOccurredAt = &parsed
			}
			reverses := ""
			if item.ReversesTransactionID != nil {
				reverses = *item.ReversesTransactionID
			}
			var reversesOccurredAt *time.Time
			if item.ReversesOccurredAt != nil {
				parsed, err := entity.ParseOccurredAt(*item.ReversesOccurredAt)
				if err != nil {
					return port.TransactionDetail{}, fmt.Errorf("parse reverses_occurred_at: %w", err)
				}
				reversesOccurredAt = &parsed
			}
			transaction = entity.Transaction{
				ID:                      item.ID,
				Description:             item.Description,
				OccurredAt:              occurredAtValue,
				CreatedAt:               createdAtValue,
				ReversedAt:              reversedAt,
				ReversedByTransactionID: reversedBy,
				ReversedByOccurredAt:    reversedByOccurredAt,
				ReversesTransactionID:   reverses,
				ReversesOccurredAt:      reversesOccurredAt,
			}
			found = true
		case strings.HasPrefix(item.SK, prefix+"#POSTING#"):
			amount, err := valueobject.NewDecimal(item.Amount.String())
			if err != nil {
				return port.TransactionDetail{}, fmt.Errorf("parse posting amount: %w", err)
			}
			postings = append(postings, entity.Posting{
				ID:            item.ID,
				TransactionID: item.TransactionID,
				AccountID:     item.AccountID,
				Amount:        amount,
			})
		}
	}

	if !found {
		return port.TransactionDetail{}, port.ErrTransactionNotFound
	}

	return port.TransactionDetail{Transaction: transaction, Postings: postings}, nil
}

func (r *DynamoDBTransactionRepository) ListSummaries(
	ctx context.Context,
	userID string,
	page port.TransactionSummaryQuery,
) (port.TransactionSummaryPage, error) {
	var startKey map[string]any
	if page.Cursor != nil {
		decoded, err := port.DecodeCursor(*page.Cursor)
		if err != nil {
			return port.TransactionSummaryPage{}, err
		}
		startKey = decoded
	}

	var items []transactionSummaryItem
	metadata, err := r.client.Query(ctx, &dynamodbclient.QueryInput{
		TableName:              r.tableName,
		ConsistentRead:         aws.Bool(true),
		ScanIndexForward:       aws.Bool(false),
		Limit:                  aws.Int32(page.Limit),
		ExclusiveStartKey:      startKey,
		KeyConditionExpression: aws.String("PK = :pk AND begins_with(SK, :sk)"),
		ExpressionAttributeValues: map[string]any{
			":pk": fmt.Sprintf("USER#%s", userID),
			":sk": "TRANSACTION_SUMMARY#",
		},
	}, &items)
	if err != nil {
		return port.TransactionSummaryPage{}, fmt.Errorf("list transaction summaries: %w", err)
	}

	summaries := make([]entity.TransactionSummary, 0, len(items))
	for _, item := range items {
		summary, err := item.toDomain()
		if err != nil {
			return port.TransactionSummaryPage{}, err
		}
		summaries = append(summaries, summary)
	}

	if metadata.LastEvaluatedKey == nil {
		return port.TransactionSummaryPage{Summaries: summaries}, nil
	}

	nextCursor, err := port.EncodeCursor(metadata.LastEvaluatedKey)
	if err != nil {
		return port.TransactionSummaryPage{}, fmt.Errorf("encode next cursor: %w", err)
	}

	return port.TransactionSummaryPage{Summaries: summaries, NextCursor: &nextCursor}, nil
}

func (r *DynamoDBTransactionRepository) ListStatementEntries(
	ctx context.Context,
	userID string,
	accountID string,
	page port.StatementEntryQuery,
) (port.StatementEntryPage, error) {
	var startKey map[string]any
	if page.Cursor != nil {
		decoded, err := port.DecodeCursor(*page.Cursor)
		if err != nil {
			return port.StatementEntryPage{}, err
		}
		startKey = decoded
	}

	var items []statementEntryItem
	metadata, err := r.client.Query(ctx, &dynamodbclient.QueryInput{
		TableName:              r.tableName,
		ConsistentRead:         aws.Bool(true),
		ScanIndexForward:       aws.Bool(false),
		Limit:                  aws.Int32(page.Limit),
		ExclusiveStartKey:      startKey,
		KeyConditionExpression: aws.String("PK = :pk AND begins_with(SK, :sk)"),
		ExpressionAttributeValues: map[string]any{
			":pk": fmt.Sprintf("USER#%s", userID),
			":sk": fmt.Sprintf("ACCOUNT_STATEMENT_ENTRY#%s#", accountID),
		},
	}, &items)
	if err != nil {
		return port.StatementEntryPage{}, fmt.Errorf("list account statement entries: %w", err)
	}

	entries := make([]entity.AccountStatementEntry, 0, len(items))
	for _, item := range items {
		entry, err := item.toDomain()
		if err != nil {
			return port.StatementEntryPage{}, err
		}
		entries = append(entries, entry)
	}

	if metadata.LastEvaluatedKey == nil {
		return port.StatementEntryPage{Entries: entries}, nil
	}

	nextCursor, err := port.EncodeCursor(metadata.LastEvaluatedKey)
	if err != nil {
		return port.StatementEntryPage{}, fmt.Errorf("encode next cursor: %w", err)
	}

	return port.StatementEntryPage{Entries: entries, NextCursor: &nextCursor}, nil
}

func (r *DynamoDBTransactionRepository) ListReversedEntries(
	ctx context.Context,
	userID string,
	page port.ReversedEntryQuery,
) (port.ReversedEntryPage, error) {
	var startKey map[string]any
	if page.Cursor != nil {
		decoded, err := port.DecodeCursor(*page.Cursor)
		if err != nil {
			return port.ReversedEntryPage{}, err
		}
		startKey = decoded
	}

	var items []reversedEntryItem
	metadata, err := r.client.Query(ctx, &dynamodbclient.QueryInput{
		TableName:              r.tableName,
		ConsistentRead:         aws.Bool(true),
		ScanIndexForward:       aws.Bool(false),
		Limit:                  aws.Int32(page.Limit),
		ExclusiveStartKey:      startKey,
		KeyConditionExpression: aws.String("PK = :pk AND begins_with(SK, :sk)"),
		ExpressionAttributeValues: map[string]any{
			":pk": fmt.Sprintf("USER#%s", userID),
			":sk": "REVERSED_ENTRY#",
		},
	}, &items)
	if err != nil {
		return port.ReversedEntryPage{}, fmt.Errorf("list reversed entries: %w", err)
	}

	entries := make([]entity.ReversedEntry, 0, len(items))
	for _, item := range items {
		entry, err := item.toDomain()
		if err != nil {
			return port.ReversedEntryPage{}, err
		}
		entries = append(entries, entry)
	}

	if metadata.LastEvaluatedKey == nil {
		return port.ReversedEntryPage{Entries: entries}, nil
	}

	nextCursor, err := port.EncodeCursor(metadata.LastEvaluatedKey)
	if err != nil {
		return port.ReversedEntryPage{}, fmt.Errorf("encode next cursor: %w", err)
	}

	return port.ReversedEntryPage{Entries: entries, NextCursor: &nextCursor}, nil
}
