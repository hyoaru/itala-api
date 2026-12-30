# Itala API

REST API backend for the [Itala](https://github.com/hyoaru/itala-pwa) personal finance platform. Built with Go and deployed as an AWS Lambda function behind API Gateway. Part of the Itala ecosystem alongside the [PWA frontend](https://github.com/hyoaru/itala-pwa), [workers](https://github.com/hyoaru/itala-workers), and [infrastructure](https://github.com/hyoaru/itala-infrastructure).

Manages accounts and double-entry ledger transactions with single-table DynamoDB design and JWT authentication via Amazon Cognito.

## Architecture

The codebase follows clean architecture (hexagonal) with domain, application, and infrastructure layers. Two feature slices live under `internal/features/`: `account` owns accounts (domain entities, use cases, repository port, DynamoDB adapter) and `ledger` owns transactions, postings, balances, summaries, statement entries, and the paired reversed-entry projection. `identity` provides Cognito JWT validation. Decorator patterns provide cross-cutting concerns like logging and retry with exponential backoff.

A single DynamoDB table stores all entities using a composite key design (PK/SK), with no GSIs. Reads are strongly consistent and use the projection items written by the ledger unit of work. Reversed transactions stay reachable through `GET /transactions/reversed` and two-way links on `GET /transactions/{id}?occurred_at=`, while remaining out of activity, statements, dashboard, and balances. Deleted accounts are tombstoned (`deleted_at` set) and hidden from account/dashboard reads and new records; reversal still accepts tombstoned posting accounts against their retained balances and postings without un-deleting them, while truly missing accounts are rejected with 404.

Development follows trunk-based development with `master` as the single long-lived branch. All work is committed directly to `master` or merged via short-lived PRs. [Semantic-release](https://github.com/semantic-release/semantic-release) automates versioning based on conventional commits. Pushing to `master` deploys to staging; publishing a GitHub release promotes to production.

### Platform Architecture

![Itala Infrastructure](docs/assets/Itala%20Infrastructure.png)

## Project Structure

```
itala-api/
├── cmd/
│   ├── api/main.go              # Local HTTP server (:8080)
│   └── lambda/main.go           # AWS Lambda entrypoint
├── docs/
│   ├── api/                    # Bruno API collection
│   └── assets/                 # Architecture diagrams
├── version/version.go           # Build version (injected via ldflags)
├── internal/
│   ├── app/api/
│   │   ├── app.go               # Bootstrap, dependency wiring
│   │   ├── router.go            # Chi router, all route registration
│   │   ├── middleware/           # Authentication middleware
│   │   ├── handler/             # HTTP handlers (account, ledger)
│   │   ├── request/             # JSON body + query string decoders
│   │   └── response/            # JSON response writers
│   ├── features/
│   │   ├── account/             # Account domain, use cases, DynamoDB adapter
│   │   ├── ledger/              # Ledger domain, use cases, DynamoDB adapters
│   │   └── identity/            # Cognito JWT validation, identity provider
│   └── shared/
│       ├── domain/valueobject/  # Decimal value object
│       └── infrastructure/      # DynamoDB client, logger
├── .env.example                 # Required environment variables template
├── Makefile                     # build, package targets
├── lefthook.yml                 # Git hooks (gofmt, go vet, cog verify)
└── .air.toml                    # Hot-reload config
```

## Environment Variables

| Variable | Description |
|----------|-------------|
| `AWS_REGION` | AWS region for Cognito issuer URL |
| `COGNITO_USER_POOL_ID` | Cognito User Pool ID for JWT validation |
| `DYNAMODB_TABLE_NAME` | DynamoDB table name (single-table design) |

## Tech Stack

- **Go 1.26** — core language
- **Chi v5** — HTTP router
- **AWS SDK v2** — DynamoDB client
- **Cognito JWT** — authentication via JWKS (keyfunc + golang-jwt)
- **algnhsa** — Lambda-to-HTTP adapter
- **shopspring/decimal** — arbitrary-precision decimal arithmetic
- **Air** — hot-reload for local development

## Prerequisites

- Go 1.26+
- AWS credentials configured (default credential chain)
- A `.env` file (see [Environment Variables](#environment-variables))

## Development

### Git Hooks

Git hooks are managed with [Lefthook](https://github.com/evilmartians/lefthook) and [Cocogitto](https://github.com/cocogitto/cocogitto). Install both:

```bash
paru -S lefthook cocogitto
```

Install the hooks:

```bash
lefthook install
```

| Hook         | Action                                                                              |
| ------------ | ----------------------------------------------------------------------------------- |
| `pre-commit` | Runs `gofmt -w` on staged Go files and `go vet` on their packages, re-staging fixes |
| `commit-msg` | Runs `cog verify` to enforce [Conventional Commits](https://www.conventionalcommits.org/) |

Commits must follow the conventional format, e.g. `feat: add transaction recurrence` or `fix: hide deleted accounts on dashboard`.

## Deployment

### CI/CD Pipeline

Deployments are fully automated via GitHub Actions. All pipelines use OIDC-based AWS authentication (no static credentials), fetch configuration from SSM Parameter Store, and notify Discord on completion.

#### Verify — `verify.yml`

Triggered on pushes to non-`master` branches. Checks formatting and vet, runs the test suite, builds the Lambda binary, and scans dependencies with Trivy before merging.

```mermaid
flowchart TD
    T["push to branch"] --> LINT["lint\ngofmt check + go vet ./..."]
    T --> TEST["test\ngo test ./..."]
    T --> BUILD["build\ncross-compile Go → arm64"]
    T --> SEC["security\nTrivy fs scan → CRITICAL,HIGH"]
```

#### Staging — `release.yml`

Triggered on push to `master`. Runs semantic-release to determine the next version, builds the Lambda binary, and deploys to the staging environment.

```mermaid
flowchart TD
    T["push to master"] --> SETUP["setup\nstaging"]
    T --> VERSION["version\nsemantic-release → tag"]
    SETUP --> BUILD["build\ncross-compile Go → arm64\nupload function.zip"]
    VERSION --> BUILD
    BUILD --> DEPLOY["deploy\nAWS OIDC auth\nSSM config lookup\nS3 upload → Lambda update"]
    DEPLOY --> NOTIFY["notify\nDiscord (always)"]
    BUILD -.-> NOTIFY
```

#### Production — `publish.yml`

Triggered when a GitHub release is published. Builds from the release tag and deploys to the production environment.

```mermaid
flowchart TD
    T["release published"] --> SETUP["setup\nproduction"]
    SETUP --> BUILD["build\ncross-compile Go → arm64\nupload function.zip"]
    BUILD --> DEPLOY["deploy\nAWS OIDC auth\nSSM config lookup\nS3 upload → Lambda update"]
    DEPLOY --> NOTIFY["notify\nDiscord (always)"]
    BUILD -.-> NOTIFY
```
