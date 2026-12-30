package ledger

import (
	"context"
	"testing"
	"time"

	account "github.com/hyoaru/itala-api/internal/features/account"
)

func TestResolveDisplayAccounts(t *testing.T) {
	t.Run("deduplicates ids and returns tombstoned account metadata", func(t *testing.T) {
		deletedAt := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
		accounts := newFakeAccountRepository()
		accounts.seed("user-1", account.Account{ID: "old-id", Name: "Old card", Type: "liability", DeletedAt: &deletedAt})
		accounts.seed("user-1", account.Account{ID: "cash-id", Name: "Cash", Type: "asset", Icon: "cash"})

		got, err := resolveDisplayAccounts(
			context.Background(),
			accounts,
			"user-1",
			[]string{"old-id", "cash-id", "old-id", "", "missing-id"},
		)
		if err != nil {
			t.Fatalf("got %v, want %v", err, nil)
		}

		wantIDs := []string{"cash-id", "missing-id", "old-id"}
		if len(accounts.findByIDsIDs) != len(wantIDs) {
			t.Fatalf("got lookup ids %v, want %v", accounts.findByIDsIDs, wantIDs)
		}
		for index, wantID := range wantIDs {
			if accounts.findByIDsIDs[index] != wantID {
				t.Errorf("lookup id %d: got %q, want %q", index, accounts.findByIDsIDs[index], wantID)
			}
		}
		if got["old-id"] == nil || got["old-id"].Name != "Old card" || got["old-id"].Type != "liability" || got["old-id"].Icon != "" {
			t.Errorf("got tombstoned metadata %+v", got["old-id"])
		}
		if got["cash-id"] == nil || got["cash-id"].Icon != "cash" {
			t.Errorf("got cash metadata %+v", got["cash-id"])
		}
		if got["missing-id"] != nil {
			t.Errorf("got missing metadata %+v, want nil", got["missing-id"])
		}
	})
}
