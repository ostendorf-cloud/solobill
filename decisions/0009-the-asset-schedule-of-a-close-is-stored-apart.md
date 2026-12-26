---
status: accepted
date: 2026-12-26
---

# A close stores the asset schedule apart from the income surplus statement

## Context

A business with assets files Anlage AVEÜR with Anlage EÜR, so a close has to keep both as they were filed. Closes exist that stored the figures of Anlage EÜR only, and `euer.FiguresV1` never changes shape.

## Options

- A second version of the figures of Anlage EÜR that holds the schedule.
- A table of its own with one row per close.
- Columns of `year_closings` with a type and a hash of their own.

## Decision

`year_closings` has `asset_schedule` and `asset_schedule_sha256`, read with `euer.AssetScheduleV1`. They are NULL together for a close from before. The hash that the closing check returns covers both sets of figures.

## Consequences

- `AssetScheduleV1` never changes shape.
- An older close has no stored schedule. While its year stays closed, the schedule is computed from the register and shown as computed.
- A close is refused when either set of figures changed after the check.
