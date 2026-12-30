package ledger

import (
	account "github.com/hyoaru/itala-api/internal/features/account"
	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	ledgerusecase "github.com/hyoaru/itala-api/internal/features/ledger/application/usecase"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
	ledgerrepositoryadapter "github.com/hyoaru/itala-api/internal/features/ledger/infrastructure/adapter/ledgerrepository"
	"github.com/hyoaru/itala-api/internal/shared/application/usecase"
	"github.com/hyoaru/itala-api/internal/shared/infrastructure/external/dynamodbclient"
)

type Transaction = entity.Transaction
type Posting = entity.Posting
type Balance = entity.Balance
type TransactionSummary = entity.TransactionSummary
type AccountStatementEntry = entity.AccountStatementEntry
type ReversedEntry = entity.ReversedEntry
type ReversedRow = entity.ReversedRow
type DisplayAccount = entity.DisplayAccount
type DisplayKind = entity.DisplayKind

const (
	MinPostings = entity.MinPostings
	MaxPostings = entity.MaxPostings
)

type TransactionRepository = port.TransactionRepository
type BalanceRepository = port.BalanceRepository
type LedgerUnitOfWork = port.LedgerUnitOfWork
type IdempotencyRecord = port.IdempotencyRecord
type LedgerPlan = port.LedgerPlan
type ReversalPlan = port.ReversalPlan
type TransactionDetail = port.TransactionDetail
type TransactionSummaryQuery = port.TransactionSummaryQuery
type TransactionSummaryPage = port.TransactionSummaryPage
type StatementEntryQuery = port.StatementEntryQuery
type StatementEntryPage = port.StatementEntryPage
type ReversedEntryQuery = port.ReversedEntryQuery
type ReversedEntryPage = port.ReversedEntryPage

var (
	ErrTransactionNotFound        = port.ErrTransactionNotFound
	ErrTransactionAlreadyReversed = port.ErrTransactionAlreadyReversed
	ErrIdempotencyNotFound        = port.ErrIdempotencyNotFound
	ErrIdempotencyMismatch        = port.ErrIdempotencyMismatch
	ErrConditionFailed            = port.ErrConditionFailed
	ErrBalanceNotFound            = port.ErrBalanceNotFound
	ErrInvalidCursor              = port.ErrInvalidCursor

	ErrInvalidDescription    = entity.ErrInvalidDescription
	ErrInvalidOccurredAt     = entity.ErrInvalidOccurredAt
	ErrInvalidPostingCount   = entity.ErrInvalidPostingCount
	ErrInvalidPostingAccount = entity.ErrInvalidPostingAccount
	ErrInvalidPostingAmount  = entity.ErrInvalidPostingAmount
	ErrInvalidPostingSum     = entity.ErrInvalidPostingSum
	ErrInvalidIdempotencyKey = entity.ErrInvalidIdempotencyKey
	ErrInvalidLimit          = entity.ErrInvalidLimit
)

func NewDynamoDBTransactionRepository(client dynamodbclient.DynamoDBClient, tableName string) TransactionRepository {
	repository := ledgerrepositoryadapter.NewDynamoDBTransactionRepository(client, tableName)
	return ledgerrepositoryadapter.NewDecoratedTransactionRepository(repository)
}

func NewDynamoDBBalanceRepository(client dynamodbclient.DynamoDBClient, tableName string) BalanceRepository {
	repository := ledgerrepositoryadapter.NewDynamoDBBalanceRepository(client, tableName)
	return ledgerrepositoryadapter.NewDecoratedBalanceRepository(repository)
}

func NewDynamoDBLedgerUnitOfWork(client dynamodbclient.DynamoDBClient, tableName string) LedgerUnitOfWork {
	unitOfWork := ledgerrepositoryadapter.NewDynamoDBUnitOfWork(client, tableName)
	return ledgerrepositoryadapter.NewDecoratedUnitOfWork(unitOfWork)
}

type (
	RecordTransactionPosting  = ledgerusecase.RecordTransactionPosting
	RecordTransactionRequest  = ledgerusecase.RecordTransactionRequest
	RecordTransactionResponse = ledgerusecase.RecordTransactionResponse
)

func NewRecordTransaction(
	transactionRepository TransactionRepository,
	unitOfWork LedgerUnitOfWork,
	accountRepository account.AccountRepository,
) usecase.UseCase[RecordTransactionRequest, RecordTransactionResponse] {
	return ledgerusecase.NewRecordTransaction(transactionRepository, unitOfWork, accountRepository)
}

type (
	GetTransactionRequest  = ledgerusecase.GetTransactionRequest
	GetTransactionResponse = ledgerusecase.GetTransactionResponse
)

func NewGetTransaction(
	transactionRepository TransactionRepository,
	accountRepository account.AccountRepository,
) usecase.UseCase[GetTransactionRequest, GetTransactionResponse] {
	return ledgerusecase.NewGetTransaction(transactionRepository, accountRepository)
}

type (
	ReverseTransactionRequest  = ledgerusecase.ReverseTransactionRequest
	ReverseTransactionResponse = ledgerusecase.ReverseTransactionResponse
)

func NewReverseTransaction(
	transactionRepository TransactionRepository,
	unitOfWork LedgerUnitOfWork,
	accountRepository account.AccountRepository,
) usecase.UseCase[ReverseTransactionRequest, ReverseTransactionResponse] {
	return ledgerusecase.NewReverseTransaction(transactionRepository, unitOfWork, accountRepository)
}

type (
	ListActivityRequest  = ledgerusecase.ListActivityRequest
	ListActivityResponse = ledgerusecase.ListActivityResponse
)

func NewListActivity(
	transactionRepository TransactionRepository,
	accountRepository account.AccountRepository,
) usecase.UseCase[ListActivityRequest, ListActivityResponse] {
	return ledgerusecase.NewListActivity(transactionRepository, accountRepository)
}

type (
	ListReversedEntriesRequest  = ledgerusecase.ListReversedEntriesRequest
	ListReversedEntriesResponse = ledgerusecase.ListReversedEntriesResponse
)

func NewListReversedEntries(
	transactionRepository TransactionRepository,
	accountRepository account.AccountRepository,
) usecase.UseCase[ListReversedEntriesRequest, ListReversedEntriesResponse] {
	return ledgerusecase.NewListReversedEntries(transactionRepository, accountRepository)
}

type (
	GetAccountStatementRequest  = ledgerusecase.GetAccountStatementRequest
	GetAccountStatementResponse = ledgerusecase.GetAccountStatementResponse
)

func NewGetAccountStatement(
	transactionRepository TransactionRepository,
	accountRepository account.AccountRepository,
) usecase.UseCase[GetAccountStatementRequest, GetAccountStatementResponse] {
	return ledgerusecase.NewGetAccountStatement(transactionRepository, accountRepository)
}

type (
	DashboardItem        = ledgerusecase.DashboardItem
	GetDashboardRequest  = ledgerusecase.GetDashboardRequest
	GetDashboardResponse = ledgerusecase.GetDashboardResponse
)

func NewGetDashboard(
	accountRepository account.AccountRepository,
	balanceRepository BalanceRepository,
) usecase.UseCase[GetDashboardRequest, GetDashboardResponse] {
	return ledgerusecase.NewGetDashboard(accountRepository, balanceRepository)
}
