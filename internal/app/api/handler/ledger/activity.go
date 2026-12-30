package api

import (
	"net/http"
	"time"

	req "github.com/hyoaru/itala-api/internal/app/api/request"
	res "github.com/hyoaru/itala-api/internal/app/api/response"
	identity "github.com/hyoaru/itala-api/internal/features/identity"
	"github.com/hyoaru/itala-api/internal/features/ledger"
)

type activityQuery struct {
	Limit  int32   `schema:"limit"`
	Cursor *string `schema:"cursor"`
}

type activityResponseItem struct {
	ID                  string                  `json:"id"`
	TransactionID       string                  `json:"transaction_id"`
	Description         string                  `json:"description"`
	OccurredAt          time.Time               `json:"occurred_at"`
	DisplayAmount       string                  `json:"display_amount"`
	DisplayAccountID    string                  `json:"display_account_id"`
	DisplayAccount      *displayAccountResponse `json:"display_account,omitempty"`
	DisplayKind         ledger.DisplayKind      `json:"display_kind"`
	DisplayAccountCount int                     `json:"display_account_count"`
}

type activityResponse struct {
	Items      []activityResponseItem `json:"items"`
	NextCursor *string                `json:"next_cursor"`
}

func (h *LedgerHandler) Activity(w http.ResponseWriter, r *http.Request) {
	var query activityQuery
	if err := req.DecodeQuery(r, &query); err != nil {
		res.WriteError(w, "INVALID_REQUEST", "invalid request query", http.StatusBadRequest)
		return
	}

	limit := int32(40)
	if r.URL.Query().Has("limit") {
		limit = query.Limit
	}

	user := identity.UserFromContext(r.Context())
	result, err := h.ListActivity.Execute(r.Context(), ledger.ListActivityRequest{
		UserID: user.ID,
		Limit:  limit,
		Cursor: query.Cursor,
	})
	if err != nil {
		writeActivityError(w, err)
		return
	}

	items := make([]activityResponseItem, 0, len(result.Items))
	for _, item := range result.Items {
		summary := item.Summary
		items = append(items, activityResponseItem{
			ID:                  summary.ID,
			TransactionID:       summary.TransactionID,
			Description:         summary.Description,
			OccurredAt:          summary.OccurredAt,
			DisplayAmount:       summary.DisplayAmount.String(),
			DisplayAccountID:    summary.DisplayAccountID,
			DisplayAccount:      newDisplayAccountResponse(item.DisplayAccount),
			DisplayKind:         summary.DisplayKind,
			DisplayAccountCount: summary.DisplayAccountCount,
		})
	}

	res.WriteJSON(w, http.StatusOK, activityResponse{
		Items:      items,
		NextCursor: result.NextCursor,
	})
}
