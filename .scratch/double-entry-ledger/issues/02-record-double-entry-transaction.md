# 02: Record first double-entry transaction

**What to build:** Post a two-legged transaction. One atomic write creates the immutable write model and every read model. Immediately read the detail back.

**Blocked by:** 01 (done).

**Status:** ready-for-agent

## Learn

- Double entry: every posting is signed. Debit positive, credit negative. All postings in a transaction sum to zero.
- Write model vs read model: Transaction and Posting are facts. Balance, TransactionSummary, and AccountStatementEntry are disposable projections.
- Strong consistency: the write and its projections share one `TransactWriteItems`, so the next read sees them. No GSI.
- Unit of work: the application decides *what* to write. The adapter decides *how* in one transaction.

Read `structure.md` Seams, then `Migration Data Model.md` Write Path, Display Rule, and Rules.

## Contract

`POST /transactions`

```json
{
  "description": "Weekly groceries",
  "occurred_at": "2026-12-01",
  "postings": [
    { "account_id": "cash-id", "amount": "-1250.00" },
    { "account_id": "groceries-id", "amount": "1250.00" }
  ]
}
```

- Header: `Idempotency-Key`.
- Exactly two postings in this ticket. Ticket 07 removes the cap.
- Every amount non-zero. Sum exactly zero.
- Every account must exist and not be deleted. No category lookup.
- Response: `201` with transaction ID, description, occurred_at, display fields.

Display rule for two legs:

| Legs | Display amount | Display account | Kind |
| ---- | -------------- | --------------- | ---- |
| Cash −1250, Groceries +1250 | −1250.00 | Cash | expense |
| Cash +8000, Salary −8000 | +8000.00 | Cash | income |
| Cash −500, Savings +500 | 500.00 | Cash | transfer |

- Balance-sheet accounts are `asset` and `liability`.
- Non-zero sum of balance-sheet postings gives `display_amount`; sign gives expense or income.
- Zero sum means transfer; use the largest absolute balance-sheet leg, positive.
- `display_account_id` is the account of the largest absolute balance-sheet posting.
- `display_account_count` is distinct accounts. Two in this ticket.

## Build

- [ ] Shared client: add `ConsistentRead *bool` to `GetItemInput` and `QueryInput`, mapped to the SDK. Needed by every financial read.
- [ ] Entities: Transaction, Posting, Balance, TransactionSummary, AccountStatementEntry. One type per file.
- [ ] Port `ledgerrepository`: `TransactionRepository`, `BalanceRepository`, `LedgerUnitOfWork`, `IdempotencyRecord`.
- [ ] `LedgerUnitOfWork.Commit(ctx, plan)` accepts the complete item set. One method.
- [ ] Ledger application service: validate, build postings, aggregate balance deltas by account, compute display fields, build statement entries, build idempotency record.
- [ ] Load each distinct account through the account port. Use its type for the display rule. Missing or deleted account rejects the write.
- [ ] Idempotency key: `IDEMPOTENCY#<sha256(user_id|operation|key)>` / `#RESULT`. Stores `request_hash`, `transaction_id`, `created_at`.
- [ ] Same key and same request hash returns the stored transaction ID. Same key, different hash returns 409.
- [ ] Request hash is stable: hash user, description, occurred_at, and postings sorted by account id then amount.
- [ ] One `TransactWriteItems`: header, two postings, summary, two statement entries, D balance adds, idempotency result.
- [ ] Statement entry id equals its posting id. Reversal derives delete keys without a read.
- [ ] Balance add uses `ADD balance :delta`. Creates the item on first add. Does not set `updated_at` on the balance.
- [ ] Detail: `GET /transactions/{id}?occurred_at=YYYY-MM-DD`. Query `begins_with(SK, "TRANSACTION#<date>#<id>")`. Header sorts before postings.
- [ ] `ConsistentRead=true` on the detail query.
- [ ] Detail response: `id`, `description`, `occurred_at`, `created_at`, `reversed_at`, `reversed_by_transaction_id`, and `postings[]` with `id`, `account_id`, `amount`.
- [ ] Bruno: create and detail requests updated.

## Tests

- [ ] Use case: valid two-leg expense creates the expected plan.
- [ ] Use case: sum ≠ 0, zero amount, missing account, deleted account all reject and write nothing.
- [ ] Use case: display fields for expense, income, transfer.
- [ ] Use case: balance deltas aggregate per account.
- [ ] Use case: idempotent replay returns stored ID; mismatched hash returns conflict.
- [ ] Adapter: one transaction call, full item set, balance adds, header-first detail ordering, all-or-nothing on forced failure.
- [ ] `go build`, `go vet`, `go test ./...`.

## Out of scope

- More than two postings: ticket 07.
- Reversal: ticket 06.
- Activity list: ticket 03.
- Dashboard: ticket 05.

## Hints

- Build the write plan as a value first. Test it without DynamoDB.
- Repeated accounts cannot appear twice in one transaction write. Aggregate balance deltas.
- Statement entry `sk` uses an entry id unique per posting, never the transaction id alone.
- `updated_at` on Balance is set only when the item is first created.
