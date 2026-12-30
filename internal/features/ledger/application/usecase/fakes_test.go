package ledger

import (
	"context"
	"testing"
	"time"

	account "github.com/hyoaru/itala-api/internal/features/account"
	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
	"github.com/hyoaru/itala-api/internal/shared/domain/valueobject"
)

type fakeAccountRepository struct {
	account.AccountRepository

	accounts      map[string]account.Account
	findCalls     int
	findUserID    string
	findQueries   []account.AccountQuery
	findErr       error
	find          func(ctx context.Context, userID string, query account.AccountQuery) (account.AccountPage, error)
	findOneCalls  int
	findOneErr    error
	findOneUserID string
	findOneID     string

	findByIDsCalls  int
	findByIDsUserID string
	findByIDsIDs    []string
	findByIDsErr    error
	findByIDs       func(ctx context.Context, userID string, ids []string) (map[string]account.Account, error)
}

func newFakeAccountRepository() *fakeAccountRepository {
	return &fakeAccountRepository{accounts: map[string]account.Account{}}
}

func (f *fakeAccountRepository) seed(userID string, account account.Account) {
	f.accounts[userID+"\x00"+account.ID] = account
}

func (f *fakeAccountRepository) Find(ctx context.Context, userID string, query account.AccountQuery) (account.AccountPage, error) {
	f.findCalls++
	f.findUserID = userID
	f.findQueries = append(f.findQueries, query)
	if f.find != nil {
		return f.find(ctx, userID, query)
	}
	if f.findErr != nil {
		return account.AccountPage{}, f.findErr
	}

	accounts := make([]account.Account, 0)
	for key, item := range f.accounts {
		if len(key) < len(userID)+1 || key[:len(userID)+1] != userID+"\x00" {
			continue
		}
		accounts = append(accounts, item)
	}

	return account.AccountPage{Accounts: accounts}, nil
}

func (f *fakeAccountRepository) FindOne(ctx context.Context, userID string, id string) (account.Account, error) {
	f.findOneCalls++
	f.findOneUserID = userID
	f.findOneID = id
	if f.findOneErr != nil {
		return account.Account{}, f.findOneErr
	}

	found, ok := f.accounts[userID+"\x00"+id]
	if !ok {
		return account.Account{}, account.ErrAccountNotFound
	}

	return found, nil
}

func (f *fakeAccountRepository) FindByIDs(
	ctx context.Context,
	userID string,
	ids []string,
) (map[string]account.Account, error) {
	f.findByIDsCalls++
	f.findByIDsUserID = userID
	f.findByIDsIDs = append([]string(nil), ids...)
	if f.findByIDs != nil {
		return f.findByIDs(ctx, userID, ids)
	}
	if f.findByIDsErr != nil {
		return nil, f.findByIDsErr
	}

	found := make(map[string]account.Account, len(ids))
	for _, id := range ids {
		item, ok := f.accounts[userID+"\x00"+id]
		if !ok {
			continue
		}
		found[id] = item
	}

	return found, nil
}

type fakeTransactionRepository struct {
	port.TransactionRepository

	idempotency          map[string]port.IdempotencyRecord
	findIdempotencyErr   error
	findIdempotencyCalls int

	detail            port.TransactionDetail
	findOneErr        error
	findOneCalls      int
	findOneUserID     string
	findOneID         string
	findOneOccurredAt time.Time

	summary               entity.TransactionSummary
	findSummaryErr        error
	findSummaryCalls      int
	findSummaryUserID     string
	findSummaryID         string
	findSummaryOccurredAt time.Time

	listSummaries       func(ctx context.Context, userID string, page port.TransactionSummaryQuery) (port.TransactionSummaryPage, error)
	listSummariesPage   port.TransactionSummaryPage
	listSummariesErr    error
	listSummariesCalls  int
	listSummariesUserID string
	listSummariesQuery  port.TransactionSummaryQuery

	listStatementEntries          func(ctx context.Context, userID string, accountID string, page port.StatementEntryQuery) (port.StatementEntryPage, error)
	listStatementEntriesPage      port.StatementEntryPage
	listStatementEntriesErr       error
	listStatementEntriesCalls     int
	listStatementEntriesUserID    string
	listStatementEntriesAccountID string
	listStatementEntriesQuery     port.StatementEntryQuery

	listReversedEntries       func(ctx context.Context, userID string, page port.ReversedEntryQuery) (port.ReversedEntryPage, error)
	listReversedEntriesPage   port.ReversedEntryPage
	listReversedEntriesErr    error
	listReversedEntriesCalls  int
	listReversedEntriesUserID string
	listReversedEntriesQuery  port.ReversedEntryQuery
}

func newFakeTransactionRepository() *fakeTransactionRepository {
	return &fakeTransactionRepository{idempotency: map[string]port.IdempotencyRecord{}}
}

func (f *fakeTransactionRepository) seedIdempotency(userID string, key string, record port.IdempotencyRecord) {
	keyHash := port.HashIdempotencyKey(userID, port.OperationRecordTransaction, key)
	record.KeyHash = keyHash
	f.idempotency[keyHash] = record
}

func (f *fakeTransactionRepository) FindIdempotencyResult(ctx context.Context, keyHash string) (port.IdempotencyRecord, error) {
	f.findIdempotencyCalls++
	if f.findIdempotencyErr != nil {
		return port.IdempotencyRecord{}, f.findIdempotencyErr
	}

	record, ok := f.idempotency[keyHash]
	if !ok {
		return port.IdempotencyRecord{}, port.ErrIdempotencyNotFound
	}

	return record, nil
}

func (f *fakeTransactionRepository) FindOne(
	ctx context.Context,
	userID string,
	id string,
	occurredAt time.Time,
) (port.TransactionDetail, error) {
	f.findOneCalls++
	f.findOneUserID = userID
	f.findOneID = id
	f.findOneOccurredAt = occurredAt
	if f.findOneErr != nil {
		return port.TransactionDetail{}, f.findOneErr
	}

	return f.detail, nil
}

func (f *fakeTransactionRepository) FindSummary(
	ctx context.Context,
	userID string,
	id string,
	occurredAt time.Time,
) (entity.TransactionSummary, error) {
	f.findSummaryCalls++
	f.findSummaryUserID = userID
	f.findSummaryID = id
	f.findSummaryOccurredAt = occurredAt
	if f.findSummaryErr != nil {
		return entity.TransactionSummary{}, f.findSummaryErr
	}

	return f.summary, nil
}

func (f *fakeTransactionRepository) ListSummaries(
	ctx context.Context,
	userID string,
	page port.TransactionSummaryQuery,
) (port.TransactionSummaryPage, error) {
	f.listSummariesCalls++
	f.listSummariesUserID = userID
	f.listSummariesQuery = page
	if f.listSummaries != nil {
		return f.listSummaries(ctx, userID, page)
	}
	if f.listSummariesErr != nil {
		return port.TransactionSummaryPage{}, f.listSummariesErr
	}
	return f.listSummariesPage, nil
}

func (f *fakeTransactionRepository) ListStatementEntries(
	ctx context.Context,
	userID string,
	accountID string,
	page port.StatementEntryQuery,
) (port.StatementEntryPage, error) {
	f.listStatementEntriesCalls++
	f.listStatementEntriesUserID = userID
	f.listStatementEntriesAccountID = accountID
	f.listStatementEntriesQuery = page
	if f.listStatementEntries != nil {
		return f.listStatementEntries(ctx, userID, accountID, page)
	}
	if f.listStatementEntriesErr != nil {
		return port.StatementEntryPage{}, f.listStatementEntriesErr
	}
	return f.listStatementEntriesPage, nil
}

func (f *fakeTransactionRepository) ListReversedEntries(
	ctx context.Context,
	userID string,
	page port.ReversedEntryQuery,
) (port.ReversedEntryPage, error) {
	f.listReversedEntriesCalls++
	f.listReversedEntriesUserID = userID
	f.listReversedEntriesQuery = page
	if f.listReversedEntries != nil {
		return f.listReversedEntries(ctx, userID, page)
	}
	if f.listReversedEntriesErr != nil {
		return port.ReversedEntryPage{}, f.listReversedEntriesErr
	}
	return f.listReversedEntriesPage, nil
}

type fakeBalanceRepository struct {
	port.BalanceRepository

	findManyCalls      int
	findManyUserID     string
	findManyAccountIDs []string
	findManyResult     map[string]entity.Balance
	findManyErr        error
	findMany           func(ctx context.Context, userID string, accountIDs []string) (map[string]entity.Balance, error)
}

func newFakeBalanceRepository() *fakeBalanceRepository {
	return &fakeBalanceRepository{findManyResult: map[string]entity.Balance{}}
}

func (f *fakeBalanceRepository) seed(accountID string, balance entity.Balance) {
	if f.findManyResult == nil {
		f.findManyResult = map[string]entity.Balance{}
	}
	f.findManyResult[accountID] = balance
}

func (f *fakeBalanceRepository) FindMany(
	ctx context.Context,
	userID string,
	accountIDs []string,
) (map[string]entity.Balance, error) {
	f.findManyCalls++
	f.findManyUserID = userID
	f.findManyAccountIDs = append([]string(nil), accountIDs...)
	if f.findMany != nil {
		return f.findMany(ctx, userID, accountIDs)
	}
	if f.findManyErr != nil {
		return nil, f.findManyErr
	}
	return f.findManyResult, nil
}

type fakeUnitOfWork struct {
	port.LedgerUnitOfWork

	commitCalls int
	plans       []port.LedgerPlan
	commitFn    func(ctx context.Context, plan port.LedgerPlan) error
	commitErr   error
}

func (f *fakeUnitOfWork) Commit(ctx context.Context, plan port.LedgerPlan) error {
	f.commitCalls++
	f.plans = append(f.plans, plan)
	if f.commitFn != nil {
		return f.commitFn(ctx, plan)
	}
	return f.commitErr
}

type recordFixture struct {
	accounts     *fakeAccountRepository
	transactions *fakeTransactionRepository
	unitOfWork   *fakeUnitOfWork
}

func newRecordFixture(t *testing.T) *recordFixture {
	t.Helper()

	fixture := &recordFixture{
		accounts:     newFakeAccountRepository(),
		transactions: newFakeTransactionRepository(),
		unitOfWork:   &fakeUnitOfWork{},
	}
	fixture.unitOfWork.commitFn = func(ctx context.Context, plan port.LedgerPlan) error {
		if fixture.unitOfWork.commitErr != nil {
			return fixture.unitOfWork.commitErr
		}
		fixture.transactions.idempotency[plan.Idempotency.KeyHash] = plan.Idempotency
		return nil
	}
	return fixture
}

func (f *recordFixture) seedStandardAccounts() {
	f.accounts.seed("user-1", account.Account{ID: "cash-id", Name: "Cash", Type: "asset"})
	f.accounts.seed("user-1", account.Account{ID: "groceries-id", Name: "Groceries", Type: "expense"})
}

func mustDecimal(t *testing.T, value string) valueobject.Decimal {
	t.Helper()

	decimal, err := valueobject.NewDecimal(value)
	if err != nil {
		t.Fatalf("new decimal %q: %v", value, err)
	}
	return decimal
}

func standardRequest(t *testing.T) RecordTransactionRequest {
	t.Helper()

	return RecordTransactionRequest{
		UserID:         "user-1",
		Description:    "Weekly groceries",
		OccurredAt:     "2026-11-20T09:41:00+08:00",
		IdempotencyKey: "key-1",
		Postings: []RecordTransactionPosting{
			{AccountID: "cash-id", Amount: mustDecimal(t, "-1250.00")},
			{AccountID: "groceries-id", Amount: mustDecimal(t, "1250.00")},
		},
	}
}
