# Codebase Structure

Status: decided

Target layout for the double-entry ledger migration. Follows the existing hexagonal shape. Legacy code is frozen under `internal/legacy/` and deleted at cutover.

## Slices

Two feature slices. `identity` stays unchanged. No `category` slice. No separate `reporting` or `dashboard` slice.

| Slice | Owns | Ports | Use cases | Handler |
| ----- | ---- | ----- | --------- | ------- |
| `account` | Account, AccountNameLock | `AccountRepository` | Create, List, Get, Rename, Delete | `/accounts` |
| `ledger` | Transaction, Posting, Balance, TransactionSummary, AccountStatementEntry | `TransactionRepository`, `BalanceRepository`, `LedgerUnitOfWork` | Record, Activity, Statement, Detail, Reverse, Dashboard | `/transactions`, `/accounts/{id}/entries`, `/dashboard` |

Dependency direction: `ledger` → `account` port. Never the reverse. `app` → both. New code imports zero legacy. Legacy imports zero new code.

## Tree

```text
internal/
├── app/api/
│   ├── app.go                      # composition root
│   ├── router.go
│   ├── handler/
│   │   ├── account/                # create, list, get, rename, delete
│   │   └── ledger/                 # record, activity, statement, detail, reverse, dashboard
│   ├── middleware/                 # auth, unchanged
│   ├── request/                    # json, query, unchanged
│   └── response/                   # json, unchanged
├── features/
│   ├── account/
│   │   ├── account.go              # facade: aliases and constructors
│   │   ├── domain/entity/
│   │   │   ├── account.go
│   │   │   └── account_name_lock.go
│   │   ├── application/
│   │   │   ├── port/accountrepository/{interface,errors}.go
│   │   │   └── usecase/
│   │   │       ├── create_account.go
│   │   │       ├── list_accounts.go
│   │   │       ├── get_account.go
│   │   │       ├── rename_account.go
│   │   │       └── delete_account.go
│   │   └── infrastructure/adapter/accountrepository/
│   │       ├── dynamodb.go
│   │       ├── logging.go
│   │       ├── retry.go
│   │       └── decorated.go
│   ├── ledger/
│   │   ├── ledger.go               # facade
│   │   ├── domain/entity/
│   │   │   ├── transaction.go
│   │   │   ├── posting.go
│   │   │   ├── balance.go
│   │   │   ├── transaction_summary.go
│   │   │   └── account_statement_entry.go
│   │   ├── application/
│   │   │   ├── port/ledgerrepository/
│   │   │   │   ├── interface.go    # TransactionRepository, BalanceRepository, LedgerUnitOfWork
│   │   │   │   ├── errors.go
│   │   │   │   ├── idempotency.go  # IdempotencyRecord
│   │   │   │   └── query.go        # query and page types
│   │   │   ├── service/ledger.go   # record and reverse coordination
│   │   │   └── usecase/
│   │   │       ├── record_transaction.go
│   │   │       ├── list_activity.go
│   │   │       ├── get_transaction.go
│   │   │       ├── get_account_statement.go
│   │   │       ├── reverse_transaction.go
│   │   │       └── get_dashboard.go
│   │   └── infrastructure/adapter/ledgerrepository/
│   │       ├── dynamodb_transaction.go
│   │       ├── dynamodb_balance.go
│   │       ├── dynamodb_unit_of_work.go
│   │       ├── logging.go
│   │       ├── retry.go
│   │       └── decorated.go
│   └── identity/                   # unchanged
├── shared/                         # Decimal, usecase, dynamo client, logger, idempotency
└── legacy/                         # frozen archive
```

## Seams

- Slice facade is the only public name used by other slices and `app`.
- `LedgerUnitOfWork` has one write method. It receives the fully built item set. Create and reversal go through it.
- Transaction and balance repositories are read-only. No write bypasses the unit of work.
- Idempotency result read lives on `TransactionRepository`. The result write is one item in the same `TransactWriteItems`. The legacy idempotency decorator is not ported.
- Decorator order per adapter: retry → logging → DynamoDB.
- `application/service/ledger.go` holds posting sum validation, display fields, statement entries, and balance deltas. Use cases stay thin.

## Account soft delete

Account carries an optional `deleted_at` ISO string. Only Account is soft-deleted. Transaction and Posting remain immutable.

Create writes no `deleted_at`.

Delete is one `TransactWriteItems`:

1. `UpdateItem ACCOUNT#<id>` sets `deleted_at` and `updated_at`. Condition: `attribute_exists(PK) AND attribute_not_exists(deleted_at)`.
2. `DeleteItem ACCOUNT_NAME#<normalized>` frees the name. Condition: `account_id = :account_id`.

The account item and balance item stay. Postings and statement entries stay.

| Path | Behavior |
| ---- | -------- |
| Get account | 404 when deleted |
| List accounts | filter `deleted_at` |
| Rename | reject when deleted |
| Delete again | 409 |
| Dashboard | skip deleted accounts |
| Account statement | 404 when the account is deleted |
| Transaction detail | header and postings remain; account name may be absent |
| Balance rebuild | works, the account item exists |

Name is reusable after delete.

## Decisions

- Ports: one `ledgerrepository` package with three interfaces.
- Handlers: one per slice.
- Dashboard: ledger use case reads the account port and merges balances.
- Account delete: soft delete via `deleted_at`.
- Delete guard and detail name lookup are open; see below.

## Open

1. Block delete when balance is non-zero, or accept the net-worth drop?
2. Resolve deleted account names in transaction detail, or show a "Deleted account" fallback?
3. Confirm `deleted_at` behaviour in `Migration Data Model.md`, which currently rejects soft delete.
