# Application Architecture

## Scope

This document describes the structure of the Go backend: its modules, how they depend on each other, how the application is assembled at startup, how HTTP requests are routed, and which cross-cutting concerns exist and which do not.

Document storage is described in `document-storage-architecture.md`, deployment in `deployment-architecture.md`, and the contract of each module in its own `README.md` under `backend/internal/<module>/`.

Status terms follow `README.md` (`Implemented`, `Verified`, `Deployed`, `Planned`). Verification always names the environment.

Reviewed against `main` on 2026-12-03. The dependency picture is `diagram/application.mmd`. The decision behind this structure is `decision/ADR-001-modular-monolith.md`.

## Overview

The backend is a **modular monolith**: one Go binary, one MariaDB database, and four business modules that live as separate packages. It exposes a JSON HTTP API under `/api/v1`.

| Aspect | Choice |
|---|---|
| Language and HTTP | Go, standard library `net/http` with `ServeMux` |
| Database access | `database/sql` with the `go-sql-driver/mysql` driver; hand-written SQL, no ORM |
| Object storage | AWS SDK for Go v2, confined to one package |
| Logging | `log/slog`, JSON to standard output |
| Configuration | Environment variables |

## Structure

| Package | Responsibility | Implementation | Status |
|---|---|---|---|
| `cmd/api` | Process entry point and composition root; `healthcheck` subcommand | `backend/cmd/api/` | Implemented, Verified (Local, Floci) |
| `internal/suppliers` | Supplier registry | `backend/internal/suppliers/` | Implemented, Verified (unit tests) |
| `internal/purchases` | Purchases and their items | `backend/internal/purchases/` | Implemented, Verified (unit and integration tests) |
| `internal/vehicles` | Vehicles linked to purchase items | `backend/internal/vehicles/` | Implemented, Verified (unit and integration tests) |
| `internal/documents` | Document metadata, links to purchases and vehicles, presigned file upload and download | `backend/internal/documents/` | Implemented, Verified (unit and integration tests; smoke on Floci) |
| `internal/platform/httpserver` | Route table, health endpoints, server timeouts | `backend/internal/platform/httpserver/` | Implemented, Verified (unit tests) |
| `internal/platform/httpx` | Shared JSON decoding and error responses | `backend/internal/platform/httpx/` | Implemented, Verified (unit tests) |
| `internal/platform/config` | Reads and validates environment settings | `backend/internal/platform/config/` | Implemented, Verified (unit tests) |
| `internal/platform/database` | Opens and checks the connection pool | `backend/internal/platform/database/` | Implemented, Verified (unit tests) |
| `internal/platform/objectstore` | S3 presigned URLs and object metadata | `backend/internal/platform/objectstore/` | Implemented, Verified (unit tests; smoke on Floci) |
| `internal/testutil/mariadbtest` | Test helper that starts MariaDB for integration tests | `backend/internal/testutil/mariadbtest/` | Implemented |

## Module layering

Each business module follows the same layers, one file each:

```text
HTTP request -> handler.go -> service.go -> repository.go -> MariaDB
                 (HTTP)       (rules)         (SQL)
                          model.go: types, inputs, domain errors
```

- The **handler** decodes the request, calls the service and maps domain errors to HTTP statuses. Internal error detail is logged and never returned.
- The **service** validates and normalizes input and enforces business rules.
- The **repository** runs SQL, owns transactions and translates database errors into domain errors.
- Dependencies point inward through small interfaces: the service depends on a repository interface declared in the module, and the HTTP server depends on `http.Handler` and a `DBPinger` interface, not on concrete modules.

## Dependency rules

Verified on 2026-12-03 from the import graph of production code (`go list`):

- **No business module imports another business module.** `suppliers`, `purchases`, `vehicles` and `documents` import only `platform/httpx`; `documents` also imports `platform/objectstore`.
- `platform/database` and `platform/objectstore` import `platform/config`. `platform/httpserver` imports no internal package.
- `cmd/api` is the only place that imports every package.

References between modules exist only in the database: foreign keys connect their tables, and `documents` reads the parent tables of purchases and vehicles directly to check that a parent exists. The application code does not call across modules.

To re-verify, run from `backend/`:

```bash
go list -f '{{ $p := .ImportPath }}{{ range .Imports }}{{ $p }} {{ . }}{{"\n"}}{{ end }}' ./... \
  | grep 'project-logistic/backend/internal' | sed 's|project-logistic/backend/||g'
```

Status: Implemented, Verified by inspection on 2026-12-03. The rule is **not enforced automatically** (see Known gaps).

## Application assembly

`cmd/api/main.go` builds the application by hand, with no dependency injection framework:

1. Load and validate configuration.
2. Create a context cancelled by `SIGINT` or `SIGTERM`.
3. Open the database pool.
4. For each module, build `Repository` from the pool, `Service` from the repository, and `HTTPHandler` from the service and the logger.
5. For `documents`, add the object store as an option only when storage is configured. Otherwise log a warning; the file endpoints then answer `503`.
6. Build the route table with the four handlers and start the HTTP server.
7. On shutdown, stop accepting connections and wait up to 10 seconds for in-flight requests.

Status: Implemented, Verified (Local, Floci).

## HTTP layer

`httpserver.NewHandler` registers the routes on a `ServeMux`:

| Route | Owner |
|---|---|
| `GET /health/live` | httpserver; always `200` while the process runs |
| `GET /health/ready` | httpserver; `200` when the database answers a ping within 3 seconds, otherwise `503` |
| `/api/v1/suppliers`, `/api/v1/suppliers/` | suppliers |
| `/api/v1/purchases`, `/api/v1/purchases/` | purchases |
| `/api/v1/vehicles`, `/api/v1/vehicles/` | vehicles |
| `/api/v1/purchase-items/` | vehicles |
| `/api/v1/documents`, `/api/v1/documents/` | documents |
| `/api/v1/purchases/{id}/documents`, `/api/v1/vehicles/{id}/documents` | documents |

The last two patterns are more specific than the `purchases` and `vehicles` prefixes, so `ServeMux` selects them. This is covered by `routing_test.go`.

Server timeouts: 5 s to read headers, 10 s to read the request, 15 s to write the response, 60 s idle. They are set in `httpserver.New`.

## Cross-cutting concerns

| Concern | State |
|---|---|
| Structured logging (JSON, `slog`) | Implemented. Handlers log unexpected errors with their operation context |
| Error handling | Implemented. Domain errors matched with `errors.Is`; internal detail is never exposed in responses |
| Input validation | Implemented in each service and in `httpx` for the transport level |
| Configuration | Implemented. Environment variables, validated at startup, failing fast on invalid values |
| Graceful shutdown | Implemented, Verified (Floci: task replaced with clean shutdown logs) |
| Health checks | Implemented, Verified (Local, Floci) |
| Authentication and authorization | **Not implemented.** Every endpoint is open |
| Request logging, request IDs, panic recovery | **Not implemented.** `httpserver.NewHandler` installs no middleware |
| Metrics and tracing | Not implemented |
| Rate limiting, CORS | Not implemented |

## Data access

All persistence is hand-written SQL through `database/sql`. Multi-statement operations (a document and its links, a purchase and its items) run in one transaction. The schema is versioned in `backend/migrations/` and applied with `golang-migrate`; the application account cannot change the schema.

## Testing

| Level | What it covers | Where |
|---|---|---|
| Unit | Services, handlers (`httptest`), repositories with `sqlmock`, platform packages | `*_test.go` in each package |
| Integration | Repositories against a real MariaDB started with testcontainers, behind the `integration` build tag | `purchases`, `vehicles`, `documents` |
| End to end | Smoke script against a running API, covering the full document flow | `scripts/smoke-documents.sh` |

All of them run in CI (`.github/workflows/ci.yml`); the smoke script is run manually against Local and Floci.

## Known gaps

- **Module boundaries are not enforced automatically.** Today they hold, but nothing fails if a future change makes one module import another. A check over the import graph in CI would make the rule permanent.
- **`suppliers` has no integration tests and no module README**, unlike the other three modules. Its repository has only `sqlmock` tests.
- **No middleware layer.** Without request logging or panic recovery, a failure in a handler leaves no per-request trace, and the Go server handles a panic by closing the connection.
- **No authentication or authorization** (see `document-storage-architecture.md` for the impact on file access).
- **`backend/internal/modules/` is an empty directory** present only on one machine: Git does not track empty directories, so it is not part of the repository. It carries no architecture and can be deleted.

## Related documents

- `diagram/application.mmd`: package dependencies.
- `decision/ADR-001-modular-monolith.md`: why the backend is a modular monolith.
- `document-storage-architecture.md`: the documents module and object storage.
- `backend/internal/documents/README.md`, `backend/internal/purchases/README.md`, `backend/internal/vehicles/README.md`: module contracts.