---
status: superseded
superseded_by: 0012-a-restored-receipt-is-found-by-its-key
date: 2026-12-26
---

# Receipts and logos are locked in an object store

## Context

A sole trader has to keep receipts unchanged for years. They are up to 10 MiB each and come from outside, unlike the PDFs that solobill renders ([0001](0001-issued-documents-are-frozen.md)).

## Options

- Keep them in PostgreSQL like the PDFs: one backup covers them, but the database grows fast and nothing outside the application locks a file against its owner of the schema.
- Keep them in an S3 store with versioning and object lock: the store refuses a delete, but it needs a bucket and a backup of its own.

## Decision

Receipts and logos go into an S3 store with object lock. A file is locked when it is uploaded, until eight full years after that year. Governance mode is the default, compliance mode a setting. The storage interface has no delete. PostgreSQL keeps the version, size and SHA-256, and a file is sent only when they match.

## Consequences

- A wrong upload stays. The app asks for a confirmation before it uploads.
- Without a ready store, only the routes for files fail. A folder store serves development and locks nothing.
- A restore of the bucket has to keep the version IDs.
- The invoice PDFs stay in PostgreSQL.
