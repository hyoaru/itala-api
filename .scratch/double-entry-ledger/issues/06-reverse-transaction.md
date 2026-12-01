# 06: Reverse transaction

**What to build:** Correct a transaction by appending a negated transaction. Original facts stay. Original projections disappear. Balances return to their previous values.

**Blocked by:** 02, 04.

**Status:** ready-for-agent

## Learn

- A reversal is a new transaction with new IDs and negated postings on the same accounts.
- The original header is the only mutable write-model item, and only for the reversal marker.
- The guard `attribute_not_exists(reversed_at)` makes reversal exactly once.
- The reversal has no read model. Views stop showing the original because its projections are deleted.
- Everything commits in one `TransactWriteItems`.

## Contract

`POST /transactions/{id}/reversal`

```json
{ "occurred_at": "2026-12-02" }
```

- Find the original by id and `occurred_at` (it is in the `sk`).
- 404 when missing. 409 when already reversed.
- 201 with the reversal transaction id.

Write plan:

| Op | Item |
| -- | ---- |
| Put | Reversal header and N postings, negated amounts, new IDs |
| Update ADD | `BALANCE#<account>` negated, one per distinct account |
| Update | Original header: `SET reversed_at, reversed_by_transaction_id`, condition `attribute_not_exists(reversed_at)` |
| Delete | Original `TRANSACTION_SUMMARY#<date>#<id>` |
| Delete | Original `ACCOUNT_STATEMENT_ENTRY#<account>#<date>#<posting_id>` per posting |

- No summary or statement entries for the reversal.
- Statement entry id equals its posting id, so the reversal can derive delete keys from the original postings. Add this rule in 02 if missing.
- Original detail still returns the header and postings, with `reversed_at` and `reversed_by_transaction_id`.

## Build

- [ ] Use case loads the original detail through `TransactionRepository`.
- [ ] Build the negated plan in the ledger application service.
- [ ] Guard original with `attribute_not_exists(reversed_at)`.
- [ ] Map condition failure to conflict.
- [ ] Single unit-of-work commit.
- [ ] Handler `POST /transactions/{id}/reversal`. Keep `occurred_at` in the query or body, not both.
- [ ] Detail response exposes the reversed marker.
- [ ] Bruno: add the reversal request.

## Tests

- [ ] Use case: balances return to pre-transaction values.
- [ ] Use case: original summary and statement entries are deleted.
- [ ] Use case: reversal has no summary or statement entries.
- [ ] Use case: second reversal returns conflict and writes nothing.
- [ ] Use case: original detail reports the reversed marker.
- [ ] Adapter: full item set, guard, deletes, all-or-nothing on forced failure.
- [ ] `go build`, `go vet`, `go test ./...`.

## Out of scope

- Reversal of a reversal.
- Idempotency key for reversal. A retry maps to 409 already reversed.
- Editing or deleting the original.

## Hints

- Reversal is at most `3N + 3` items, same as create.
- Aggregate repeated accounts before the balance add.
- Do not create read models for the reversal.
