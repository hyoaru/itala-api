package account

import (
	"context"
	"sort"
	"strings"
	"time"

	accountrepository "github.com/hyoaru/itala-api/internal/features/account/application/port/accountrepository"
	entity "github.com/hyoaru/itala-api/internal/features/account/domain/entity"
)

type fakeAccountRepository struct {
	accountrepository.AccountRepository

	accounts map[string]entity.Account
	locks    map[string]string
	balances map[string]string
	postings []string
	entries  []string

	lockWrites []string

	createCalls int
	updateCalls int
	deleteCalls int

	createErr  error
	findErr    error
	findOneErr error
	updateErr  error
	deleteErr  error

	find    func(ctx context.Context, userID string, query accountrepository.AccountQuery) (accountrepository.AccountPage, error)
	findOne func(ctx context.Context, userID string, id string) (entity.Account, error)
}

func newFakeAccountRepository() *fakeAccountRepository {
	return &fakeAccountRepository{
		accounts: map[string]entity.Account{},
		locks:    map[string]string{},
		balances: map[string]string{},
		postings: []string{},
		entries:  []string{},
	}
}

func accountKey(userID string, id string) string {
	return userID + "\x00" + id
}

func lockKey(userID string, name string) string {
	return userID + "\x00" + entity.NormalizeName(name)
}

func (f *fakeAccountRepository) seedAccount(userID string, account entity.Account) {
	if f.accounts == nil {
		f.accounts = map[string]entity.Account{}
	}
	if f.locks == nil {
		f.locks = map[string]string{}
	}
	f.accounts[accountKey(userID, account.ID)] = account
	if account.DeletedAt == nil {
		f.locks[lockKey(userID, account.Name)] = account.ID
	}
}

func (f *fakeAccountRepository) Create(ctx context.Context, userID string, account entity.Account) error {
	f.createCalls++
	if f.createErr != nil {
		return f.createErr
	}

	if f.locks == nil {
		f.locks = map[string]string{}
	}
	key := lockKey(userID, account.Name)
	if _, exists := f.locks[key]; exists {
		return accountrepository.ErrAccountExists
	}

	account.DeletedAt = nil
	f.accounts[accountKey(userID, account.ID)] = account
	f.locks[key] = account.ID
	f.lockWrites = append(f.lockWrites, "put:"+key)
	return nil
}

func (f *fakeAccountRepository) Find(ctx context.Context, userID string, query accountrepository.AccountQuery) (accountrepository.AccountPage, error) {
	if f.find != nil {
		return f.find(ctx, userID, query)
	}
	if f.findErr != nil {
		return accountrepository.AccountPage{}, f.findErr
	}

	accounts := make([]entity.Account, 0)
	for key, account := range f.accounts {
		if !strings.HasPrefix(key, userID+"\x00") {
			continue
		}
		if account.DeletedAt != nil {
			continue
		}
		accounts = append(accounts, account)
	}

	sort.Slice(accounts, func(i, j int) bool {
		return accounts[i].ID < accounts[j].ID
	})

	if query.Limit > 0 && int(query.Limit) < len(accounts) {
		accounts = accounts[:query.Limit]
	}

	return accountrepository.AccountPage{Accounts: accounts}, nil
}

func (f *fakeAccountRepository) FindOne(ctx context.Context, userID string, id string) (entity.Account, error) {
	if f.findOne != nil {
		return f.findOne(ctx, userID, id)
	}
	if f.findOneErr != nil {
		return entity.Account{}, f.findOneErr
	}

	account, ok := f.accounts[accountKey(userID, id)]
	if !ok || account.DeletedAt != nil {
		return entity.Account{}, accountrepository.ErrAccountNotFound
	}

	return account, nil
}

func (f *fakeAccountRepository) Update(ctx context.Context, userID string, account entity.Account) error {
	f.updateCalls++
	if f.updateErr != nil {
		return f.updateErr
	}

	existing, ok := f.accounts[accountKey(userID, account.ID)]
	if !ok || existing.DeletedAt != nil {
		return accountrepository.ErrAccountNotFound
	}

	oldNormalized := entity.NormalizeName(existing.Name)
	newNormalized := entity.NormalizeName(account.Name)
	if oldNormalized != newNormalized {
		newKey := lockKey(userID, newNormalized)
		if holder, exists := f.locks[newKey]; exists && holder != account.ID {
			return accountrepository.ErrAccountExists
		}

		oldKey := userID + "\x00" + oldNormalized
		delete(f.locks, oldKey)
		f.locks[newKey] = account.ID
		f.lockWrites = append(f.lockWrites, "delete:"+oldKey, "put:"+newKey)
	}

	f.accounts[accountKey(userID, account.ID)] = account
	return nil
}

func (f *fakeAccountRepository) Delete(ctx context.Context, userID string, id string) error {
	f.deleteCalls++
	if f.deleteErr != nil {
		return f.deleteErr
	}

	existing, ok := f.accounts[accountKey(userID, id)]
	if !ok {
		return accountrepository.ErrAccountNotFound
	}
	if existing.DeletedAt != nil {
		return accountrepository.ErrAccountDeleted
	}

	now := time.Now().UTC()
	existing.DeletedAt = &now
	existing.UpdatedAt = now
	f.accounts[accountKey(userID, id)] = existing

	key := userID + "\x00" + entity.NormalizeName(existing.Name)
	delete(f.locks, key)
	f.lockWrites = append(f.lockWrites, "delete:"+key)
	return nil
}
