---
status: accepted
date: 2026-12-25
---

# A correction replaces the invoice

## Context

An issued invoice never changes, and solobill has to put a wrong one right. § 31 (5) UStDV allows a correction by a document that names only the missing or wrong details.

## Options

- Full replacement: a document of its own with all lines, which counts instead of the invoice.
- A document with differences: it names only what changed, and a reader adds both documents up.
- Negated lines: one document cancels the invoice line by line, and a new invoice follows.

## Decision

A correction is a full replacement. Its number is the number of the original with `-1`, `-2` and so on, and the newest issued one counts. A cancellation is a correction without lines and a total of 0. It ends the chain. A draft of a correction records the document it started from, and issuing fails when a newer one has been issued.

## Consequences

- Corrections take no number from the invoice series.
- The original stays as it is. That it was replaced is computed when it is read.
- There is no document that solobill titles "Gutschrift": § 14 (4) UStG uses that word for an invoice the recipient writes.
- A tax advisor has to confirm the suffix number and the cancellation without lines.
