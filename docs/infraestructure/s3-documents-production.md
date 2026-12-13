# S3 bucket for documents: production checklist

Not applied by any script yet. Floci cannot validate most of this.

- Block all public access (account and bucket level).
- Default encryption (SSE-S3, or SSE-KMS if key access must be auditable).
- Bucket policy denying requests without TLS (`aws:SecureTransport` false).
- Versioning: decide explicitly (overwrites become recoverable; storage and lifecycle cost change).
- Lifecycle: expire objects never referenced by a document (uploads that were never confirmed) and noncurrent versions.
- CORS only if a browser uploads directly; restrict origin, `PUT` and the signed headers.
- Task role policy as in `infra/floci/iam.tf` (`documents/*` + `ListBucket` with prefix); keep `ListBucket`, or a missing key becomes a 403 and the API answers 500.
- Check `aws s3api get-bucket-versioning` locally: Floci returns a `VersionId` on put.
- Real endpoint: leave `S3_ENDPOINT` and `S3_PUBLIC_ENDPOINT` empty and `S3_USE_PATH_STYLE=false`.