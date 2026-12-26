---
status: accepted
date: 2026-12-26
---

# A closed year is locked in the database and an owner can open it again

## Context

The figures of a filed year have to stay as they were filed. Bookings, assets, assignments to a year and amounts entered by hand can all change them, and imports will add bookings. A reversal keeps the date of the entry it reverses, so a mistake found later cannot be corrected in a year that stays closed.

## Options

- The services refuse a change to a closed year.
- Triggers of PostgreSQL refuse it, for every write.
- A close is final.
- An owner opens a closed year again with a reason.
- The lock of an asset compares the figures before and after, or refuses by the first year of the asset.

## Decision

Triggers refuse what would change a closed year and raise SQLSTATE `SB001` with the year. A close takes the lock of the business, and every trigger waits for it. An owner opens a year again with a reason. Who closed and opened it, and the figures of every close, stay. An asset, its reversal and a disposal are refused when any year from their first one on is closed. Write-offs stay possible, because no money moves.

## Consequences

- A new table whose rows change the figures of a year needs a trigger of `solobill_guard_year`.
- Every write that adds a booking locks the business before anything else.
- An old asset that is entered late takes the first open year as its opening year.
- A stored close is read with `euer.FiguresV1`, which never changes shape.
