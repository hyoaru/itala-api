package api

import (
	account "github.com/hyoaru/itala-api/internal/app/api/handler/account"
	ledger "github.com/hyoaru/itala-api/internal/app/api/handler/ledger"
)

type (
	AccountHandler = account.AccountHandler
	LedgerHandler  = ledger.LedgerHandler
)
