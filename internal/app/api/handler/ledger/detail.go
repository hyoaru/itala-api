package api

import (
	"net/http"
	"time"

	req "github.com/hyoaru/itala-api/internal/app/api/request"
	res "github.com/hyoaru/itala-api/internal/app/api/response"
	identity "github.com/hyoaru/itala-api/internal/features/identity"
	"github.com/hyoaru/itala-api/internal/features/ledger"
)

type detailQuery struct {
	OccurredAt string `schema:"occurred_at" validate:"required"`
}

type detailPostingResponse struct {
	ID        string                  `json:"id"`
	AccountID string                  `json:"account_id"`
	Account   *displayAccountResponse `json:"account,omitempty"`
	Amount    string                  `json:"amount"`
}

type detailResponse struct {
	ID                      string                  `json:"id"`
	Description             string                  `json:"description"`
	OccurredAt              time.Time               `json:"occurred_at"`
	CreatedAt               time.Time               `json:"created_at"`
	ReversedAt              *time.Time              `json:"reversed_at,omitempty"`
	ReversedByTransactionID string                  `json:"reversed_by_transaction_id,omitempty"`
	ReversedByOccurredAt    *time.Time              `json:"reversed_by_occurred_at,omitempty"`
	ReversesTransactionID   string                  `json:"reverses_transaction_id,omitempty"`
	ReversesOccurredAt      *time.Time              `json:"reverses_occurred_at,omitempty"`
	Postings                []detailPostingResponse `json:"postings"`
}

func (h *LedgerHandler) Detail(w http.ResponseWriter, r *http.Request) {
	user := identity.UserFromContext(r.Context())

	var query detailQuery
	if err := req.DecodeQuery(r, &query); err != nil {
		res.WriteError(w, "INVALID_REQUEST", "occurred_at is required", http.StatusBadRequest)
		return
	}

	result, err := h.GetTransaction.Execute(r.Context(), ledger.GetTransactionRequest{
		UserID:     user.ID,
		ID:         r.PathValue("id"),
		OccurredAt: query.OccurredAt,
	})
	if err != nil {
		writeDetailError(w, err)
		return
	}

	postings := make([]detailPostingResponse, 0, len(result.Postings))
	for _, item := range result.Postings {
		posting := item.Posting
		postings = append(postings, detailPostingResponse{
			ID:        posting.ID,
			AccountID: posting.AccountID,
			Account:   newDisplayAccountResponse(item.Account),
			Amount:    posting.Amount.String(),
		})
	}

	res.WriteJSON(w, http.StatusOK, detailResponse{
		ID:                      result.Transaction.ID,
		Description:             result.Transaction.Description,
		OccurredAt:              result.Transaction.OccurredAt,
		CreatedAt:               result.Transaction.CreatedAt,
		ReversedAt:              result.Transaction.ReversedAt,
		ReversedByTransactionID: result.Transaction.ReversedByTransactionID,
		ReversedByOccurredAt:    result.Transaction.ReversedByOccurredAt,
		ReversesTransactionID:   result.Transaction.ReversesTransactionID,
		ReversesOccurredAt:      result.Transaction.ReversesOccurredAt,
		Postings:                postings,
	})
}
