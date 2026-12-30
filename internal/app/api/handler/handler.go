package api

import (
	account "github.com/hyoaru/itala-api/internal/app/api/handler/account"
	category "github.com/hyoaru/itala-api/internal/app/api/handler/category"
	ledger "github.com/hyoaru/itala-api/internal/app/api/handler/ledger"
	transaction "github.com/hyoaru/itala-api/internal/app/api/handler/transaction"
)

type (
	AccountHandler     = account.AccountHandler
	CategoryHandler    = category.CategoryHandler
	LedgerHandler      = ledger.LedgerHandler
	TransactionHandler = transaction.TransactionHandler
)
