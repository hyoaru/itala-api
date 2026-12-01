package account

import (
	"context"
	"strings"
	"time"

	accountrepository "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
)

type RenameAccountRequest struct {
	UserID string
	ID     string
	Name   string
}

type RenameAccountResponse struct{}

type RenameAccount struct {
	accountRepository accountrepository.AccountRepository
}

func NewRenameAccount(accountRepository accountrepository.AccountRepository) *RenameAccount {
	return &RenameAccount{accountRepository: accountRepository}
}

func (u *RenameAccount) Execute(ctx context.Context, request RenameAccountRequest) (RenameAccountResponse, error) {
	name := strings.TrimSpace(request.Name)
	if name == "" {
		return RenameAccountResponse{}, ErrInvalidName
	}

	if err := u.accountRepository.Rename(ctx, request.UserID, request.ID, name, time.Now().UTC()); err != nil {
		return RenameAccountResponse{}, err
	}

	return RenameAccountResponse{}, nil
}
