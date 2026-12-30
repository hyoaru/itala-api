package ledger

import (
	"context"
	"errors"
	"testing"
	"time"

	account "github.com/hyoaru/itala-api/internal/features/account"
	port "github.com/hyoaru/itala-api/internal/features/ledger/application/port/ledgerrepository"
	entity "github.com/hyoaru/itala-api/internal/features/ledger/domain/entity"
)

func TestGetDashboard_Execute(t *testing.T) {
	now := time.Date(2026, 11, 20, 1, 41, 0, 0, time.UTC)
	cash := account.Account{
		ID:        "cash-id",
		Name:      "Cash",
		Type:      "asset",
		Icon:      "cash",
		CreatedAt: now,
		UpdatedAt: now,
	}
	groceries := account.Account{
		ID:        "groceries-id",
		Name:      "Groceries",
		Type:      "expense",
		CreatedAt: now,
		UpdatedAt: now,
	}

	t.Run("merges accounts with balances", func(t *testing.T) {
		accounts := newFakeAccountRepository()
		accounts.seed("user-1", cash)
		accounts.seed("user-1", groceries)
		balances := newFakeBalanceRepository()
		balances.seed("cash-id", entity.Balance{AccountID: "cash-id", Balance: mustDecimal(t, "-1250.00")})
		balances.seed("groceries-id", entity.Balance{AccountID: "groceries-id", Balance: mustDecimal(t, "250.50")})
		useCase := NewGetDashboard(accounts, balances)

		got, err := useCase.Execute(context.Background(), GetDashboardRequest{UserID: "user-1"})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(got.Items) != 2 {
			t.Fatalf("got %d items, want %d", len(got.Items), 2)
		}

		items := map[string]DashboardItem{}
		for _, item := range got.Items {
			items[item.ID] = item
		}

		if item := items["cash-id"]; item.Name != "Cash" || item.Type != "asset" ||
			item.Icon != "cash" || item.Balance.String() != "-1250" {
			t.Errorf("got cash item %+v", item)
		}
		if item := items["groceries-id"]; item.Name != "Groceries" || item.Type != "expense" ||
			item.Icon != "" || item.Balance.String() != "250.5" {
			t.Errorf("got groceries item %+v", item)
		}
		if balances.findManyCalls != 1 {
			t.Errorf("got %d balance calls, want %d", balances.findManyCalls, 1)
		}
		if balances.findManyUserID != "user-1" {
			t.Errorf("got %v, want %v", balances.findManyUserID, "user-1")
		}
	})

	t.Run("missing balance maps to zero", func(t *testing.T) {
		accounts := newFakeAccountRepository()
		accounts.seed("user-1", cash)
		balances := newFakeBalanceRepository()
		useCase := NewGetDashboard(accounts, balances)

		got, err := useCase.Execute(context.Background(), GetDashboardRequest{UserID: "user-1"})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(got.Items) != 1 {
			t.Fatalf("got %d items, want %d", len(got.Items), 1)
		}
		if got.Items[0].Balance.String() != "0" {
			t.Errorf("got %v, want %v", got.Items[0].Balance.String(), "0")
		}
	})

	t.Run("no accounts returns empty items", func(t *testing.T) {
		accounts := newFakeAccountRepository()
		balances := newFakeBalanceRepository()
		useCase := NewGetDashboard(accounts, balances)

		got, err := useCase.Execute(context.Background(), GetDashboardRequest{UserID: "user-1"})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if got.Items == nil || len(got.Items) != 0 {
			t.Errorf("got %v, want empty non-nil items", got.Items)
		}
		if balances.findManyCalls != 0 {
			t.Errorf("got %d balance calls, want %d", balances.findManyCalls, 0)
		}
	})

	t.Run("deleted accounts are excluded", func(t *testing.T) {
		deletedAt := now.Add(time.Hour)
		deleted := cash
		deleted.ID = "deleted-id"
		deleted.Name = "Old"
		deleted.DeletedAt = &deletedAt

		accounts := newFakeAccountRepository()
		accounts.seed("user-1", cash)
		accounts.seed("user-1", deleted)
		balances := newFakeBalanceRepository()
		useCase := NewGetDashboard(accounts, balances)

		got, err := useCase.Execute(context.Background(), GetDashboardRequest{UserID: "user-1"})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(got.Items) != 1 || got.Items[0].ID != "cash-id" {
			t.Errorf("got %+v, want only cash-id", got.Items)
		}
		if len(balances.findManyAccountIDs) != 1 || balances.findManyAccountIDs[0] != "cash-id" {
			t.Errorf("got balance account ids %v, want [cash-id]", balances.findManyAccountIDs)
		}
	})

	t.Run("follows account pages", func(t *testing.T) {
		nextCursor := "cursor-1"
		accounts := newFakeAccountRepository()
		accounts.find = func(ctx context.Context, userID string, query account.AccountQuery) (account.AccountPage, error) {
			if query.Cursor == nil {
				return account.AccountPage{Accounts: []account.Account{cash}, NextCursor: &nextCursor}, nil
			}
			return account.AccountPage{Accounts: []account.Account{groceries}}, nil
		}
		balances := newFakeBalanceRepository()
		balances.seed("cash-id", entity.Balance{AccountID: "cash-id", Balance: mustDecimal(t, "-1250.00")})
		balances.seed("groceries-id", entity.Balance{AccountID: "groceries-id", Balance: mustDecimal(t, "1250.00")})
		useCase := NewGetDashboard(accounts, balances)

		got, err := useCase.Execute(context.Background(), GetDashboardRequest{UserID: "user-1"})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if accounts.findCalls != 2 {
			t.Fatalf("got %d find calls, want %d", accounts.findCalls, 2)
		}
		if accounts.findQueries[0].Cursor != nil {
			t.Errorf("first cursor %v, want nil", accounts.findQueries[0].Cursor)
		}
		if accounts.findQueries[1].Cursor == nil || *accounts.findQueries[1].Cursor != nextCursor {
			t.Errorf("second cursor %v, want %v", accounts.findQueries[1].Cursor, nextCursor)
		}
		if len(got.Items) != 2 || got.Items[0].ID != "cash-id" || got.Items[1].ID != "groceries-id" {
			t.Errorf("got %+v, want cash-id then groceries-id", got.Items)
		}
		if len(balances.findManyAccountIDs) != 2 || balances.findManyAccountIDs[0] != "cash-id" || balances.findManyAccountIDs[1] != "groceries-id" {
			t.Errorf("got balance account ids %v, want [cash-id groceries-id]", balances.findManyAccountIDs)
		}
	})

	t.Run("requests balances for distinct accounts only", func(t *testing.T) {
		nextCursor := "cursor-1"
		accounts := newFakeAccountRepository()
		accounts.find = func(ctx context.Context, userID string, query account.AccountQuery) (account.AccountPage, error) {
			if query.Cursor == nil {
				return account.AccountPage{Accounts: []account.Account{cash}, NextCursor: &nextCursor}, nil
			}
			return account.AccountPage{Accounts: []account.Account{cash}}, nil
		}
		balances := newFakeBalanceRepository()
		useCase := NewGetDashboard(accounts, balances)

		got, err := useCase.Execute(context.Background(), GetDashboardRequest{UserID: "user-1"})
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		if len(got.Items) != 1 || got.Items[0].ID != "cash-id" {
			t.Errorf("got %+v, want only cash-id", got.Items)
		}
		if len(balances.findManyAccountIDs) != 1 || balances.findManyAccountIDs[0] != "cash-id" {
			t.Errorf("got balance account ids %v, want [cash-id]", balances.findManyAccountIDs)
		}
	})

	t.Run("account repository error propagates", func(t *testing.T) {
		boom := errors.New("boom")
		accounts := newFakeAccountRepository()
		accounts.findErr = boom
		balances := newFakeBalanceRepository()
		useCase := NewGetDashboard(accounts, balances)

		got, err := useCase.Execute(context.Background(), GetDashboardRequest{UserID: "user-1"})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
		if len(got.Items) != 0 {
			t.Errorf("got %v, want empty items", got.Items)
		}
		if balances.findManyCalls != 0 {
			t.Errorf("got %d balance calls, want %d", balances.findManyCalls, 0)
		}
	})

	t.Run("balance repository error propagates", func(t *testing.T) {
		boom := errors.New("boom")
		accounts := newFakeAccountRepository()
		accounts.seed("user-1", cash)
		balances := newFakeBalanceRepository()
		balances.findManyErr = boom
		useCase := NewGetDashboard(accounts, balances)

		got, err := useCase.Execute(context.Background(), GetDashboardRequest{UserID: "user-1"})

		if !errors.Is(err, boom) {
			t.Errorf("got %v, want %v", err, boom)
		}
		if len(got.Items) != 0 {
			t.Errorf("got %v, want empty items", got.Items)
		}
	})
}

var _ port.BalanceRepository = (*fakeBalanceRepository)(nil)
