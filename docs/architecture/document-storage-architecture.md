# Document Storage Architecture

## Scope

This document describes how `project-logistic` stores the files that belong to a document: how they are uploaded, verified, linked to metadata and downloaded, and which controls protect that path.

It covers the application side and the S3 permissions it relies on. Network topology is described in `networking-architecture.md`; operational procedures are in `docs/infraestructure/`.

Status terms follow `README.md` (`Implemented`, `Verified`, `Deployed`, `Planned`). Verification always names the environment.

Reviewed against `main` on 2026-12-02.

## Summary

Files never pass through the API. The API issues short-lived presigned URLs so that the client talks to object storage directly, then verifies the stored object before it persists any metadata.

```text
Client ──(1) ticket──▶ Documents Service ──presign (local signing)──▶ Object Store
Client ──(2) PUT────────────────────────────────────────────────────▶ Amazon S3
Client ──(3) register──▶ Documents Service ──HeadObject──▶ Amazon S3
                                         └──INSERT──────▶ MariaDB
Client ──(4) download──▶ Documents Service ──presign──▶ Client ──GET──▶ Amazon S3
```

The sequence is drawn in full in `diagram/document-storage.mmd`.

## Components

| Component | Responsibility | Implementation | Status |
|---|---|---|---|
| Documents Service | Validates upload requests, generates storage keys, verifies stored objects, enforces domain rules | `backend/internal/documents/files.go`, `service.go` | Implemented, Verified (unit tests; smoke on Floci) |
| Documents HTTP handler | Upload ticket and download endpoints, error mapping, `Cache-Control: no-store` | `backend/internal/documents/files_handler.go`, `handler.go` | Implemented, Verified (unit tests; smoke on Floci) |
| Object Store | Presigned URLs and object metadata; the only package that imports the AWS SDK | `backend/internal/platform/objectstore/store.go` | Implemented, Verified (unit tests; smoke on Floci) |
| Storage settings | Bucket, region, endpoints, path style, URL lifetime | `backend/internal/platform/config/config.go`, `backend/.env.example` | Implemented |
| Metadata persistence | `storage_key` column with a unique index | `backend/migrations/000002_add_documents.up.sql`, `000003_unique_document_storage_key.up.sql` | Implemented, Deployed (local MariaDB, Floci RDS) |
| Amazon S3 bucket | Holds the file bytes under `documents/` | Created manually in Floci (`project-logistic-documents-local`) | Deployed (Floci). No IaC yet |
| ECS task role | Gives the running task access to the bucket | `deploy/ecs/bootstrap-iam.sh` | Deployed (Floci) |

## Workflow

### 1. Upload ticket

`POST /api/v1/documents/uploads` receives the declared `mime_type`, `file_size_bytes` and `checksum_sha256`.

- The type must be one of `application/pdf`, `image/jpeg`, `image/png`, `image/tiff`.
- The size must be between 1 byte and 50 MiB.
- The service generates the key (`documents/<uuid v4>`, from `crypto/rand`). Clients never choose it.
- The Object Store signs a PUT that binds the content type, the length and the SHA-256 checksum. Signing is local: no request is sent to S3.
- The response carries `storage_key`, `upload_url`, the headers the client must send, and `expires_at`.

### 2. Direct upload

The client sends the bytes to `upload_url`. The bytes never touch the API. S3 rejects a body whose checksum differs from the signed one.

### 3. Register the document

`POST /api/v1/documents` references the `storage_key`. Before inserting, the service:

1. Checks that the key matches the format the API issues.
2. Calls `HeadObject` through the Object Store and compares size, SHA-256 and content type with what the client declared. Fields the client omitted are filled from the stored object.
3. Rejects an object whose stored content type is not on the allow-list, even when nothing was declared.
4. Inserts the document and its links in one transaction. The unique index on `storage_key` makes a second document with the same key fail, which the API reports as `409`.

### 4. Download

`GET /api/v1/documents/{id}/download` returns a presigned GET URL that forces `Content-Disposition: attachment` with the original filename. The response is `Cache-Control: no-store`.

## Object Store abstraction

The Documents Service depends on a small `ObjectStore` interface (`PresignUpload`, `PresignDownload`, `Stat`) declared in the `documents` package. `objectstore.Store` implements it over Amazon S3. Unit tests replace it with a fake, so no test needs S3.

What the abstraction does and does not provide is recorded in `decision/ADR-002-object-storage-abstraction.md`.

## Metadata persistence

The `documents` table stores the reference, not the file:

- `storage_key VARCHAR(500) NULL`, unique, non-blank when present. Documents without a file keep `NULL`; several rows may be `NULL`.
- `file_size_bytes`, `mime_type` and `checksum_sha256` are copies of what S3 reported at registration time.

Linking tables to purchases and vehicles are described in `backend/internal/documents/README.md`.

## Security controls

| Control | Where | Status |
|---|---|---|
| Server-generated, unguessable keys; the format is validated on registration | Documents Service | Implemented, Verified (unit tests; smoke on Floci) |
| Content type allow-list and 50 MiB limit | Documents Service | Implemented, Verified (unit tests; smoke on Floci) |
| Signed checksum and length on the upload | Object Store | Implemented. Enforcement Verified on Floci (400 BadDigest). Not verified on AWS |
| Signed content type on the upload | Object Store | Implemented. **Not enforced by Floci** (see below). Not verified on AWS |
| Stored object checked against declared metadata before insert | Documents Service | Implemented, Verified (smoke on Floci) |
| One document per storage key | MariaDB unique index | Implemented, Verified (smoke on Floci, local MariaDB) |
| Presigned URL lifetime 1 minute to 1 hour, default 15 minutes | Storage settings | Implemented, Verified (unit tests) |
| Download forced as attachment, never cached | Object Store, handler | Implemented, Verified (smoke on Floci) |
| Credentials from the AWS SDK default chain only; no static keys in the task definition | `register-taskdef.sh` | Implemented, Verified (Floci task role credentials) |
| Task role limited to `s3:PutObject` and `s3:GetObject` on `documents/*`, plus `s3:ListBucket` with prefix `documents/*` | `deploy/ecs/bootstrap-iam.sh` | Implemented. Verified with the IAM simulator in Floci (`deploy/ecs/verify-iam.sh`). **Not verified on AWS** |

`s3:ListBucket` is required because, without it, S3 answers `403` instead of `404` for a missing key and the API would report an internal error instead of `file has not been uploaded`. Floci does not reproduce that behavior.

## Environments

| Environment | State |
|---|---|
| Local | API from `compose.yaml` talks to the Floci S3 endpoint (`http://floci:4566`) over `floci-net`. Presigned URLs use `http://localhost:4566`. **Verified** with `scripts/smoke-documents.sh` |
| Floci | The ECS task uses the task role and the same endpoints. **Deployed and Verified** with the same smoke test |
| AWS | **Planned.** Nothing has been deployed or validated. Endpoints stay empty and path style off |

Differences already found between Floci and AWS are listed in `docs/infraestructure/floci-vs-aws.md`. The two that matter here:

- Floci accepts an upload whose `Content-Type` differs from the signed one; AWS rejects it. The service-side content type check is what protects the system.
- Floci does not evaluate S3 identity policies, so the task role policy can only be checked with the simulator until it is tried on AWS.

## Known limitations

- **No authentication or authorization.** Anyone who can reach the API can request upload tickets and download URLs. This is the main gap in this area. Status: not implemented.
- **Presigned URLs are bearer credentials.** Whoever holds one can use it until it expires. Within that time, an upload URL can overwrite the same key. On AWS the signed checksum limits an overwrite to identical bytes; this has not been verified there.
- **Abandoned uploads.** A file uploaded but never registered stays in the bucket. A lifecycle rule is **Planned** (`docs/infraestructure/s3-documents-production.md`).
- **No deletion.** There is no endpoint that deletes a document or its file.
- **Content is not inspected.** The service checks size, checksum and declared type, not the bytes.
- **Bucket configuration is not in code.** Public access block, encryption, versioning, TLS-only policy and CORS are **Planned**; see `docs/infraestructure/s3-documents-production.md`.

## Related documents

- `diagram/document-storage.mmd`: end-to-end sequence.
- `decision/ADR-002-object-storage-abstraction.md`: why files go through presigned URLs and what the abstraction covers.
- `backend/internal/documents/README.md`: module contract, API and error table.
- `docs/infraestructure/floci-vs-aws.md`, `docs/infraestructure/s3-documents-production.md`: environment differences and the production checklist.