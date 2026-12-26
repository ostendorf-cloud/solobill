---
status: accepted
date: 2026-12-26
---

# An imported document keeps its original PDF

## Context

The books of earlier years come into solobill with the invoices that were sent then. A recipient holds their PDF. Decision 0001 makes the frozen payload the authority and renders the PDF from it, but solobill has neither the lines of such an invoice nor the seller data of its day.

## Options

- Render a new PDF from the imported totals. It is not the document the recipient holds.
- Enter the lines and the seller of each old invoice and render them. It is much typing and the result still differs from the original.
- Keep the original PDF and freeze a payload that holds what the import says.

## Decision

For an imported document the original PDF is the authority, unlike decision 0001. It is stored in `document_pdfs` like every invoice PDF. The payload is version 2 with `imported` and `original`. It holds only what the table says, has no lines and an empty seller, because the seller data of that day is not known.

## Consequences

- An imported document is never an e-invoice.
- A correction written in solobill starts without lines.
- Its database row and its PDF never change, as of every issued document.
