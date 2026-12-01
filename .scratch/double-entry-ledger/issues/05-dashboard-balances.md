# 05: Dashboard balances

**What to build:** One dashboard call returns each live account with its current balance. Balance is a projection, not an account field.

**Blocked by:** 02.

**Status:** ready-for-agent

## Learn

- Account metadata and balance are different items, owned by different items but the same slice.
- `BatchGetItem` reads many keys in one round trip. It is not transactional.
- A missing balance item means zero. The first balance add creates it.
- Soft-deleted accounts are hidden from the dashboard.

## Contract

`GET /dashboard`

```json
{
  "items": [
    {
      "id": "cash-id",
      "name": "Cash",
      "type": "asset",
      "balance": "-1250.00"
    }
  ]
}
```

- Accounts come from the account port. Live only.
- Balances come from `BALANCE#<account_id>`.
- Missing balance item → `"0"`.
- Merge in the application layer, not the handler.
- `ConsistentRead=true` for balance reads.

## Build

- [ ] Shared client: add `BatchGetItem` with `ConsistentRead`. Map missing keys to zero balances.
- [ ] `BalanceRepository.FindMany(ctx, userID, accountIDs)`.
- [ ] `GetDashboard` use case depends on the account port and the balance port. Ledger imports account, never the reverse.
- [ ] Query all live accounts. Follow account pages if more than one page.
- [ ] Merge and return items. Exclude deleted accounts.
- [ ] Handler `GET /dashboard`.
- [ ] Bruno: add the dashboard request.

## Tests

- [ ] Use case: accounts with balances merge correctly.
- [ ] Use case: account with no balance item gets zero.
- [ ] Use case: no accounts returns empty items.
- [ ] Use case: deleted account is absent.
- [ ] Adapter: batch keys, strong read, missing key handling.
- [ ] `go build`, `go vet`, `go test ./...`.

## Out of scope

- Net-worth totals.
- Sorting controls.
- Multi-currency.
