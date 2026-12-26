---
status: accepted
date: 2026-12-26
---

# The secrets of the bank connection are sealed in the database

## Context

Each business has an application at Enable Banking with a private key of its own, which an owner adds in the app. A consent gives a session, which reads the accounts for months. The server needs both while nobody is signed in.

## Options

- A Kubernetes Secret or a setting for each application. Only the operator could add or change one.
- Plain text in the database. Every dump would hold the keys.
- Encrypted in the database with a key of the operator.

## Decision

The server encrypts the private key and the session with AES-256-GCM under `SOLOBILL_SECRETS_ENCRYPTION_KEY` and stores only that. Each value is bound to its row. The row records which key it was sealed with.

## Consequences

- Without the key the bank connection is off, and files are imported as before.
- A lost or changed key means that every business removes its connections and its application and adds them again.
- A backup needs the key too, kept apart from the dump.
- There is no rotation of the key.
