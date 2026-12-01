# 04: Account statement view

**What to build:** Read one account's activity newest first. Each posting has exactly one statement entry. Accounts never leak into each other.

**Blocked by:** 02.

**Status:** ready-for-agent

## Learn

- A statement entry is a per-account projection of one posting.
- The account id sits in the `sk`, so one query returns one account.
- Entry id must be unique per posting, not per transaction. Two legs on one account would otherwise collide.
- No GSI. Prefix query does the work.

## Contract

`GET /accounts/{id}/entries?limit=40&cursor=`

- 404 when the account is missing or soft-deleted.
- Query: `PK = USER#<user_id>`, `begins_with(SK, "ACCOUNT_STATEMENT_ENTRY#<account_id>#")`.
- `ScanIndexForward=false`.
- `ConsistentRead=true`.

Response item:

```json
{
  "id": "entry-id",
  "transaction_id": "transaction-id",
  "account_id": "cash-id",
  "amount": "-1250.00",
  "description": "Weekly groceries",
  "transaction_occurred_at": "2026-12-01"
}
```

- No counterparty field.
- Amount is signed. Debit positive, credit negative.

## Build

- [ ] `TransactionRepository.ListStatementEntries(ctx, userID, accountID, page)`.
- [ ] Adapter query scoped to the account prefix, strong consistency, descending.
- [ ] Use case checks the account through the account port. Missing or deleted returns not found.
- [ ] Handler `GET /accounts/{id}/entries`.
- [ ] Bruno: add the account entries request.

## Tests

- [ ] Use case: empty account returns empty items.
- [ ] Use case: missing or deleted account returns not found.
- [ ] Use case: two accounts with entries do not share results.
- [ ] Adapter: key prefix, strong read, cursor.
- [ ] `go build`, `go vet`, `go test ./...`.

## Out of scope

- Account balance history.
- Transfers between accounts as a separate view.
