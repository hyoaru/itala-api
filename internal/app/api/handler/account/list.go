package api

import (
	"net/http"

	req "github.com/hyoaru/itala-api/internal/app/api/request"
	res "github.com/hyoaru/itala-api/internal/app/api/response"
	"github.com/hyoaru/itala-api/internal/features/account"
	identity "github.com/hyoaru/itala-api/internal/features/identity"
)

type listAccountsRequest struct {
	Limit  int32   `schema:"limit" validate:"omitempty,min=1,max=40"`
	Cursor *string `schema:"cursor"`
}

type listAccountsResponse struct {
	Items      []accountResponse `json:"items"`
	NextCursor *string           `json:"next_cursor"`
}

func (h *AccountHandler) List(w http.ResponseWriter, r *http.Request) {
	var request listAccountsRequest
	if err := req.DecodeQuery(r, &request); err != nil {
		res.WriteError(w, "INVALID_REQUEST", "invalid request query", http.StatusBadRequest)
		return
	}

	user := identity.UserFromContext(r.Context())

	limit := request.Limit
	if limit == 0 {
		limit = 40
	}

	useCaseRequest := account.ListAccountsRequest{
		UserID: user.ID,
		Limit:  limit,
		Cursor: request.Cursor,
	}

	useCaseResponse, err := h.ListAccounts.Execute(r.Context(), useCaseRequest)
	if err != nil {
		res.WriteError(w, "INTERNAL_SERVER_ERROR", "internal server error", http.StatusInternalServerError)
		return
	}

	responseItems := make([]accountResponse, 0, len(useCaseResponse.Accounts))
	for _, item := range useCaseResponse.Accounts {
		responseItems = append(responseItems, newAccountResponse(item))
	}

	res.WriteJSON(w, http.StatusOK, listAccountsResponse{
		Items:      responseItems,
		NextCursor: useCaseResponse.NextCursor,
	})
}
