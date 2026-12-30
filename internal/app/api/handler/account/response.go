package api

import (
	"errors"
	"net/http"
	"time"

	res "github.com/hyoaru/itala-api/internal/app/api/response"
	"github.com/hyoaru/itala-api/internal/features/account"
)

type accountResponse struct {
	ID        string              `json:"id"`
	Name      string              `json:"name"`
	Type      account.AccountType `json:"type"`
	Icon      account.AccountIcon `json:"icon,omitempty"`
	CreatedAt time.Time           `json:"created_at"`
	UpdatedAt time.Time           `json:"updated_at"`
}

func newAccountResponse(account account.Account) accountResponse {
	return accountResponse{
		ID:        account.ID,
		Name:      account.Name,
		Type:      account.Type,
		Icon:      account.Icon,
		CreatedAt: account.CreatedAt,
		UpdatedAt: account.UpdatedAt,
	}
}

func writeAccountError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, account.ErrInvalidAccountName),
		errors.Is(err, account.ErrInvalidAccountType),
		errors.Is(err, account.ErrInvalidAccountIcon),
		errors.Is(err, account.ErrInvalidAccountUpdate):
		res.WriteError(w, "INVALID_REQUEST", "invalid request body", http.StatusBadRequest)
	case errors.Is(err, account.ErrAccountExists):
		res.WriteError(w, "RESOURCE_CONFLICT", "account already exists", http.StatusConflict)
	case errors.Is(err, account.ErrAccountNotFound), errors.Is(err, account.ErrAccountDeleted):
		res.WriteError(w, "RESOURCE_NOT_FOUND", "account not found", http.StatusNotFound)
	default:
		res.WriteError(w, "INTERNAL_SERVER_ERROR", "internal server error", http.StatusInternalServerError)
	}
}
