---
status: accepted
date: 2026-12-26
---

# Bookkeeping is single entry on a cash basis

## Context

solobill records what a sole trader was paid, and later what they spent. The income surplus statement (EÜR) is the report these records have to feed. It asks for income and expenses by the date of payment (§ 11 EStG) and for no balance sheet.

## Options

- Double entry: every booking names two accounts and a balance sheet follows from them. It needs a chart of accounts, and a sole trader with an EÜR has no use for most of it.
- Single entry: a booking names what was paid, when, from or to which money account, and in which category.

## Decision

Single entry on a cash basis. A booking has a head and one line per category and VAT rate.

## Consequences

- Bookings are append-only. A new row reverses a booking.
- The keys of the categories are fixed: stored bookings name them.
- A write-off is not a booking, because no money moves.
- A DATEV export has to derive the counter account from the money account and the category.
- A business that must keep balance sheets cannot use solobill for its books.
