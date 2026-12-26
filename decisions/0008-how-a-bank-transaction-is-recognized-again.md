---
status: accepted
date: 2026-12-26
---

# A bank transaction is recognized by its key within a format and by day and amount between formats

## Context

A person imports periods that overlap, and may import the same period as CSV and as CAMT.053. A transaction that is added twice can be booked twice. A transaction that is dropped by mistake is missing from the books. The two formats share no identifier and write names and purposes differently.

## Options

- The key of the source only: the reference of the bank, or all fields. The same payment from CSV and CAMT.053 is added twice.
- Day and amount only. Two payments of the same amount on one day from two files become one.
- The key within a format, and day and amount between formats.

## Decision

Within a format, a row is known by the reference of the bank with day and amount, or by all its fields when it has none. A counter keeps equal rows of one file apart. Between formats, each stored row of the other format with the same day and amount stands for one row of the file.

## Consequences

- A double stays when the two formats give different days for one payment.
- A payment is dropped as known when the other format holds only another payment with the same day and amount.
- A changed text of a transaction without a bank reference adds it again.
- The key of a stored row never changes, so a change of how it is computed needs a new way to know the old rows.
- The imported files are kept in PostgreSQL, so that the rows can be read again from their source.
