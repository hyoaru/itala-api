package api

import (
	"net/http"

	res "github.com/hyoaru/itala-api/internal/app/api/response"
	"github.com/hyoaru/itala-api/internal/features/account"
	identity "github.com/hyoaru/itala-api/internal/features/identity"
)

func (h *AccountHandler) Get(w http.ResponseWriter, r *http.Request) {
	user := identity.UserFromContext(r.Context())

	useCaseRequest := account.GetAccountRequest{
		UserID: user.ID,
		ID:     r.PathValue("id"),
	}

	entity, err := h.GetAccount.Execute(r.Context(), useCaseRequest)
	if err != nil {
		writeAccountError(w, err)
		return
	}

	res.WriteJSON(w, http.StatusOK, newAccountResponse(account.Account(entity)))
}
