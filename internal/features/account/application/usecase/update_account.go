package account

import (
	"context"
	"strings"
	"time"

	accountrepository "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

type UpdateAccountRequest struct {
	UserID string
	ID     string
	Name   *string
	Icon   *string
}

type UpdateAccountResponse entity.Account

type UpdateAccount struct {
	accountRepository accountrepository.AccountRepository
}

func NewUpdateAccount(accountRepository accountrepository.AccountRepository) *UpdateAccount {
	return &UpdateAccount{accountRepository: accountRepository}
}

func (u *UpdateAccount) Execute(ctx context.Context, request UpdateAccountRequest) (UpdateAccountResponse, error) {
	if request.Name == nil && request.Icon == nil {
		return UpdateAccountResponse{}, entity.ErrInvalidAccountUpdate
	}

	var name string
	if request.Name != nil {
		name = strings.TrimSpace(*request.Name)
		if name == "" {
			return UpdateAccountResponse{}, entity.ErrInvalidAccountName
		}
	}

	var icon entity.AccountIcon
	if request.Icon != nil {
		parsedIcon, err := entity.ParseAccountIcon(*request.Icon)
		if err != nil {
			return UpdateAccountResponse{}, err
		}
		icon = parsedIcon
	}

	current, err := u.accountRepository.FindOne(ctx, request.UserID, request.ID)
	if err != nil {
		return UpdateAccountResponse{}, err
	}

	if request.Name != nil {
		current.Name = name
	}

	if request.Icon != nil {
		current.Icon = icon
	}

	current.UpdatedAt = time.Now().UTC()

	if err := u.accountRepository.Update(ctx, request.UserID, current); err != nil {
		return UpdateAccountResponse{}, err
	}

	return UpdateAccountResponse(current), nil
}
