package api

import (
	"net/http"

	res "github.com/hyoaru/itala-api/internal/app/api/response"
	account "github.com/hyoaru/itala-api/internal/features/account"
	identity "github.com/hyoaru/itala-api/internal/features/identity"
	"github.com/hyoaru/itala-api/internal/features/ledger"
)

type dashboardResponseItem struct {
	ID      string              `json:"id"`
	Name    string              `json:"name"`
	Type    account.AccountType `json:"type"`
	Icon    account.AccountIcon `json:"icon,omitempty"`
	Balance string              `json:"balance"`
}

type dashboardResponse struct {
	Items []dashboardResponseItem `json:"items"`
}

func (h *LedgerHandler) Dashboard(w http.ResponseWriter, r *http.Request) {
	user := identity.UserFromContext(r.Context())
	result, err := h.GetDashboard.Execute(r.Context(), ledger.GetDashboardRequest{UserID: user.ID})
	if err != nil {
		writeDashboardError(w, err)
		return
	}

	items := make([]dashboardResponseItem, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, dashboardResponseItem{
			ID:      item.ID,
			Name:    item.Name,
			Type:    item.Type,
			Icon:    item.Icon,
			Balance: item.Balance.String(),
		})
	}

	res.WriteJSON(w, http.StatusOK, dashboardResponse{Items: items})
}
