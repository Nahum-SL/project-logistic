# Purchases Module

## Purpose

The `purchases` module manages purchase records and their associated purchase items.

A purchase represents a transaction with a supplier. Each purchase can contain zero or more items describing the products or units acquired.

The module is responsible for validating purchase input, persisting purchase records atomically, and exposing the purchase operations through the HTTP API.

## Architectural Role

The module follows the backend's layered architecture:

```text
HTTP Request
    |
    v
HTTP Handler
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

- **Handler:** Parses HTTP requests, validates transport-level input, and translates errors into HTTP responses.
- **Service:** Enforces domain validation and normalizes purchase data.
- **Repository:** Executes database operations and manages transactions.
- **MariaDB:** Persists purchases and their associated items.

The module does not depend on other business modules directly. Supplier existence is enforced through the database foreign key.

## Package Structure

| File | Responsibility |
|---|---|
| `model.go` | Domain models, input structures, repository interface, and domain errors |
| `service.go` | Purchase validation, normalization, and business rules |
| `repository.go` | SQL persistence, transactions, queries, and database error translation |
| `handler.go` | HTTP routes, request decoding, pagination parsing, and response mapping |
| `service_test.go` | Service validation and normalization tests |
| `repository_test.go` | Repository SQL and transaction tests |
| `handler_test.go` | HTTP contract and error-handling tests |

## Domain Model

### Purchase

A purchase contains:

- A supplier reference.
- A three-letter currency code.
- An optional exchange rate.
- An optional purchase date.
- A collection of purchase items.
- Creation and update timestamps.

### Purchase Item

A purchase item belongs to exactly one purchase and contains:

- A description.
- A purchased quantity.
- A unit price.
- Creation and update timestamps.

Purchase item quantities represent the number of units acquired. Individual physical vehicles are registered separately by the `vehicles` module.

## Domain Invariants

### Supplier Reference

Every purchase must reference an existing supplier.

The database enforces this relationship through a foreign key with restricted deletion.

### Currency

- Currency codes contain exactly three ASCII letters.
- Input is trimmed and normalized to uppercase.
- The default currency is `USD`.

The module does not currently maintain a currency catalog or validate currency codes against an external standard.

### Exchange Rate

- The exchange rate is optional.
- When provided, it must be greater than zero.
- Its supported precision is `DECIMAL(18,6)`.
- Input is normalized to six decimal places.

A missing exchange rate represents a pending value. Its business meaning and validation workflow have not yet been finalized.

### Purchase Date

The purchase date is optional.

When provided, the input must use `YYYY-MM-DD` format.

### Purchase Items

Each item must satisfy the following rules:

- Description is required after trimming whitespace.
- Description must not exceed 255 characters.
- Quantity must be greater than zero.
- Unit price must be a valid non-negative decimal.
- Unit price supports up to two decimal places and `DECIMAL(15,2)` precision.

A zero unit price is allowed.

The module does not persist a calculated line total. It can be derived from quantity multiplied by unit price.

An empty items collection is currently valid.

## Transactional Persistence

Creating a purchase and its items is an atomic operation.

The repository performs the following operations inside one database transaction:

1. Begin the transaction.
2. Insert the purchase header.
3. Retrieve the generated purchase ID.
4. Insert each purchase item using that ID.
5. Load the persisted purchase and its items.
6. Commit the transaction.

If an operation fails before the commit, the transaction is rolled back.

This prevents partially persisted purchases, such as a purchase header without all its requested items.

### Database Relationships

```text
suppliers
    |
    | 1:N
    v
purchases
    |
    | 1:N
    v
purchase_items
```

The database uses foreign keys with restricted deletion to preserve referential integrity.

## HTTP API

Base path: `/api/v1`

| Method | Endpoint | Description | Success |
|---|---|---|---|
| `POST` | `/purchases` | Create a purchase with its items | `201 Created` |
| `GET` | `/purchases` | List purchases | `200 OK` |
| `GET` | `/purchases/{id}` | Retrieve a purchase by ID | `200 OK` |

### Create Purchase

The endpoint requires `Content-Type: application/json`.

The request body is limited to 1 MiB. Unknown JSON fields and multiple JSON values are rejected.

Example:

```json
{
  "supplier_id": 10,
  "currency_code": "USD",
  "exchange_rate": "3.750000",
  "purchase_date": "2026-11-24",
  "items": [
    {
      "description": "Toyota Corolla Cross",
      "quantity": 2,
      "unit_price": "25000.00"
    }
  ]
}
```

The exchange rate and purchase date can be omitted.

### List Purchases

Supported query parameters:

| Parameter | Default | Constraints |
|---|---:|---|
| `limit` | `20` | Between 1 and 100 |
| `offset` | `0` | Must not be negative |

Example:

```http
GET /api/v1/purchases?limit=20&offset=0
```

The repository loads purchase items in a grouped query rather than executing one item query per purchase. This avoids the N+1 query pattern.

### Retrieve Purchase

Example:

```http
GET /api/v1/purchases/42
```

The ID must be a positive unsigned integer.

## Error Handling

The service and repository expose domain errors that the handler translates into HTTP responses.

| Condition | HTTP status | Public message |
|---|---:|---|
| Invalid request or domain validation | `400 Bad Request` | Validation error message |
| Purchase not found | `404 Not Found` | `purchase not found` |
| Supplier not found during creation | `422 Unprocessable Entity` | `supplier not found` |
| Unexpected internal error | `500 Internal Server Error` | `internal server error` |

The repository translates relevant database errors into domain errors.

Unexpected errors are logged internally. Database details and internal error information must not be exposed in API responses.

## Dependencies and Boundaries

The module depends on:

- Go standard library.
- `database/sql` for database access.
- `github.com/go-sql-driver/mysql` for MariaDB connectivity.

The repository depends on the database connection provided by the platform layer.

The module does not own:

- Supplier management.
- Individual vehicle registration.
- Vehicle documentation.
- Payments or accounting.
- Purchase approval or lifecycle status.

These responsibilities belong to their respective modules or remain outside the current implementation scope.

## Testing Strategy

The module uses three testing levels:

### Service Tests

Validate:

- Required supplier reference.
- Currency normalization and validation.
- Exchange-rate validation and decimal normalization.
- Purchase-date parsing.
- Item description, quantity, and unit-price validation.
- Default values and normalized domain data.

### Repository Tests

Use `go-sqlmock` to verify:

- Purchase and item insertion.
- Transaction commit and rollback.
- Database error translation.
- Purchase retrieval.
- Listing and item loading.
- Empty item collections.

These tests validate expected SQL interactions without requiring a running MariaDB instance.

### Handler Tests

Use `net/http/httptest` to validate:

- Successful purchase creation.
- Content-Type enforcement.
- Malformed JSON and unknown fields.
- Multiple JSON values and oversized request bodies.
- Domain validation and error translation.
- Purchase retrieval and invalid IDs.
- Default and custom pagination.
- Invalid and duplicated query parameters.
- Protection against exposing internal errors.

Run the module tests and static analysis:

```bash
go test ./internal/purchases
go vet ./internal/purchases
```

Run the complete backend validation:

```bash
go test ./...
go vet ./...
```

## Current Scope and Limitations

The current implementation supports purchase creation, retrieval, and listing.

The following capabilities are not implemented:

- Purchase updates.
- Purchase cancellation or deletion.
- Purchase approval workflows.
- Purchase lifecycle statuses.
- Item updates or removal.
- Exchange-rate confirmation and validation workflow.
- Payment registration and reconciliation.
- Purchase totals persisted in the database.

Physical deletion is not exposed through the module.

Future changes to purchase lifecycle and financial behavior must preserve transactional consistency and referential integrity.
