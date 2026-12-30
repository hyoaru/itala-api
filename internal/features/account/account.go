package account

import (
	"context"

	accountrepositoryport "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	accountusecase "github.com/hyoaru/itala-api/internal/features/account/application/usecase"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
	accountrepositoryadapter "github.com/hyoaru/itala-api/internal/features/account/infrastructure/adapter/accountrepository"
	"github.com/hyoaru/itala-api/internal/shared/application/usecase"
	"github.com/hyoaru/itala-api/internal/shared/domain/valueobject"
	"github.com/hyoaru/itala-api/internal/shared/infrastructure/external/dynamodbclient"
)

type Account = entity.Account
type AccountType = entity.AccountType
type AccountIcon = entity.AccountIcon

type AccountRepository = accountrepositoryport.AccountRepository
type AccountQuery = accountrepositoryport.AccountQuery
type AccountPage = accountrepositoryport.AccountPage

type LegacyAccountRepository interface {
	AccountRepository
	AdjustBalance(ctx context.Context, userID string, accountID string, idempotencyKey string, delta valueobject.Decimal) error
}

var (
	ErrAccountExists   = accountrepositoryport.ErrAccountExists
	ErrAccountNotFound = accountrepositoryport.ErrAccountNotFound
	ErrAccountDeleted  = accountrepositoryport.ErrAccountDeleted

	ErrInvalidAccountName   = entity.ErrInvalidAccountName
	ErrInvalidAccountType   = entity.ErrInvalidAccountType
	ErrInvalidAccountIcon   = entity.ErrInvalidAccountIcon
	ErrInvalidAccountUpdate = entity.ErrInvalidAccountUpdate
)

func NewDynamoDBAccountRepository(client dynamodbclient.DynamoDBClient, tableName string) LegacyAccountRepository {
	r := accountrepositoryadapter.NewDynamoDBAccountRepository(client, tableName)
	return accountrepositoryadapter.NewDecoratedAccountRepository(r)
}

type (
	CreateAccountRequest  = accountusecase.CreateAccountRequest
	CreateAccountResponse = accountusecase.CreateAccountResponse
)

func NewCreateAccount(accountRepository AccountRepository) usecase.UseCase[CreateAccountRequest, CreateAccountResponse] {
	return accountusecase.NewCreateAccount(accountRepository)
}

type (
	ListAccountsRequest  = accountusecase.ListAccountsRequest
	ListAccountsResponse = accountusecase.ListAccountsResponse
)

func NewListAccounts(accountRepository AccountRepository) usecase.UseCase[ListAccountsRequest, accountusecase.ListAccountsResponse] {
	return accountusecase.NewListAccounts(accountRepository)
}

type (
	GetAccountRequest  = accountusecase.GetAccountRequest
	GetAccountResponse = accountusecase.GetAccountResponse
)

func NewGetAccount(accountRepository AccountRepository) usecase.UseCase[GetAccountRequest, GetAccountResponse] {
	return accountusecase.NewGetAccount(accountRepository)
}

type (
	UpdateAccountRequest  = accountusecase.UpdateAccountRequest
	UpdateAccountResponse = accountusecase.UpdateAccountResponse
)

func NewUpdateAccount(accountRepository AccountRepository) usecase.UseCase[UpdateAccountRequest, UpdateAccountResponse] {
	return accountusecase.NewUpdateAccount(accountRepository)
}

type (
	DeleteAccountRequest  = accountusecase.DeleteAccountRequest
	DeleteAccountResponse = accountusecase.DeleteAccountResponse
)

func NewDeleteAccount(accountRepository AccountRepository) usecase.UseCase[DeleteAccountRequest, DeleteAccountResponse] {
	return accountusecase.NewDeleteAccount(accountRepository)
}
