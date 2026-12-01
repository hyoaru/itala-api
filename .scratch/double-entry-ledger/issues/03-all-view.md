# 03: Recent activity All view

**What to build:** Read recent transactions newest first. One base-table query. No headers mixed with postings, no application-side filtering.

**Blocked by:** 02.

**Status:** ready-for-agent

## Learn

- Projection items exist so reads encode their own order.
- `TRANSACTION_SUMMARY#<occurred_at>#<id>` sorts by business date, then ID.
- Descending scan is `ScanIndexForward=false`.
- No GSI. The `sk` prefix is the index.

## Contract

`GET /transactions?limit=40&cursor=`

- Query: `PK = USER#<user_id>`, `begins_with(SK, "TRANSACTION_SUMMARY#")`.
- `ScanIndexForward=false`.
- `ConsistentRead=true`.
- Page size 40. Cursor is base64 JSON of the last evaluated key.

Response item:

```json
{
  "id": "transaction-id",
  "description": "Weekly groceries",
  "occurred_at": "2026-12-01",
  "display_amount": "-1250.00",
  "display_account_id": "cash-id",
  "display_kind": "expense",
  "display_account_count": 2
}
```

- No `counterparty_account_id`. Read models do not carry counterparty fields.
- `display_kind` is one of `expense`, `income`, `transfer`, `split`.

## Build

- [ ] `TransactionRepository.ListSummaries(ctx, userID, page) (summaries, nextCursor, error)`.
- [ ] Adapter query with strong consistency and descending order.
- [ ] Use case `ListActivity`, returns items and cursor.
- [ ] Handler `GET /transactions`. Keep the existing route.
- [ ] Bruno: update list request and response example.

## Tests

- [ ] Use case: empty result returns empty items and nil cursor.
- [ ] Use case: order is preserved from the repository.
- [ ] Adapter: key condition, descending flag, strong read, cursor round trip.
- [ ] `go build`, `go vet`, `go test ./...`.

## Out of scope

- Account statement: ticket 04.
- Dashboard: ticket 05.
- Filters beyond limit and cursor.
