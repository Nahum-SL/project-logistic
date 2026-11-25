# Vehicles Module

## Purpose

The `vehicles` module manages individual physical vehicles acquired through purchase items.

A purchase item represents a quantity of units purchased. A vehicle represents one individual physical unit and is linked to exactly one purchase item.

The module is responsible for registering vehicles, retrieving individual vehicles, listing vehicles, and listing vehicles associated with a purchase item.

## Architectural Role

This module belongs to the application layer of the `project-logistic` modular monolith.

It follows the internal dependency flow:

```text
HTTP Request
    |
    v
Handler
    |
    v
Service
    |
    v
Repository
    |
    v
MariaDB
```

- **Handler:** HTTP routing, request decoding, query/path parsing, response serialization, and HTTP error mapping.
- **Service:** input validation, normalization, pagination defaults, and application-level rules.
- **Repository:** SQL queries, persistence, transaction management, and database error translation.
- **Model:** domain structures, input types, repository contract, and domain errors.

The module does not own purchase or purchase-item creation. It depends on the existing `purchase_items` table and its foreign key relationship.

## Package Structure

| File | Responsibility |
|---|---|
| `model.go` | Vehicle model, input types, repository interface, and domain errors |
| `service.go` | Validation, normalization, pagination, and application rules |
| `repository.go` | SQL persistence, transactions, row scanning, and database error mapping |
| `handler.go` | HTTP endpoints, request parsing, response handling, and status mapping |
| `service_test.go` | Service validation and behavior tests |
| `repository_test.go` | Repository SQL and transaction tests using `sqlmock` |
| `handler_test.go` | HTTP handler behavior and error mapping tests |

## Domain Model

A vehicle contains:

- `id`: database-generated identifier.
- `purchase_item_id`: required reference to the purchase item.
- `identifier_type`: optional identifier classification.
- `vehicle_identifier`: optional identifier value.
- `brand`: optional brand.
- `model`: optional model.
- `manufacturing_year`: optional manufacturing year.
- `color`: optional color.
- `created_at` and `updated_at`: database-managed timestamps.

Nullable database fields are represented with pointers in the Go model. This preserves the distinction between SQL `NULL` and a populated value.

### Identifier Invariant

`identifier_type` and `vehicle_identifier` must either both be absent or both be present and nonblank.

The service validates this rule before persistence. The database also enforces the paired-nullability and nonblank invariant through a `CHECK` constraint.

The database has a unique constraint on `(identifier_type, vehicle_identifier)`. The effective comparison behavior also depends on the column collation.

## Quantity Integrity

A purchase item's `quantity` is the maximum number of individual vehicles that can be registered against it.

The repository enforces this invariant inside the vehicle creation transaction:

1. Begin a database transaction.
2. Lock the parent `purchase_items` row using `SELECT ... FOR UPDATE`.
3. Read the number of vehicles already associated with that item.
4. Reject creation if the current count is greater than or equal to the purchased quantity.
5. Insert the vehicle.
6. Retrieve the inserted record within the transaction.
7. Commit the transaction.

Locking the parent row serializes concurrent vehicle creation attempts for the same purchase item. This prevents concurrent requests from independently observing available capacity and exceeding the purchased quantity.

Different purchase items can still be processed concurrently because the lock is scoped to the corresponding parent row.

This guarantee depends on using a transactional storage engine and executing the locking query and insert within the same transaction.

## Database Relationship

```text
purchases
    |
    | 1:N
    v
purchase_items
    |
    | 1:N
    v
vehicles
```

The `vehicles.purchase_item_id` foreign key references `purchase_items.id`.

The relationship uses restrictive deletion behavior. The module does not implement physical deletion of vehicles or purchase items.

The database generates vehicle IDs and manages timestamps.

## HTTP API

All endpoints are registered under `/api/v1`.

| Method | Endpoint | Responsibility |
|---|---|---|
| `POST` | `/vehicles` | Register an individual vehicle |
| `GET` | `/vehicles` | List vehicles with pagination |
| `GET` | `/vehicles/{id}` | Retrieve one vehicle |
| `GET` | `/purchase-items/{id}/vehicles` | List vehicles belonging to a purchase item |

### Pagination

List endpoints accept:

- `limit`: defaults to `20`, maximum `100`.
- `offset`: defaults to `0`, must not be negative.

The service normalizes pagination values. Invalid query parameters are rejected by the HTTP handler.

### Vehicle Creation

The creation request requires a valid `purchase_item_id`.

Optional vehicle attributes include the identifier pair, brand, model, manufacturing year, and color.

The service normalizes optional strings by trimming whitespace. Empty optional strings become absent values.

The manufacturing year is limited to the range supported by the database column and service validation.

The database generates the vehicle ID and timestamps.

## Error Handling

The service and repository expose domain errors that the handler translates into HTTP responses.

The handler uses stable public messages for known domain errors. Internal database error details are never returned to API clients.

| Condition | HTTP status | Public message |
|---|---:|---|
| Invalid request or validation failure | `400 Bad Request` | Validation error message |
| Vehicle not found | `404 Not Found` | `vehicle not found` |
| Purchase item not found during scoped listing | `404 Not Found` | `purchase item not found` |
| Purchase item not found during creation | `422 Unprocessable Entity` | `purchase item not found` |
| Purchased quantity already fully registered | `409 Conflict` | `purchase item vehicle quantity exceeded` |
| Duplicate vehicle identifier | `409 Conflict` | `vehicle identifier already exists` |
| Unexpected internal error | `500 Internal Server Error` | `internal server error` |

Database errors are translated into domain errors by the repository. The handler uses `errors.Is` to identify these errors without exposing their underlying database details.

Unexpected errors are logged internally with their operation context. Their details must not be exposed in API responses.

## Dependencies and Boundaries

The module depends on:

- Go standard library packages for context, HTTP, SQL, logging, and validation support.
- The shared MariaDB connection provided by `platform/database`.
- The existing `purchase_items` table.
- The MySQL driver used by `database/sql`.

The module does not directly construct database connections, read environment variables, or start an HTTP server.

The composition root (`cmd/api/main.go`) creates the repository, service, and handler, then injects the handler into `platform/httpserver`.

## Testing Strategy

Run the module tests:

```bash
go test ./internal/vehicles
```

Run static analysis:

```bash
go vet ./internal/vehicles
```

Run the complete backend test suite:

```bash
go test ./...
go vet ./...
```

Repository tests use `sqlmock` to validate SQL interactions, transaction boundaries, error translation, and failure paths.

These tests do not prove MariaDB's real locking behavior or concurrent transaction semantics. Those guarantees must also be validated through database integration tests.

### Concurrency Integration Validation

Concurrent vehicle creation was manually validated against the running API and MariaDB.

The test submitted eight simultaneous HTTP requests targeting the same purchase item, which had a purchased quantity of one and no previously registered vehicles.

Expected results:

- Exactly one request returns `201 Created`.
- The remaining seven requests return `409 Conflict`.
- Exactly one vehicle is persisted for the purchase item.
- No unexpected server errors occur.

The test passed with these results.

This validates the interaction between the repository transaction, `SELECT ... FOR UPDATE`, and MariaDB's row-level locking behavior under concurrent requests.

This was a manual integration test, not an automated Go test. Repeat it against a dedicated test database when validating future changes to transaction or quantity enforcement logic.

## Current Scope and Limitations

Implemented:

- Vehicle creation.
- Vehicle retrieval by ID.
- Paginated vehicle listing.
- Vehicle listing scoped to a purchase item.
- Identifier uniqueness handling.
- Purchased quantity enforcement during concurrent creation attempts.
- Input validation and database error mapping.

Not implemented:

- Vehicle updates or deletion.
- Vehicle lifecycle/status management.
- Transfers, assignments, or movements.
- Vehicle documentation.
- Purchase item quantity modification workflows.
- Authentication and authorization.

Do not assume these workflows exist when extending this module. New behavior should be introduced through explicit domain requirements and must preserve purchase traceability and quantity integrity.
