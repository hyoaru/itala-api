package api

import (
	"time"

	"github.com/hyoaru/itala-api/internal/features/account"
	"github.com/hyoaru/itala-api/internal/shared/application/usecase"
)

type AccountHandler struct {
	CreateAccount usecase.UseCase[account.CreateAccountRequest, account.CreateAccountResponse]
	ListAccounts  usecase.UseCase[account.ListAccountsRequest, account.ListAccountsResponse]
	GetAccount    usecase.UseCase[account.GetAccountRequest, account.GetAccountResponse]
	RenameAccount usecase.UseCase[account.RenameAccountRequest, account.RenameAccountResponse]
	DeleteAccount usecase.UseCase[account.DeleteAccountRequest, account.DeleteAccountResponse]
}

type accountResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func newAccountResponse(account account.Account) accountResponse {
	return accountResponse{
		ID:        account.ID,
		Name:      account.Name,
		Type:      account.Type.String(),
		CreatedAt: account.CreatedAt,
		UpdatedAt: account.UpdatedAt,
	}
}
