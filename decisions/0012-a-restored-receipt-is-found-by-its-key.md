---
status: accepted
date: 2026-12-26
---

# A restored receipt is found by its key

## Context

A sole trader has to keep receipts unchanged for years. They are up to 10 MiB each and come from outside, unlike the PDFs that solobill renders ([0001](0001-issued-documents-are-frozen.md)). [0004](0004-receipts-are-locked-in-an-object-store.md) locks them in an object store and asks a restore to keep the version IDs. An ordinary copy, such as `aws s3 sync`, gives every object a new one.

## Options

- Demand a copy that keeps the version IDs, as 0004 does: an ordinary copy leaves every receipt unreadable.
- Record the new version in an append-only table: a restore then writes to the database.
- Read by key when the recorded version is gone: no row changes, and size and SHA-256 still prove the file.

## Decision

solobill reads by key when the recorded version is gone. Size and SHA-256 in PostgreSQL prove the file, and the version ID only says where it was first stored. `solobill lock-files` locks a restored object again until the date of its row, in the mode of its row.

These parts of 0004 stay:

- Receipts and logos go into an S3 store with versioning and object lock. Invoice PDFs stay in PostgreSQL.
- A file is locked when it is uploaded, until eight full years after that year. Governance mode is the default, compliance mode a setting.
- The storage interface has no delete.
- PostgreSQL keeps the version, size and SHA-256, and a file is sent only when size and SHA-256 match.

## Consequences

- A wrong upload stays. The app asks for a confirmation before it uploads.
- Without a ready store, only the routes for files fail. A folder store serves development and locks nothing.
- No row changes at a restore.
- A restored object can be deleted until `lock-files` has run.
- A wrong object on top of a restored one is reported as `changed`, also when a good version lies below it.
