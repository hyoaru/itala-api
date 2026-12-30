package api

import (
	"net/http"
	"os"

	handler "github.com/hyoaru/itala-api/internal/app/api/handler"
	account "github.com/hyoaru/itala-api/internal/features/account"
	identity "github.com/hyoaru/itala-api/internal/features/identity"
	"github.com/hyoaru/itala-api/internal/features/ledger"
	"github.com/hyoaru/itala-api/internal/shared/infrastructure/external/dynamodbclient"
)

type App struct{ Handler http.Handler }

func New() *App {
	dynamodbTableName := os.Getenv("DYNAMODB_TABLE_NAME")
	dynamodbClient := dynamodbclient.NewSDKDynamoDBClient()

	identityProvider := identity.NewCognitoIdentityProvider(os.Getenv("AWS_REGION"), os.Getenv("COGNITO_USER_POOL_ID"))
	accountRepository := account.NewDynamoDBAccountRepository(dynamodbClient, dynamodbTableName)
	ledgerTransactionRepository := ledger.NewDynamoDBTransactionRepository(dynamodbClient, dynamodbTableName)
	ledgerBalanceRepository := ledger.NewDynamoDBBalanceRepository(dynamodbClient, dynamodbTableName)
	ledgerUnitOfWork := ledger.NewDynamoDBLedgerUnitOfWork(dynamodbClient, dynamodbTableName)

	accountHandler := &handler.AccountHandler{
		CreateAccount: account.NewCreateAccount(accountRepository),
		ListAccounts:  account.NewListAccounts(accountRepository),
		GetAccount:    account.NewGetAccount(accountRepository),
		UpdateAccount: account.NewUpdateAccount(accountRepository),
		DeleteAccount: account.NewDeleteAccount(accountRepository),
	}
	ledgerHandler := &handler.LedgerHandler{
		RecordTransaction:   ledger.NewRecordTransaction(ledgerTransactionRepository, ledgerUnitOfWork, accountRepository),
		ReverseTransaction:  ledger.NewReverseTransaction(ledgerTransactionRepository, ledgerUnitOfWork, accountRepository),
		GetTransaction:      ledger.NewGetTransaction(ledgerTransactionRepository, accountRepository),
		ListActivity:        ledger.NewListActivity(ledgerTransactionRepository, accountRepository),
		ListReversedEntries: ledger.NewListReversedEntries(ledgerTransactionRepository, accountRepository),
		GetAccountStatement: ledger.NewGetAccountStatement(ledgerTransactionRepository, accountRepository),
		GetDashboard:        ledger.NewGetDashboard(accountRepository, ledgerBalanceRepository),
	}

	router := NewRouter(identityProvider, *accountHandler, *ledgerHandler)

	return &App{Handler: router}
}
