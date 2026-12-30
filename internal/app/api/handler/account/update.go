package api

import (
	"encoding/json"
	"net/http"

	req "github.com/hyoaru/itala-api/internal/app/api/request"
	res "github.com/hyoaru/itala-api/internal/app/api/response"
	"github.com/hyoaru/itala-api/internal/features/account"
	identity "github.com/hyoaru/itala-api/internal/features/identity"
)

type updateAccountRequest struct {
	Name *string         `json:"name"`
	Icon json.RawMessage `json:"icon"`
}

func (h *AccountHandler) Update(w http.ResponseWriter, r *http.Request) {
	user := identity.UserFromContext(r.Context())
	id := r.PathValue("id")

	var request updateAccountRequest
	if err := req.DecodeJSONStrict(r, &request); err != nil {
		res.WriteError(w, "INVALID_REQUEST", "invalid request body", http.StatusBadRequest)
		return
	}

	useCaseRequest := account.UpdateAccountRequest{
		UserID: user.ID,
		ID:     id,
		Name:   request.Name,
	}

	if len(request.Icon) > 0 {
		icon := ""
		if string(request.Icon) != "null" {
			if err := json.Unmarshal(request.Icon, &icon); err != nil {
				res.WriteError(w, "INVALID_REQUEST", "invalid request body", http.StatusBadRequest)
				return
			}
		}
		useCaseRequest.Icon = &icon
	}

	entity, err := h.UpdateAccount.Execute(r.Context(), useCaseRequest)
	if err != nil {
		writeAccountError(w, err)
		return
	}

	res.WriteJSON(w, http.StatusOK, newAccountResponse(account.Account(entity)))
}
