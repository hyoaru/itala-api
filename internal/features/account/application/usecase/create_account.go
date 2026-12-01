package account

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	accountrepository "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

var ErrInvalidName = errors.New("invalid account name")

type CreateAccountRequest struct {
	UserID string
	Name   string
	Type   string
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
		return CreateAccountResponse{}, ErrInvalidName
	}

	accountType, err := entity.ParseAccountType(request.Type)
	if err != nil {
		return CreateAccountResponse{}, err
	}

	now := time.Now().UTC()
	account := entity.Account{
		ID:        uuid.Must(uuid.NewV7()).String(),
		Name:      name,
		Type:      accountType,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := u.accountRepository.Create(ctx, request.UserID, account); err != nil {
		return CreateAccountResponse{}, err
	}

	return CreateAccountResponse(account), nil
}
