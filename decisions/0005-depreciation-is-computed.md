---
status: accepted
date: 2026-12-26
---

# Depreciation schedules are computed, not stored

## Context

The asset register feeds the EÜR over many years. A year that is filed has to show the same figures later.

## Options

- Store every year of a schedule when an asset is entered: the figures are fixed, but a disposal or a pool changes later years, and stored rows would have to change.
- Compute a schedule from the entry, its disposal and the rules of the law by date: nothing to keep in step, but a changed rule changes old figures.

## Decision

Schedules are computed. An entry and a disposal are never edited, a new row reverses one. A row of the law in `internal/depreciation` that has shipped never changes.

## Consequences

- A new rule of the law is a new row with its own dates.
- Closing a year stores the figures of that year.
- A change to the computation itself must not change the figures of an entry that exists.
