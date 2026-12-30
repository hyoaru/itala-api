package account

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	accountrepository "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

func stringPointer(value string) *string {
	return &value
}

func TestCreateAccount_Execute(t *testing.T) {
	t.Run("creates account with generated metadata", func(t *testing.T) {
		repository := newFakeAccountRepository()
		useCase := NewCreateAccount(repository)

		got, err := useCase.Execute(context.Background(), CreateAccountRequest{
			UserID: "user-1",
			Name:   "  Cash  ",
			Type:   "asset",
			Icon:   "cash",
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if _, err := uuid.Parse(got.ID); err != nil {
			t.Errorf("parse id: %v", err)
		}

		if got.Name != "Cash" {
			t.Errorf("got %v, want %v", got.Name, "Cash")
		}

		if got.Type != entity.AccountTypeAsset {
			t.Errorf("got %v, want %v", got.Type, entity.AccountTypeAsset)
		}

		if got.Icon != entity.AccountIconCash {
			t.Errorf("got %v, want %v", got.Icon, entity.AccountIconCash)
		}

		if got.CreatedAt.IsZero() {
			t.Error("got zero created_at, want non-zero")
		}

		if !got.CreatedAt.Equal(got.UpdatedAt) {
			t.Errorf("got %v, want %v", got.UpdatedAt, got.CreatedAt)
		}

		if got.DeletedAt != nil {
			t.Errorf("got %v, want %v", got.DeletedAt, nil)
		}

		if _, ok := repository.locks[lockKey("user-1", "cash")]; !ok {
			t.Error("got missing name lock, want present")
		}
	})

	t.Run("accepts all account types", func(t *testing.T) {
		for _, accountType := range []string{"asset", "liability", "income", "expense"} {
			repository := newFakeAccountRepository()
			useCase := NewCreateAccount(repository)

			got, err := useCase.Execute(context.Background(), CreateAccountRequest{
				UserID: "user-1",
				Name:   "Account " + accountType,
				Type:   accountType,
			})
			if err != nil {
				t.Fatalf("type %s: got %v, want %v", accountType, err, nil)
			}

			if string(got.Type) != accountType {
				t.Errorf("type %s: got %v, want %v", accountType, got.Type, accountType)
			}
		}
	})

	t.Run("accepts all icon overrides", func(t *testing.T) {
		for _, icon := range []string{"wallet", "cash", "bank", "card", "briefcase", "basket", "bus", "home", "receipt", "tag"} {
			repository := newFakeAccountRepository()
			useCase := NewCreateAccount(repository)

			got, err := useCase.Execute(context.Background(), CreateAccountRequest{
				UserID: "user-1",
				Name:   "Account " + icon,
				Type:   "asset",
				Icon:   icon,
			})
			if err != nil {
				t.Fatalf("icon %s: got %v, want %v", icon, err, nil)
			}

			if string(got.Icon) != icon {
				t.Errorf("icon %s: got %v, want %v", icon, got.Icon, icon)
			}
		}
	})

	t.Run("omitted or empty icon stores no override", func(t *testing.T) {
		for _, icon := range []string{"", "   "} {
			repository := newFakeAccountRepository()
			useCase := NewCreateAccount(repository)

			got, err := useCase.Execute(context.Background(), CreateAccountRequest{
				UserID: "user-1",
				Name:   "Cash",
				Type:   "asset",
				Icon:   icon,
			})
			if icon == "" && err != nil {
				t.Fatalf("got %v, want %v", err, nil)
			}
			if icon == "   " && !errors.Is(err, entity.ErrInvalidAccountIcon) {
				t.Errorf("icon %q: got %v, want %v", icon, err, entity.ErrInvalidAccountIcon)
			}
			if err == nil && got.Icon != "" {
				t.Errorf("got %v, want empty icon", got.Icon)
			}
		}
	})

	t.Run("rejects invalid type", func(t *testing.T) {
		for _, accountType := range []string{"", "Asset", "ASSET", "equity", "expense "} {
			repository := newFakeAccountRepository()
			useCase := NewCreateAccount(repository)

			_, err := useCase.Execute(context.Background(), CreateAccountRequest{
				UserID: "user-1",
				Name:   "Cash",
				Type:   accountType,
			})

			if !errors.Is(err, entity.ErrInvalidAccountType) {
				t.Errorf("type %q: got %v, want %v", accountType, err, entity.ErrInvalidAccountType)
			}

			if repository.createCalls != 0 {
				t.Errorf("type %q: got %d create calls, want %d", accountType, repository.createCalls, 0)
			}
		}
	})

	t.Run("rejects blank name", func(t *testing.T) {
		for _, name := range []string{"", "   ", "\t\n"} {
			repository := newFakeAccountRepository()
			useCase := NewCreateAccount(repository)

			_, err := useCase.Execute(context.Background(), CreateAccountRequest{
				UserID: "user-1",
				Name:   name,
				Type:   "asset",
			})

			if !errors.Is(err, entity.ErrInvalidAccountName) {
				t.Errorf("name %q: got %v, want %v", name, err, entity.ErrInvalidAccountName)
			}
		}
	})

	t.Run("rejects invalid icon", func(t *testing.T) {
		for _, icon := range []string{"star", "Cash", "money"} {
			repository := newFakeAccountRepository()
			useCase := NewCreateAccount(repository)

			_, err := useCase.Execute(context.Background(), CreateAccountRequest{
				UserID: "user-1",
				Name:   "Cash",
				Type:   "asset",
				Icon:   icon,
			})

			if !errors.Is(err, entity.ErrInvalidAccountIcon) {
				t.Errorf("icon %q: got %v, want %v", icon, err, entity.ErrInvalidAccountIcon)
			}
		}
	})

	t.Run("normalizes name lock", func(t *testing.T) {
		repository := newFakeAccountRepository()
		useCase := NewCreateAccount(repository)

		got, err := useCase.Execute(context.Background(), CreateAccountRequest{
			UserID: "user-1",
			Name:   "  Ｃａｓｈ  ",
			Type:   "asset",
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if _, ok := repository.locks[lockKey("user-1", "cash")]; !ok {
			t.Errorf("got locks %v, want normalized lock cash", repository.locks)
		}

		if holder := repository.locks[lockKey("user-1", got.Name)]; holder != got.ID {
			t.Errorf("got %v, want %v", holder, got.ID)
		}
	})

	t.Run("duplicate normalized name conflicts", func(t *testing.T) {
		repository := newFakeAccountRepository()
		useCase := NewCreateAccount(repository)

		_, err := useCase.Execute(context.Background(), CreateAccountRequest{
			UserID: "user-1",
			Name:   "Cash",
			Type:   "asset",
		})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		_, err = useCase.Execute(context.Background(), CreateAccountRequest{
			UserID: "user-1",
			Name:   "  CASH  ",
			Type:   "expense",
		})

		if !errors.Is(err, accountrepository.ErrAccountExists) {
			t.Errorf("got %v, want %v", err, accountrepository.ErrAccountExists)
		}
	})

	t.Run("same name allowed for another user", func(t *testing.T) {
		repository := newFakeAccountRepository()
		useCase := NewCreateAccount(repository)

		if _, err := useCase.Execute(context.Background(), CreateAccountRequest{
			UserID: "user-1",
			Name:   "Cash",
			Type:   "asset",
		}); err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if _, err := useCase.Execute(context.Background(), CreateAccountRequest{
			UserID: "user-2",
			Name:   "Cash",
			Type:   "asset",
		}); err != nil {
			t.Errorf("got %v, want %v", err, nil)
		}
	})

	t.Run("repository error propagates", func(t *testing.T) {
		boom := errors.New("boom")
		repository := newFakeAccountRepository()
		repository.createErr = boom
		useCase := NewCreateAccount(repository)

		got, err := useCase.Execute(context.Background(), CreateAccountRequest{
			UserID: "user-1",
			Name:   "Cash",
			Type:   "asset",
		})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}

		if got != (CreateAccountResponse{}) {
			t.Errorf("got %v, want %v", got, CreateAccountResponse{})
		}
	})
}
