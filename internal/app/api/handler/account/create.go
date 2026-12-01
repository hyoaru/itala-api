package api

import (
	"errors"
	"net/http"

	req "github.com/hyoaru/itala-api/internal/app/api/request"
	res "github.com/hyoaru/itala-api/internal/app/api/response"
	"github.com/hyoaru/itala-api/internal/features/account"
	identity "github.com/hyoaru/itala-api/internal/features/identity"
)

type createAccountRequest struct {
	Name string `json:"name" validate:"required"`
	Type string `json:"type" validate:"required,oneof=asset liability income expense"`
}

func (h *AccountHandler) Create(w http.ResponseWriter, r *http.Request) {
	user := identity.UserFromContext(r.Context())

	var request createAccountRequest
	if err := req.DecodeJSON(r, &request); err != nil {
		res.WriteError(w, "INVALID_REQUEST", "invalid request body", http.StatusBadRequest)
		return
	}

	result, err := h.CreateAccount.Execute(r.Context(), account.CreateAccountRequest{
		UserID: user.ID,
		Name:   request.Name,
		Type:   request.Type,
	})
	if err != nil {
		switch {
		case errors.Is(err, account.ErrInvalidName), errors.Is(err, account.ErrInvalidAccountType):
			res.WriteError(w, "INVALID_REQUEST", "invalid request body", http.StatusBadRequest)
		case errors.Is(err, account.ErrAccountExists):
			res.WriteError(w, "RESOURCE_CONFLICT", "account name already exists", http.StatusConflict)
		default:
			res.WriteError(w, "INTERNAL_SERVER_ERROR", "internal server error", http.StatusInternalServerError)
		}
		return
	}

	res.WriteJSON(w, http.StatusCreated, newAccountResponse(account.Account(result)))
}
