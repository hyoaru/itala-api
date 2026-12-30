package api

import (
	"errors"
	"net/http"

	res "github.com/hyoaru/itala-api/internal/app/api/response"
	account "github.com/hyoaru/itala-api/internal/features/account"
	"github.com/hyoaru/itala-api/internal/features/ledger"
)

type displayAccountResponse struct {
	ID   string              `json:"id"`
	Name string              `json:"name"`
	Type account.AccountType `json:"type"`
	Icon account.AccountIcon `json:"icon,omitempty"`
}

func newDisplayAccountResponse(displayAccount *ledger.DisplayAccount) *displayAccountResponse {
	if displayAccount == nil {
		return nil
	}

	return &displayAccountResponse{
		ID:   displayAccount.ID,
		Name: displayAccount.Name,
		Type: displayAccount.Type,
		Icon: displayAccount.Icon,
	}
}

func writeRecordTransactionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ledger.ErrInvalidDescription),
		errors.Is(err, ledger.ErrInvalidOccurredAt),
		errors.Is(err, ledger.ErrInvalidPostingCount),
		errors.Is(err, ledger.ErrInvalidPostingAccount),
		errors.Is(err, ledger.ErrInvalidPostingAmount),
		errors.Is(err, ledger.ErrInvalidPostingSum),
		errors.Is(err, ledger.ErrInvalidIdempotencyKey),
		errors.Is(err, account.ErrAccountNotFound),
		errors.Is(err, account.ErrAccountDeleted):
		res.WriteError(w, "INVALID_REQUEST", "invalid request body", http.StatusBadRequest)
	case errors.Is(err, ledger.ErrIdempotencyMismatch), errors.Is(err, ledger.ErrConditionFailed):
		res.WriteError(w, "RESOURCE_CONFLICT", "transaction conflict", http.StatusConflict)
	default:
		res.WriteError(w, "INTERNAL_SERVER_ERROR", "internal server error", http.StatusInternalServerError)
	}
}

func writeReversalError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ledger.ErrInvalidOccurredAt):
		res.WriteError(w, "INVALID_REQUEST", "occurred_at must be an ISO 8601 date-time", http.StatusBadRequest)
	case errors.Is(err, ledger.ErrTransactionNotFound):
		res.WriteError(w, "RESOURCE_NOT_FOUND", "transaction not found", http.StatusNotFound)
	case errors.Is(err, account.ErrAccountNotFound), errors.Is(err, account.ErrAccountDeleted):
		res.WriteError(w, "RESOURCE_NOT_FOUND", "account not found", http.StatusNotFound)
	case errors.Is(err, ledger.ErrTransactionAlreadyReversed), errors.Is(err, ledger.ErrConditionFailed):
		res.WriteError(w, "RESOURCE_CONFLICT", "transaction already reversed", http.StatusConflict)
	default:
		res.WriteError(w, "INTERNAL_SERVER_ERROR", "internal server error", http.StatusInternalServerError)
	}
}

func writeDetailError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ledger.ErrInvalidOccurredAt):
		res.WriteError(w, "INVALID_REQUEST", "occurred_at must be an ISO 8601 date-time", http.StatusBadRequest)
	case errors.Is(err, ledger.ErrTransactionNotFound):
		res.WriteError(w, "RESOURCE_NOT_FOUND", "transaction not found", http.StatusNotFound)
	default:
		res.WriteError(w, "INTERNAL_SERVER_ERROR", "internal server error", http.StatusInternalServerError)
	}
}

func writeActivityError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ledger.ErrInvalidCursor):
		res.WriteError(w, "INVALID_REQUEST", "invalid cursor", http.StatusBadRequest)
	case errors.Is(err, ledger.ErrInvalidLimit):
		res.WriteError(w, "INVALID_REQUEST", "limit must be between 1 and 40", http.StatusBadRequest)
	default:
		res.WriteError(w, "INTERNAL_SERVER_ERROR", "internal server error", http.StatusInternalServerError)
	}
}

func writeStatementError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ledger.ErrInvalidCursor):
		res.WriteError(w, "INVALID_REQUEST", "invalid cursor", http.StatusBadRequest)
	case errors.Is(err, ledger.ErrInvalidLimit):
		res.WriteError(w, "INVALID_REQUEST", "limit must be between 1 and 40", http.StatusBadRequest)
	case errors.Is(err, account.ErrAccountNotFound), errors.Is(err, account.ErrAccountDeleted):
		res.WriteError(w, "RESOURCE_NOT_FOUND", "account not found", http.StatusNotFound)
	default:
		res.WriteError(w, "INTERNAL_SERVER_ERROR", "internal server error", http.StatusInternalServerError)
	}
}

func writeDashboardError(w http.ResponseWriter, err error) {
	res.WriteError(w, "INTERNAL_SERVER_ERROR", "internal server error", http.StatusInternalServerError)
}
