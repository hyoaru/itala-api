# 07: Split transaction

**What to build:** Record one transaction across more than two accounts. Every account sees its own leg. The activity view labels it split.

**Blocked by:** 02, 04.

**Status:** ready-for-agent

## Learn

- No schema change. N legs are 2..32 postings that sum to zero.
- A split is `display_kind = "split"` when more than two distinct accounts are involved.
- DynamoDB cannot write the same item twice in one transaction. Aggregate repeated accounts into one balance add.
- One statement entry per posting, not per transaction.

## Contract

- `POST /transactions` accepts 2..32 postings.
- Sum must be zero. Every amount non-zero. Every account live.
- More than 2 distinct accounts → `display_kind = "split"`.
- No `counterparty_account_id`. The UI reads `display_kind`.
- Response exposes `display_kind` and `display_account_count`.
- Reversal of a split works after 06: N negated postings.

Display example:

```text
Cash −850, Groceries +600, Transport +250
display_amount = −850.00
display_account_id = Cash
display_kind = split
display_account_count = 3
```

## Build

- [ ] Relax the use-case validation from exactly two postings to 2..32.
- [ ] Enforce 32 as the API ceiling. DynamoDB caps a transaction at 100 items; `3N + 3` is the practical bound.
- [ ] Display rule handles more than two distinct accounts: `split`.
- [ ] Balance deltas aggregate per distinct account.
- [ ] One statement entry per posting.
- [ ] Nothing else changes in the write plan.
- [ ] Bruno: add a three-leg split example.

## Tests

- [ ] Use case: balanced three-leg split succeeds.
- [ ] Use case: unbalanced three-leg split rejects and writes nothing.
- [ ] Use case: each account balance reflects only its own posting.
- [ ] Use case: summary and entries carry no counterparty field.
- [ ] Use case: display kind and account count for three accounts.
- [ ] Use case: 33 postings reject with 400.
- [ ] Adapter: one item per posting, one balance add per distinct account.
- [ ] `go build`, `go vet`, `go test ./...`.

## Out of scope

- Split templates.
- Per-leg notes.
- Account hierarchy.
