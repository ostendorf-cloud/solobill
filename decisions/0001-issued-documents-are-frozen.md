---
status: accepted
date: 2026-12-25
---

# Issued documents are frozen, their PDF is stored

## Context

A recipient holds the PDF of an invoice. What solobill shows later has to be that document, also after the business, the customer or the template has changed.

## Options

- Render again on each download: nothing to store, but a new template or renderer changes old invoices.
- Keep the PDF in an object store: keeps the database small, but adds a service with a backup of its own.
- Keep a frozen payload and the rendered PDF in PostgreSQL: the database grows by the files.

## Decision

The frozen payload is the authority. Its PDF is rendered once and kept in PostgreSQL. A new template does not change an old invoice. The files are small, and one backup of the database covers them.

## Consequences

- The shape of payload version 1 never changes. A new shape is a new version.
- The database refuses a change or a delete of an issued document and of its PDF.
- A template that has shipped stays in the code.
