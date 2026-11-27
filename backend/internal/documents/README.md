# Documents Module

## Purpose

The `documents` module manages document metadata and associates each document with purchases and vehicles.

A document represents a record such as an invoice, a title deed, or an inspection report. The module stores the document's descriptive metadata and the reference to where the file lives (`storage_key`). **It does not store or serve file contents.**

A single document can be associated with several purchases and several vehicles, and a purchase or vehicle can have several documents (many-to-many).

The module is responsible for validating document input, persisting documents and their associations atomically, and exposing the document operations through the HTTP API.

## Naming

The Go package is named `documents`, not `documentation`.

`go/build` treats files that declare `package documentation` as documentation-only files and silently places them in `IgnoredGoFiles`. The symptom is the misleading error `build constraints exclude all Go files`, even though no build constraint exists. Do not rename the package to `documentation`.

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

- **Handler:** Parses HTTP requests, validates transport-level input, and translates domain errors into HTTP responses.
- **Service:** Enforces domain validation and normalizes document data.
- **Repository:** Executes SQL, manages transactions, and translates database errors into domain errors.
- **MariaDB:** Persists documents and their associations.

The module does not import the `purchases` or `vehicles` packages. Parent existence is enforced by foreign keys on write, and by direct existence queries on the parent tables for scoped listings.

## Package Structure

| File | Responsibility |
|---|---|
| `model.go` | Domain models, input structures, repository interface, and domain errors |
| `service.go` | Document validation, normalization, pagination defaults, and business rules |
| `repository.go` | SQL persistence, transactions, grouped association loading, and database error translation |
| `handler.go` | HTTP routes, request decoding, pagination parsing, and response mapping |
| `service_test.go` | Service validation and normalization tests |
| `repository_test.go` | Repository SQL and transaction tests using `sqlmock` |
| `handler_test.go` | HTTP contract and error-handling tests |

The routes that nest documents under `/purchases/{id}` and `/vehicles/{id}` are owned by this module but registered in `internal/platform/httpserver`. See [HTTP API](#http-api).

## Domain Model

### Document

A document contains:

- `id`: database-generated identifier.
- `document_type`: required classification, free text.
- `document_number`: optional document number.
- `title`: required title.
- `issue_date` and `expiration_date`: optional dates.
- `original_filename`: optional name of the uploaded file.
- `mime_type`: optional media type.
- `file_size_bytes`: optional file size.
- `storage_key`: optional opaque reference to the stored file.
- `checksum_sha256`: optional SHA-256 digest of the file.
- `purchase_ids` and `vehicle_ids`: the associated purchases and vehicles.
- `created_at` and `updated_at`: database-managed timestamps.

Nullable database fields are represented with pointers in the Go model, which preserves the distinction between SQL `NULL` and a populated value. `purchase_ids` and `vehicle_ids` are never `nil` in responses; an empty association is serialized as `[]`.

## Domain Invariants

### Required Fields

- `document_type` is required after trimming whitespace and must not exceed 60 characters.
- `title` is required after trimming whitespace and must not exceed 200 characters.

### Associations

- A document must be associated with at least one purchase or one vehicle.
- `purchase_ids` and `vehicle_ids` each accept at most 100 IDs.
- IDs must be positive and must not contain duplicates within the same list.

The "at least one association" rule is enforced by the service only. The database cannot express it, because associations live in separate tables.

### Optional Strings

Optional strings are trimmed. A blank string becomes an absent value (`NULL`).

| Field | Maximum length |
|---|---:|
| `document_number` | 100 |
| `original_filename` | 255 |
| `mime_type` | 127 |
| `storage_key` | 500 |

### MIME Type

- Must use the `type/subtype` format. A bare token such as `invalid` is rejected.
- Parameters are discarded (`text/plain; charset=utf-8` is stored as `text/plain`).
- The stored value is lowercase.

The module checks syntax only. It does not validate against the IANA registry, and it does not verify that the file content matches the declared type.

### Checksum

- Must contain exactly 64 hexadecimal characters.
- Stored in lowercase.

The module does not verify the checksum against any file.

### Dates

- `issue_date` and `expiration_date` must use `YYYY-MM-DD`. Impossible dates such as `2026-02-30` are rejected.
- `expiration_date` must not be before `issue_date`. Equal dates are valid.

### File Size

`file_size_bytes` is an unsigned integer. Negative values are rejected at JSON decoding. There is no upper limit at this stage.

### Database Constraints

The database enforces non-blank `document_type`, `title`, `original_filename`, and `storage_key`, and a 64-character hexadecimal pattern for `checksum_sha256`. These act as a safety net behind the service validation.

## Transactional Persistence

Creating a document and its associations is an atomic operation.

The repository performs the following operations inside one database transaction:

1. Begin the transaction.
2. Insert the document.
3. Retrieve the generated document ID.
4. Insert all purchase associations with one multi-row `INSERT`.
5. Insert all vehicle associations with one multi-row `INSERT`.
6. Load the persisted document and its associations.
7. Commit the transaction.

If an operation fails before the commit, the transaction is rolled back. This prevents a document that exists without the associations that were requested for it.

Each association table has its own statement, so a foreign key violation (MariaDB error `1452`) identifies the missing parent without parsing the driver's error message:

| Failing statement | Domain error |
|---|---|
| `purchase_documents` insert | `ErrPurchaseNotFound` |
| `vehicle_documents` insert | `ErrVehicleNotFound` |

### Database Relationships

```text
purchases                          vehicles
    |                                  |
    | 1:N                              | 1:N
    v                                  v
purchase_documents                 vehicle_documents
    |                                  |
    | N:1                              | N:1
    +------------>  documents  <-------+
```

- `purchase_documents` and `vehicle_documents` are link tables with composite primary keys, which prevent the same association from being stored twice.
- All foreign keys use restricted deletion. The module does not implement physical deletion.

## HTTP API

Base path: `/api/v1`

| Method | Endpoint | Description | Success |
|---|---|---|---|
| `POST` | `/documents` | Create a document with its associations | `201 Created` |
| `GET` | `/documents` | List documents | `200 OK` |
| `GET` | `/documents/{id}` | Retrieve a document by ID | `200 OK` |
| `GET` | `/purchases/{id}/documents` | List documents of a purchase | `200 OK` |
| `GET` | `/vehicles/{id}/documents` | List documents of a vehicle | `200 OK` |

### Routing

`internal/platform/httpserver` assigns `/api/v1/purchases/` to the purchases module and `/api/v1/vehicles/` to the vehicles module. The two nested routes are registered explicitly for the documents handler:

```go
mux.Handle("/api/v1/purchases/{id}/documents", documentHandler)
mux.Handle("/api/v1/vehicles/{id}/documents", documentHandler)
```

These patterns are more specific than the module prefixes, so `ServeMux` selects them. The registration has no HTTP method on purpose: the documents handler answers `405 Method Not Allowed` itself. `httpserver/documents_routing_test.go` verifies the routing and guards the existing routes against regressions.

### Create Document

The endpoint requires `Content-Type: application/json`.

The request body is limited to 1 MiB. Unknown JSON fields and multiple JSON values are rejected.

Example:

```json
{
  "document_type": "Invoice",
  "document_number": "INV-001",
  "title": "Purchase invoice",
  "issue_date": "2026-11-25",
  "expiration_date": "2027-11-25",
  "original_filename": "invoice.pdf",
  "mime_type": "application/pdf",
  "file_size_bytes": 2048,
  "storage_key": "documents/2026/invoice.pdf",
  "checksum_sha256": "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
  "purchase_ids": [10],
  "vehicle_ids": [20, 21]
}
```

Only `document_type`, `title`, and at least one entry in `purchase_ids` or `vehicle_ids` are required.

### List Documents

Supported query parameters:

| Parameter | Default | Constraints |
|---|---:|---|
| `limit` | `20` | Between 1 and 100 |
| `offset` | `0` | Must not be negative |

Examples:

```http
GET /api/v1/documents?limit=20&offset=0
GET /api/v1/purchases/10/documents
GET /api/v1/vehicles/20/documents?limit=50
```

- Results are ordered by `id` descending (most recent first).
- Repeated or non-numeric query parameters are rejected.
- An explicit `limit=0` is treated as absent and uses the default.
- Associations are loaded with one grouped query per link table, not one query per document, which avoids the N+1 query pattern.
- Scoped listings return `404 Not Found` when the purchase or vehicle does not exist. An existing parent without documents returns `200 OK` with `[]`.

### Retrieve Document

Example:

```http
GET /api/v1/documents/42
```

The ID must be a positive unsigned integer.

## Error Handling

The service and repository expose domain errors that the handler translates into HTTP responses. The handler uses `errors.Is`, so wrapped errors keep their meaning without exposing database details.

| Condition | HTTP status | Public message |
|---|---:|---|
| Invalid JSON, unknown fields, multiple JSON values | `400 Bad Request` | `invalid JSON request body` |
| Domain validation, invalid ID, invalid query parameter | `400 Bad Request` | Validation error message |
| Missing or wrong `Content-Type` | `415 Unsupported Media Type` | `Content-Type must be application/json` |
| Request body larger than 1 MiB | `413 Request Entity Too Large` | `request body too large` |
| Document not found | `404 Not Found` | `document not found` |
| Purchase not found during scoped listing | `404 Not Found` | `purchase not found` |
| Vehicle not found during scoped listing | `404 Not Found` | `vehicle not found` |
| Purchase not found during creation | `422 Unprocessable Entity` | `purchase not found` |
| Vehicle not found during creation | `422 Unprocessable Entity` | `vehicle not found` |
| Method not supported on a route | `405 Method Not Allowed` | Standard `ServeMux` response |
| Unexpected internal error | `500 Internal Server Error` | `internal server error` |

Unexpected errors are logged internally with their operation context. Database details and internal error information must not be exposed in API responses.

## Dependencies and Boundaries

The module depends on:

- Go standard library.
- `database/sql` for database access.
- `github.com/go-sql-driver/mysql` for MariaDB connectivity and error translation.

The repository depends on the database connection provided by the platform layer.

The module reads the `purchases` and `vehicles` tables only to check that a parent exists before a scoped listing. It does not import those modules.

The module does not own:

- Purchase management.
- Vehicle registration.
- File storage, upload, or download.
- Authentication and authorization.

## Security Considerations

- **`storage_key` is client-supplied.** Any client can point a document at any storage key, including one that belongs to another document. This is acceptable only while there is no authentication and no real file storage. When the object storage integration is added, the server should generate the key and stop accepting it from the client.
- **The file is not verified.** `mime_type`, `file_size_bytes`, and `checksum_sha256` are declarations by the client. Nothing checks them against the actual file.
- **`storage_key` is opaque.** If it is ever mapped to a filesystem path, it must be sanitized against path traversal.
- **No authentication or authorization.** Every endpoint is open.

## Testing Strategy

The module uses three testing levels, plus a routing test in the HTTP server package.

### Service Tests

Validate:

- Required fields and maximum lengths.
- Association rules: at least one, positive, unique, and at most 100 IDs.
- MIME type, checksum, and date normalization.
- Expiration date ordering.
- Optional fields becoming absent values.
- Defensive copying of association slices.
- Pagination defaults and limits.

### Repository Tests

Use `go-sqlmock` to verify:

- Document and association insertion, including multi-row arguments.
- Transaction commit and rollback.
- Translation of foreign key errors into `ErrPurchaseNotFound` and `ErrVehicleNotFound`, without confusing one with the other.
- That generic failures, such as a deadlock, are not reported as a missing parent.
- Retrieval, nullable fields, and empty associations.
- Listing with grouped association loading and ordering.
- Scoped listings and parent existence checks.

These tests validate the expected SQL interactions without requiring a running MariaDB instance. They do **not** prove real foreign key behavior, real transaction semantics, or ordering. Those guarantees must also be validated against a real MariaDB instance.

### Handler Tests

Use `net/http/httptest` with the real service and a mock repository to validate:

- Successful creation.
- `Content-Type` enforcement.
- Malformed JSON, unknown fields, multiple JSON values, and oversized bodies.
- Domain validation and error translation.
- Retrieval and invalid IDs.
- Default and custom pagination.
- Invalid and duplicated query parameters on every list endpoint.
- Scoped listings and missing parents.
- Method restrictions.
- That internal errors are logged but never exposed in responses.

### Routing Test

`internal/platform/httpserver/documents_routing_test.go` verifies that the nested routes reach the documents handler and that the existing purchase, vehicle, and supplier routes are unaffected.

Run the module tests and static analysis:

```bash
go test ./internal/documents
go vet ./internal/documents
```

Run the complete backend validation:

```bash
go test ./... -race
go vet ./...
```

## Current Scope and Limitations

The current implementation supports document creation, retrieval, and listing, including scoped listing by purchase and by vehicle.

The following capabilities are not implemented:

- Document updates.
- Document deletion or archival.
- Adding or removing associations after creation.
- File upload, download, or object storage integration.
- Verification of the checksum, size, or MIME type against the file.
- Filtering by document type, number, or expiration date.
- Expiration alerts or expiring-soon queries.
- A catalog or enumeration of document types.
- Authentication and authorization.

Physical deletion is not exposed through the module.

Do not assume these workflows exist when extending this module. Future changes must preserve transactional consistency and referential integrity, and must address the `storage_key` ownership risk before any file storage is introduced.