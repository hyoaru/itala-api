package api

import (
	"github.com/hyoaru/itala-api/internal/features/ledger"
	"github.com/hyoaru/itala-api/internal/shared/application/usecase"
)

type LedgerHandler struct {
	RecordTransaction   usecase.UseCase[ledger.RecordTransactionRequest, ledger.RecordTransactionResponse]
	ReverseTransaction  usecase.UseCase[ledger.ReverseTransactionRequest, ledger.ReverseTransactionResponse]
	GetTransaction      usecase.UseCase[ledger.GetTransactionRequest, ledger.GetTransactionResponse]
	ListActivity        usecase.UseCase[ledger.ListActivityRequest, ledger.ListActivityResponse]
	GetAccountStatement usecase.UseCase[ledger.GetAccountStatementRequest, ledger.GetAccountStatementResponse]
	GetDashboard        usecase.UseCase[ledger.GetDashboardRequest, ledger.GetDashboardResponse]
}
