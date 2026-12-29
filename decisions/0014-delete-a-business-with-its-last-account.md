---
status: accepted
date: 2026-12-29
---

# Delete a business with the account of its last member

## Context

A sole trader can be the only person with access to the books. Deleting the account leaves nobody who can open them.

## Options

- Refuse deletion until another person takes ownership. This would prevent a sole trader from leaving alone.
- Keep the business without anyone who can open it. This would retain records without a person to manage them.
- Delete the business with the account after explicit confirmation.

## Decision

Show each business without another member, offer its export and require confirmation. Check the set again at acceptance. A reader counts as another member. A business with other members keeps its records and must keep an owner.

## Consequences

The database allows deletion of issued documents and closed years only as part of this whole-business deletion. This limits “The database refuses a change or a delete of an issued document” in 0001 and “the figures of every close, stay” in 0007. Both records otherwise apply.

The file store keeps locked receipts and logos. The operator removes the prefix when the locks expire. Decision 0012 still applies in full.
