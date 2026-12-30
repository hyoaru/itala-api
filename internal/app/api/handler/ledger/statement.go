package api

import (
	"net/http"
	"time"

	req "github.com/hyoaru/itala-api/internal/app/api/request"
	res "github.com/hyoaru/itala-api/internal/app/api/response"
	identity "github.com/hyoaru/itala-api/internal/features/identity"
	"github.com/hyoaru/itala-api/internal/features/ledger"
)

type statementQuery struct {
	Limit  int32   `schema:"limit"`
	Cursor *string `schema:"cursor"`
}

type statementEntryResponse struct {
	ID                    string                  `json:"id"`
	TransactionID         string                  `json:"transaction_id"`
	AccountID             string                  `json:"account_id"`
	Account               *displayAccountResponse `json:"account,omitempty"`
	Amount                string                  `json:"amount"`
	Description           string                  `json:"description"`
	TransactionOccurredAt time.Time               `json:"transaction_occurred_at"`
}

type statementResponse struct {
	Items      []statementEntryResponse `json:"items"`
	NextCursor *string                  `json:"next_cursor"`
}

func (h *LedgerHandler) Statement(w http.ResponseWriter, r *http.Request) {
	var query statementQuery
	if err := req.DecodeQuery(r, &query); err != nil {
		res.WriteError(w, "INVALID_REQUEST", "invalid request query", http.StatusBadRequest)
		return
	}

	limit := int32(40)
	if r.URL.Query().Has("limit") {
		limit = query.Limit
	}

	user := identity.UserFromContext(r.Context())
	result, err := h.GetAccountStatement.Execute(r.Context(), ledger.GetAccountStatementRequest{
		UserID:    user.ID,
		AccountID: r.PathValue("id"),
		Limit:     limit,
		Cursor:    query.Cursor,
	})
	if err != nil {
		writeStatementError(w, err)
		return
	}

	items := make([]statementEntryResponse, 0, len(result.Items))
	for _, item := range result.Items {
		entry := item.Entry
		items = append(items, statementEntryResponse{
			ID:                    entry.ID,
			TransactionID:         entry.TransactionID,
			AccountID:             entry.AccountID,
			Account:               newDisplayAccountResponse(item.Account),
			Amount:                entry.Amount.String(),
			Description:           entry.Description,
			TransactionOccurredAt: entry.TransactionOccurredAt,
		})
	}

	res.WriteJSON(w, http.StatusOK, statementResponse{
		Items:      items,
		NextCursor: result.NextCursor,
	})
}
