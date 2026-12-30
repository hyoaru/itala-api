package ledger

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	account "github.com/hyoaru/itala-api/internal/features/account"
	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
	"github.com/hyoaru/itala-api/internal/shared/domain/valueobject"
)

type PostingInput struct {
	AccountID string
	Amount    valueobject.Decimal
}

type RecordInput struct {
	UserID         string
	Description    string
	OccurredAt     string
	Postings       []PostingInput
	IdempotencyKey string
}

type RecordResult struct {
	ID                  string
	Description         string
	OccurredAt          time.Time
	DisplayAmount       valueobject.Decimal
	DisplayAccountID    string
	DisplayKind         entity.DisplayKind
	DisplayAccountCount int
}

type ReverseInput struct {
	UserID             string
	OriginalID         string
	OriginalOccurredAt string
	OccurredAt         string
}

type ReverseResult struct {
	ID         string
	OccurredAt time.Time
}

type Ledger struct {
	transactionRepository port.TransactionRepository
	unitOfWork            port.LedgerUnitOfWork
	accountRepository     account.AccountRepository
}

func NewLedger(
	transactionRepository port.TransactionRepository,
	unitOfWork port.LedgerUnitOfWork,
	accountRepository account.AccountRepository,
) *Ledger {
	return &Ledger{
		transactionRepository: transactionRepository,
		unitOfWork:            unitOfWork,
		accountRepository:     accountRepository,
	}
}

type normalizedInput struct {
	description    string
	occurredAt     time.Time
	postings       []PostingInput
	idempotencyKey string
}

type displayResult struct {
	amount       valueobject.Decimal
	accountID    string
	kind         entity.DisplayKind
	accountCount int
}

type displayLeg struct {
	accountID string
	amount    valueobject.Decimal
}

type canonicalPosting struct {
	accountID     string
	amount        valueobject.Decimal
	amountDecimal string
}

type canonicalRequest struct {
	UserID      string                 `json:"user_id"`
	Description string                 `json:"description"`
	OccurredAt  string                 `json:"occurred_at"`
	Postings    []canonicalPostingJSON `json:"postings"`
}

type canonicalPostingJSON struct {
	AccountID string `json:"account_id"`
	Amount    string `json:"amount"`
}

func (l *Ledger) Record(ctx context.Context, input RecordInput) (RecordResult, error) {
	normalized, err := normalizeInput(input)
	if err != nil {
		return RecordResult{}, err
	}

	keyHash := port.HashIdempotencyKey(input.UserID, port.OperationRecordTransaction, normalized.idempotencyKey)
	requestHash := hashRequest(input.UserID, normalized)

	existing, err := l.transactionRepository.FindIdempotencyResult(ctx, keyHash)
	hasExisting := err == nil
	if err != nil && !errors.Is(err, port.ErrIdempotencyNotFound) {
		return RecordResult{}, err
	}
	if hasExisting && existing.RequestHash != requestHash {
		return RecordResult{}, port.ErrIdempotencyMismatch
	}

	accounts, loadErr := l.loadAccounts(ctx, input.UserID, normalized.postings)
	if loadErr != nil {
		if hasExisting {
			return newRecordResult(existing.TransactionID, normalized, displayResult{}), nil
		}
		return RecordResult{}, loadErr
	}

	display := computeDisplay(normalized.postings, accounts)

	if hasExisting {
		return newRecordResult(existing.TransactionID, normalized, display), nil
	}

	now := time.Now().UTC()
	transactionID := uuid.Must(uuid.NewV7()).String()
	plan := buildPlan(input.UserID, normalized, display, keyHash, requestHash, transactionID, now)

	if err := l.unitOfWork.Commit(ctx, plan); err != nil {
		if errors.Is(err, port.ErrConditionFailed) {
			existing, findErr := l.transactionRepository.FindIdempotencyResult(ctx, keyHash)
			if findErr == nil {
				if existing.RequestHash != requestHash {
					return RecordResult{}, port.ErrIdempotencyMismatch
				}
				return newRecordResult(existing.TransactionID, normalized, display), nil
			}
			if !errors.Is(findErr, port.ErrIdempotencyNotFound) {
				return RecordResult{}, findErr
			}
		}

		return RecordResult{}, err
	}

	return newRecordResult(transactionID, normalized, display), nil
}

func (l *Ledger) Reverse(ctx context.Context, input ReverseInput) (ReverseResult, error) {
	originalOccurredAt, err := entity.ParseOccurredAt(input.OriginalOccurredAt)
	if err != nil {
		return ReverseResult{}, err
	}

	occurredAt, err := entity.ParseOccurredAt(input.OccurredAt)
	if err != nil {
		return ReverseResult{}, err
	}

	originalID := strings.TrimSpace(input.OriginalID)
	if originalID == "" {
		return ReverseResult{}, port.ErrTransactionNotFound
	}

	detail, err := l.transactionRepository.FindOne(ctx, input.UserID, originalID, originalOccurredAt)
	if err != nil {
		return ReverseResult{}, err
	}

	if detail.Transaction.ReversedAt != nil || detail.Transaction.ReversedByTransactionID != "" {
		return ReverseResult{}, port.ErrTransactionAlreadyReversed
	}

	if detail.Transaction.ID != "" {
		originalID = detail.Transaction.ID
	}

	reversalPostings := make([]PostingInput, 0, len(detail.Postings))
	for _, posting := range detail.Postings {
		reversalPostings = append(reversalPostings, PostingInput{
			AccountID: posting.AccountID,
			Amount:    posting.Amount.Negate(),
		})
	}
	accounts, err := l.loadAccountsIncludingTombstones(ctx, input.UserID, reversalPostings)
	if err != nil {
		return ReverseResult{}, err
	}

	originalSummary, err := l.transactionRepository.FindSummary(ctx, input.UserID, originalID, originalOccurredAt)
	if err != nil {
		return ReverseResult{}, err
	}
	reversalDisplay := computeDisplay(reversalPostings, accounts)

	now := time.Now().UTC()
	reversalID := uuid.Must(uuid.NewV7()).String()
	plan := buildReversalPlan(
		input.UserID,
		originalID,
		detail,
		originalSummary,
		reversalDisplay,
		reversalID,
		occurredAt,
		now,
	)

	if err := l.unitOfWork.Commit(ctx, plan); err != nil {
		if errors.Is(err, port.ErrConditionFailed) {
			return ReverseResult{}, port.ErrTransactionAlreadyReversed
		}
		return ReverseResult{}, err
	}

	return ReverseResult{ID: reversalID, OccurredAt: occurredAt}, nil
}

func normalizeInput(input RecordInput) (normalizedInput, error) {
	idempotencyKey := strings.TrimSpace(input.IdempotencyKey)
	if idempotencyKey == "" {
		return normalizedInput{}, entity.ErrInvalidIdempotencyKey
	}

	description := strings.TrimSpace(input.Description)
	if description == "" {
		return normalizedInput{}, entity.ErrInvalidDescription
	}

	occurredAt, err := entity.ParseOccurredAt(input.OccurredAt)
	if err != nil {
		return normalizedInput{}, err
	}

	if len(input.Postings) < entity.MinPostings || len(input.Postings) > entity.MaxPostings {
		return normalizedInput{}, entity.ErrInvalidPostingCount
	}

	postings := make([]PostingInput, 0, len(input.Postings))
	sum := valueobject.Decimal{}
	for index, posting := range input.Postings {
		accountID := strings.TrimSpace(posting.AccountID)
		if accountID == "" {
			return normalizedInput{}, entity.ErrInvalidPostingAccount
		}
		if posting.Amount.IsZero() {
			return normalizedInput{}, entity.ErrInvalidPostingAmount
		}

		postings = append(postings, PostingInput{AccountID: accountID, Amount: posting.Amount})
		if index == 0 {
			sum = posting.Amount
		} else {
			sum = sum.Add(posting.Amount)
		}
	}

	if !sum.IsZero() {
		return normalizedInput{}, entity.ErrInvalidPostingSum
	}

	return normalizedInput{
		description:    description,
		occurredAt:     occurredAt,
		postings:       postings,
		idempotencyKey: idempotencyKey,
	}, nil
}

func (l *Ledger) loadAccounts(ctx context.Context, userID string, postings []PostingInput) (map[string]account.Account, error) {
	accountIDs := distinctAccountIDs(postings)
	accounts := make(map[string]account.Account, len(accountIDs))

	for _, accountID := range accountIDs {
		found, err := l.accountRepository.FindOne(ctx, userID, accountID)
		if err != nil {
			return nil, err
		}
		if found.DeletedAt != nil {
			return nil, account.ErrAccountDeleted
		}
		accounts[accountID] = found
	}

	return accounts, nil
}

// loadAccountsIncludingTombstones resolves accounts for reversal. Tombstoned
// accounts (deleted_at set) remain valid targets because their postings,
// balances, and summaries are retained; only a truly missing Account item is
// rejected. The returned accounts are never modified or un-deleted.
func (l *Ledger) loadAccountsIncludingTombstones(ctx context.Context, userID string, postings []PostingInput) (map[string]account.Account, error) {
	accountIDs := distinctAccountIDs(postings)
	if len(accountIDs) == 0 {
		return map[string]account.Account{}, nil
	}

	found, err := l.accountRepository.FindByIDs(ctx, userID, accountIDs)
	if err != nil {
		return nil, err
	}

	accounts := make(map[string]account.Account, len(accountIDs))
	for _, accountID := range accountIDs {
		existing, ok := found[accountID]
		if !ok {
			return nil, account.ErrAccountNotFound
		}
		accounts[accountID] = existing
	}

	return accounts, nil
}

func distinctAccountIDs(postings []PostingInput) []string {
	seen := make(map[string]struct{}, len(postings))
	accountIDs := make([]string, 0, len(postings))
	for _, posting := range postings {
		if _, ok := seen[posting.AccountID]; ok {
			continue
		}
		seen[posting.AccountID] = struct{}{}
		accountIDs = append(accountIDs, posting.AccountID)
	}
	sort.Strings(accountIDs)
	return accountIDs
}

func computeDisplay(postings []PostingInput, accounts map[string]account.Account) displayResult {
	netByAccount := make(map[string]valueobject.Decimal, len(postings))
	for _, posting := range postings {
		if existing, ok := netByAccount[posting.AccountID]; ok {
			netByAccount[posting.AccountID] = existing.Add(posting.Amount)
		} else {
			netByAccount[posting.AccountID] = posting.Amount
		}
	}

	accountIDs := make([]string, 0, len(netByAccount))
	for accountID := range netByAccount {
		accountIDs = append(accountIDs, accountID)
	}
	sort.Strings(accountIDs)

	legs := make([]displayLeg, 0, len(accountIDs))
	balanceSheetLegs := make([]displayLeg, 0, len(accountIDs))
	for _, accountID := range accountIDs {
		leg := displayLeg{accountID: accountID, amount: netByAccount[accountID]}
		legs = append(legs, leg)
		accountType := string(accounts[accountID].Type)
		if accountType == "asset" || accountType == "liability" {
			balanceSheetLegs = append(balanceSheetLegs, leg)
		}
	}

	accountCount := len(accountIDs)
	baseLegs := balanceSheetLegs
	if len(baseLegs) == 0 {
		baseLegs = legs
	}

	sum := baseLegs[0].amount
	for _, leg := range baseLegs[1:] {
		sum = sum.Add(leg.amount)
	}

	selected, _ := largestAbsolute(baseLegs)
	if len(balanceSheetLegs) > 0 && !sum.IsZero() {
		kind := entity.DisplayKindIncome
		if sum.IsNegative() {
			kind = entity.DisplayKindExpense
		}
		if accountCount > 2 {
			kind = entity.DisplayKindSplit
		}
		return displayResult{
			amount:       sum,
			accountID:    selected.accountID,
			kind:         kind,
			accountCount: accountCount,
		}
	}

	kind := entity.DisplayKindTransfer
	if accountCount > 2 {
		kind = entity.DisplayKindSplit
	}
	return displayResult{
		amount:       selected.amount.Abs(),
		accountID:    selected.accountID,
		kind:         kind,
		accountCount: accountCount,
	}
}

func largestAbsolute(legs []displayLeg) (displayLeg, bool) {
	if len(legs) == 0 {
		return displayLeg{}, false
	}

	best := legs[0]
	bestAbsolute := best.amount.Abs()
	for _, leg := range legs[1:] {
		absolute := leg.amount.Abs()
		comparison := absolute.Cmp(bestAbsolute)
		if comparison > 0 || (comparison == 0 && leg.amount.IsNegative() && !best.amount.IsNegative()) {
			best = leg
			bestAbsolute = absolute
		}
	}

	return best, true
}

func hashRequest(userID string, input normalizedInput) string {
	postings := make([]canonicalPosting, 0, len(input.postings))
	for _, posting := range input.postings {
		postings = append(postings, canonicalPosting{
			accountID:     posting.AccountID,
			amount:        posting.Amount,
			amountDecimal: posting.Amount.String(),
		})
	}

	sort.Slice(postings, func(i, j int) bool {
		if postings[i].accountID != postings[j].accountID {
			return postings[i].accountID < postings[j].accountID
		}
		comparison := postings[i].amount.Cmp(postings[j].amount)
		if comparison != 0 {
			return comparison < 0
		}
		return postings[i].amountDecimal < postings[j].amountDecimal
	})

	serializedPostings := make([]canonicalPostingJSON, 0, len(postings))
	for _, posting := range postings {
		serializedPostings = append(serializedPostings, canonicalPostingJSON{
			AccountID: posting.accountID,
			Amount:    posting.amountDecimal,
		})
	}

	encoded, _ := json.Marshal(canonicalRequest{
		UserID:      userID,
		Description: input.description,
		OccurredAt:  entity.FormatOccurredAt(input.occurredAt),
		Postings:    serializedPostings,
	})
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func buildPlan(
	userID string,
	input normalizedInput,
	display displayResult,
	keyHash string,
	requestHash string,
	transactionID string,
	createdAt time.Time,
) port.LedgerPlan {
	postings := make([]entity.Posting, 0, len(input.postings))
	statementEntries := make([]entity.AccountStatementEntry, 0, len(input.postings))
	deltasByAccount := make(map[string]valueobject.Decimal, len(input.postings))

	for _, posting := range input.postings {
		postingID := uuid.Must(uuid.NewV7()).String()
		postings = append(postings, entity.Posting{
			ID:            postingID,
			TransactionID: transactionID,
			AccountID:     posting.AccountID,
			Amount:        posting.Amount,
		})
		statementEntries = append(statementEntries, entity.AccountStatementEntry{
			ID:                    postingID,
			TransactionID:         transactionID,
			AccountID:             posting.AccountID,
			Amount:                posting.Amount,
			Description:           input.description,
			TransactionOccurredAt: input.occurredAt,
		})

		if existing, ok := deltasByAccount[posting.AccountID]; ok {
			deltasByAccount[posting.AccountID] = existing.Add(posting.Amount)
		} else {
			deltasByAccount[posting.AccountID] = posting.Amount
		}
	}

	accountIDs := make([]string, 0, len(deltasByAccount))
	for accountID := range deltasByAccount {
		accountIDs = append(accountIDs, accountID)
	}
	sort.Strings(accountIDs)

	balanceDeltas := make([]port.BalanceDelta, 0, len(accountIDs))
	for _, accountID := range accountIDs {
		balanceDeltas = append(balanceDeltas, port.BalanceDelta{
			AccountID: accountID,
			Amount:    deltasByAccount[accountID],
		})
	}

	return port.LedgerPlan{
		UserID: userID,
		Transaction: entity.Transaction{
			ID:          transactionID,
			Description: input.description,
			OccurredAt:  input.occurredAt,
			CreatedAt:   createdAt,
		},
		Postings:         postings,
		StatementEntries: statementEntries,
		BalanceDeltas:    balanceDeltas,
		Summary: entity.TransactionSummary{
			ID:                  transactionID,
			TransactionID:       transactionID,
			Description:         input.description,
			OccurredAt:          input.occurredAt,
			DisplayAmount:       display.amount,
			DisplayAccountID:    display.accountID,
			DisplayKind:         display.kind,
			DisplayAccountCount: display.accountCount,
		},
		Idempotency: port.IdempotencyRecord{
			KeyHash:       keyHash,
			RequestHash:   requestHash,
			TransactionID: transactionID,
			CreatedAt:     createdAt,
		},
	}
}

func newRecordResult(transactionID string, input normalizedInput, display displayResult) RecordResult {
	return RecordResult{
		ID:                  transactionID,
		Description:         input.description,
		OccurredAt:          input.occurredAt,
		DisplayAmount:       display.amount,
		DisplayAccountID:    display.accountID,
		DisplayKind:         display.kind,
		DisplayAccountCount: display.accountCount,
	}
}

func buildReversalPlan(
	userID string,
	originalID string,
	original port.TransactionDetail,
	originalSummary entity.TransactionSummary,
	reversalDisplay displayResult,
	reversalID string,
	occurredAt time.Time,
	createdAt time.Time,
) port.LedgerPlan {
	postings := make([]entity.Posting, 0, len(original.Postings))
	deltasByAccount := make(map[string]valueobject.Decimal, len(original.Postings))

	for _, posting := range original.Postings {
		amount := posting.Amount.Negate()
		postings = append(postings, entity.Posting{
			ID:            uuid.Must(uuid.NewV7()).String(),
			TransactionID: reversalID,
			AccountID:     posting.AccountID,
			Amount:        amount,
		})

		if existing, ok := deltasByAccount[posting.AccountID]; ok {
			deltasByAccount[posting.AccountID] = existing.Add(amount)
		} else {
			deltasByAccount[posting.AccountID] = amount
		}
	}

	accountIDs := make([]string, 0, len(deltasByAccount))
	for accountID := range deltasByAccount {
		accountIDs = append(accountIDs, accountID)
	}
	sort.Strings(accountIDs)

	balanceDeltas := make([]port.BalanceDelta, 0, len(accountIDs))
	for _, accountID := range accountIDs {
		balanceDeltas = append(balanceDeltas, port.BalanceDelta{
			AccountID: accountID,
			Amount:    deltasByAccount[accountID],
		})
	}

	if original.Transaction.ID != "" {
		originalID = original.Transaction.ID
	}
	originalOccurredAt := original.Transaction.OccurredAt.UTC()
	reversalOccurredAt := occurredAt.UTC()

	return port.LedgerPlan{
		UserID: userID,
		Transaction: entity.Transaction{
			ID:                    reversalID,
			Description:           original.Transaction.Description,
			OccurredAt:            reversalOccurredAt,
			CreatedAt:             createdAt,
			ReversesTransactionID: originalID,
			ReversesOccurredAt:    &originalOccurredAt,
		},
		Postings:      postings,
		BalanceDeltas: balanceDeltas,
		Reversal: &port.ReversalPlan{
			OriginalID:         originalID,
			OriginalOccurredAt: originalOccurredAt,
			ReversedAt:         createdAt,
			OriginalPostings:   append([]entity.Posting(nil), original.Postings...),
			ReversedEntry: entity.ReversedEntry{
				OriginalID:                  originalID,
				OriginalOccurredAt:          originalOccurredAt,
				ReversalID:                  reversalID,
				ReversalOccurredAt:          reversalOccurredAt,
				Description:                 original.Transaction.Description,
				OriginalDisplayAmount:       originalSummary.DisplayAmount,
				OriginalDisplayAccountID:    originalSummary.DisplayAccountID,
				OriginalDisplayKind:         originalSummary.DisplayKind,
				OriginalDisplayAccountCount: originalSummary.DisplayAccountCount,
				ReversalDisplayAmount:       reversalDisplay.amount,
				ReversalDisplayAccountID:    reversalDisplay.accountID,
				ReversalKind:                entity.ReversalKind,
				ReversalDisplayAccountCount: reversalDisplay.accountCount,
			},
		},
	}
}
