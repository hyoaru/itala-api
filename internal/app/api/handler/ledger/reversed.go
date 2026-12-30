package api

import (
	"net/http"
	"time"

	req "github.com/hyoaru/itala-api/internal/app/api/request"
	res "github.com/hyoaru/itala-api/internal/app/api/response"
	identity "github.com/hyoaru/itala-api/internal/features/identity"
	"github.com/hyoaru/itala-api/internal/features/ledger"
)

type reversedQuery struct {
	Limit  int32   `schema:"limit"`
	Cursor *string `schema:"cursor"`
}

type reversedRowResponse struct {
	ID                      string                  `json:"id"`
	TransactionID           string                  `json:"transaction_id"`
	Description             string                  `json:"description"`
	OccurredAt              time.Time               `json:"occurred_at"`
	DisplayAmount           string                  `json:"display_amount"`
	DisplayAccountID        string                  `json:"display_account_id"`
	DisplayAccount          *displayAccountResponse `json:"display_account,omitempty"`
	DisplayKind             ledger.DisplayKind      `json:"display_kind"`
	DisplayAccountCount     int                     `json:"display_account_count"`
	RowType                 string                  `json:"row_type"`
	ReversedByTransactionID string                  `json:"reversed_by_transaction_id,omitempty"`
	ReversedByOccurredAt    *time.Time              `json:"reversed_by_occurred_at,omitempty"`
	ReversesTransactionID   string                  `json:"reverses_transaction_id,omitempty"`
	ReversesOccurredAt      *time.Time              `json:"reverses_occurred_at,omitempty"`
}

type reversedResponse struct {
	Items      []reversedRowResponse `json:"items"`
	NextCursor *string               `json:"next_cursor"`
}

func (h *LedgerHandler) Reversed(w http.ResponseWriter, r *http.Request) {
	var query reversedQuery
	if err := req.DecodeQuery(r, &query); err != nil {
		res.WriteError(w, "INVALID_REQUEST", "invalid request query", http.StatusBadRequest)
		return
	}

	limit := int32(40)
	if r.URL.Query().Has("limit") {
		limit = query.Limit
	}

	user := identity.UserFromContext(r.Context())
	result, err := h.ListReversedEntries.Execute(r.Context(), ledger.ListReversedEntriesRequest{
		UserID: user.ID,
		Limit:  limit,
		Cursor: query.Cursor,
	})
	if err != nil {
		writeActivityError(w, err)
		return
	}

	items := make([]reversedRowResponse, 0, len(result.Rows))
	for _, item := range result.Rows {
		row := item.Row
		items = append(items, reversedRowResponse{
			ID:                      row.ID,
			TransactionID:           row.TransactionID,
			Description:             row.Description,
			OccurredAt:              row.OccurredAt,
			DisplayAmount:           row.DisplayAmount.String(),
			DisplayAccountID:        row.DisplayAccountID,
			DisplayAccount:          newDisplayAccountResponse(item.DisplayAccount),
			DisplayKind:             row.DisplayKind,
			DisplayAccountCount:     row.DisplayAccountCount,
			RowType:                 row.RowType,
			ReversedByTransactionID: row.ReversedByTransactionID,
			ReversedByOccurredAt:    row.ReversedByOccurredAt,
			ReversesTransactionID:   row.ReversesTransactionID,
			ReversesOccurredAt:      row.ReversesOccurredAt,
		})
	}

	res.WriteJSON(w, http.StatusOK, reversedResponse{
		Items:      items,
		NextCursor: result.NextCursor,
	})
}
