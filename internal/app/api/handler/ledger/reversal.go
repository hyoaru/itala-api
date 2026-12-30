package api

import (
	"net/http"

	req "github.com/hyoaru/itala-api/internal/app/api/request"
	res "github.com/hyoaru/itala-api/internal/app/api/response"
	identity "github.com/hyoaru/itala-api/internal/features/identity"
	"github.com/hyoaru/itala-api/internal/features/ledger"
)

type reversalQuery struct {
	OccurredAt string `schema:"occurred_at" validate:"required"`
}

type reversalRequest struct {
	OccurredAt string `json:"occurred_at" validate:"required"`
}

type reversalResponse struct {
	ID string `json:"id"`
}

func (h *LedgerHandler) Reversal(w http.ResponseWriter, r *http.Request) {
	user := identity.UserFromContext(r.Context())

	var query reversalQuery
	if err := req.DecodeQuery(r, &query); err != nil {
		res.WriteError(w, "INVALID_REQUEST", "occurred_at query parameter is required", http.StatusBadRequest)
		return
	}

	var request reversalRequest
	if err := req.DecodeJSONStrict(r, &request); err != nil {
		res.WriteError(w, "INVALID_REQUEST", "invalid request body", http.StatusBadRequest)
		return
	}

	result, err := h.ReverseTransaction.Execute(r.Context(), ledger.ReverseTransactionRequest{
		UserID:             user.ID,
		ID:                 r.PathValue("id"),
		OriginalOccurredAt: query.OccurredAt,
		OccurredAt:         request.OccurredAt,
	})
	if err != nil {
		writeReversalError(w, err)
		return
	}

	res.WriteJSON(w, http.StatusCreated, reversalResponse{ID: result.ID})
}
