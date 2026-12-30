package account

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	accountrepository "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

type CreateAccountRequest struct {
	UserID string
	Name   string
	Type   string
	Icon   string
}

type CreateAccountResponse entity.Account

type CreateAccount struct {
	accountRepository accountrepository.AccountRepository
}

func NewCreateAccount(accountRepository accountrepository.AccountRepository) *CreateAccount {
	return &CreateAccount{accountRepository: accountRepository}
}

func (u *CreateAccount) Execute(ctx context.Context, request CreateAccountRequest) (CreateAccountResponse, error) {
	name := strings.TrimSpace(request.Name)
	if name == "" {
		return CreateAccountResponse{}, entity.ErrInvalidAccountName
	}

	accountType, err := entity.ParseAccountType(request.Type)
	if err != nil {
		return CreateAccountResponse{}, err
	}

	icon, err := entity.ParseAccountIcon(request.Icon)
	if err != nil {
		return CreateAccountResponse{}, err
	}

	id := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()

	account := entity.Account{
		ID:        id.String(),
		Name:      name,
		Type:      accountType,
		Icon:      icon,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := u.accountRepository.Create(ctx, request.UserID, account); err != nil {
		return CreateAccountResponse{}, err
	}

	return CreateAccountResponse(account), nil
}
