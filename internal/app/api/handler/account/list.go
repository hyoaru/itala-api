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
	Name   *string `schema:"name"`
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

	result, err := h.ListAccounts.Execute(r.Context(), account.ListAccountsRequest{
		UserID: user.ID,
		Limit:  limit,
		Name:   request.Name,
		Cursor: request.Cursor,
	})
	if err != nil {
		res.WriteError(w, "INTERNAL_SERVER_ERROR", "internal server error", http.StatusInternalServerError)
		return
	}

	items := make([]accountResponse, 0, len(result.Accounts))
	for _, item := range result.Accounts {
		items = append(items, newAccountResponse(item))
	}

	res.WriteJSON(w, http.StatusOK, listAccountsResponse{Items: items, NextCursor: result.NextCursor})
}
