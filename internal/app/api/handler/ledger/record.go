package api

import (
	"net/http"
	"time"

	req "github.com/hyoaru/itala-api/internal/app/api/request"
	res "github.com/hyoaru/itala-api/internal/app/api/response"
	identity "github.com/hyoaru/itala-api/internal/features/identity"
	"github.com/hyoaru/itala-api/internal/features/ledger"
	"github.com/hyoaru/itala-api/internal/shared/domain/valueobject"
)

type recordTransactionPostingRequest struct {
	AccountID string `json:"account_id"`
	Amount    string `json:"amount"`
}

type recordTransactionRequest struct {
	Description string                            `json:"description"`
	OccurredAt  string                            `json:"occurred_at"`
	Postings    []recordTransactionPostingRequest `json:"postings"`
}

type recordTransactionResponse struct {
	ID                  string             `json:"id"`
	Description         string             `json:"description"`
	OccurredAt          time.Time          `json:"occurred_at"`
	DisplayAmount       string             `json:"display_amount"`
	DisplayAccountID    string             `json:"display_account_id"`
	DisplayKind         ledger.DisplayKind `json:"display_kind"`
	DisplayAccountCount int                `json:"display_account_count"`
}

func (h *LedgerHandler) Record(w http.ResponseWriter, r *http.Request) {
	user := identity.UserFromContext(r.Context())

	idempotencyKey := r.Header.Get("Idempotency-Key")
	if idempotencyKey == "" {
		res.WriteError(w, "INVALID_REQUEST", "Idempotency-Key header is required", http.StatusBadRequest)
		return
	}

	var request recordTransactionRequest
	if err := req.DecodeJSONStrict(r, &request); err != nil {
		res.WriteError(w, "INVALID_REQUEST", "invalid request body", http.StatusBadRequest)
		return
	}

	if len(request.Postings) < ledger.MinPostings || len(request.Postings) > ledger.MaxPostings {
		res.WriteError(w, "INVALID_REQUEST", "invalid request body", http.StatusBadRequest)
		return
	}

	postings := make([]ledger.RecordTransactionPosting, 0, len(request.Postings))
	for _, posting := range request.Postings {
		amount, err := valueobject.NewDecimal(posting.Amount)
		if err != nil {
			res.WriteError(w, "INVALID_REQUEST", "invalid request body", http.StatusBadRequest)
			return
		}
		postings = append(postings, ledger.RecordTransactionPosting{
			AccountID: posting.AccountID,
			Amount:    amount,
		})
	}

	result, err := h.RecordTransaction.Execute(r.Context(), ledger.RecordTransactionRequest{
		UserID:         user.ID,
		Description:    request.Description,
		OccurredAt:     request.OccurredAt,
		Postings:       postings,
		IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		writeRecordTransactionError(w, err)
		return
	}

	res.WriteJSON(w, http.StatusCreated, recordTransactionResponse{
		ID:                  result.ID,
		Description:         result.Description,
		OccurredAt:          result.OccurredAt,
		DisplayAmount:       result.DisplayAmount.String(),
		DisplayAccountID:    result.DisplayAccountID,
		DisplayKind:         result.DisplayKind,
		DisplayAccountCount: result.DisplayAccountCount,
	})
}
