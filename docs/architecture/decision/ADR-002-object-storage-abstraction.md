# ADR-002: Object storage behind a small interface, with direct client uploads

- **Status:** Accepted
- **Date:** 2026-12-02
- **Scope:** `backend/internal/documents/`, `backend/internal/platform/objectstore/`

## Context

Documents have files (invoices, deeds, inspection reports) of up to tens of megabytes. The backend runs as an ECS task whose filesystem is read-only and short-lived, and the database should not carry file contents.

The first version of the documents module accepted a `storage_key` from the client and stored only that reference. This allowed any client to point a document at any key, including a key that belongs to another document, and nothing proved that a file existed.

The module also has to be testable without S3, and the project is rehearsed on an AWS emulator (Floci) before any real AWS deployment.

## Decision

1. **Files live in Amazon S3, not in MariaDB and not on the container filesystem.** The database keeps only the reference and a copy of the file's size, type and checksum.
2. **The client uploads and downloads directly to and from S3 using presigned URLs.** The API issues the URLs and never handles file bytes.
3. **The server generates storage keys** (`documents/<uuid v4>`) and the client can only send back a key the API issued.
4. **The API verifies the stored object before saving metadata** (`HeadObject`: existence, size, checksum, content type) and a unique index prevents a key from being linked twice.
5. **The documents module depends on a small interface** (`PresignUpload`, `PresignDownload`, `Stat`) declared in its own package. A single implementation, `objectstore.Store`, wraps the AWS SDK for Go v2 and is the only package that imports it.
6. **Configuration selects the endpoints**: an internal endpoint for calls made by the API and a public one written into presigned URLs, so the same code runs against Floci and AWS.

## Alternatives considered

| Alternative | Why it was not chosen |
|---|---|
| Upload through the API (multipart), then the API writes to S3 | Doubles the traffic, ties up API memory and connections for large files, and needs request limits and timeouts tuned for uploads. Presigned URLs avoid all of it |
| Store files in MariaDB as `BLOB` | Bloats backups and replication, and RDS storage costs more than S3 for the same bytes |
| Store files on the container or an attached volume | Tasks are replaced on every deploy; shared storage would be needed to keep several tasks consistent |
| Keep client-supplied keys and only validate their format | Does not prove that a file exists or that it belongs to the document |
| A generic multi-provider storage layer | No second provider is planned. It would add code and concepts with nothing to exercise them |

## Consequences

**Benefits**

- The API stays small and stateless; file size does not affect its memory use.
- The ownership risk of client-supplied keys is closed: keys are issued by the server, verified and unique.
- Tests use a fake store and need no S3.
- The AWS SDK is confined to one package, so an SDK upgrade or an endpoint change touches one place.

**Costs and limits**

- The abstraction is **narrow, not provider-neutral.** The `documents` package imports the `objectstore` package for its parameter and result types, and the operations (presigned PUT with signed checksum, `HeadObject`) mirror S3. Replacing S3 would mean implementing those semantics elsewhere and moving the shared types, not only writing a new adapter. The interface exists mainly for testability and to isolate the SDK.
- Registration costs one extra S3 call (`HeadObject`) per document with a file.
- A file uploaded and never registered remains in the bucket until a lifecycle rule removes it (**Planned**).
- A presigned URL is a bearer credential until it expires. Its lifetime is configurable (1 minute to 1 hour, default 15 minutes).
- The API has no authentication yet, so anyone who can reach it can request tickets.
- Correct permissions depend on the task role, including `s3:ListBucket` so that missing keys return `404` and not `403`.

## Verification

| Environment | Result |
|---|---|
| Unit tests | Service and handler tests with a fake store; Object Store tests |
| Floci (local API and ECS task) | End-to-end flow, unique key, mismatch cases and download pass in `scripts/smoke-documents.sh` |
| Floci differences | Signed content type is not enforced and S3 identity policies are not evaluated; both are covered by service-side checks and the IAM simulator. See `docs/infraestructure/floci-vs-aws.md` |
| AWS | **Not verified** |

## Related

- `docs/architecture/document-storage-architecture.md`
- `docs/architecture/diagram/document-storage.mmd`
- `docs/infraestructure/s3-documents-production.md`