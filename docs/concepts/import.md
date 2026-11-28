# Historic import

Documents, payments, expenses and the opening asset register of 2023 to 2026 enter solobill by one
import.

Issue #81 (I13). Written before any code. No code starts before the owner approves the format in
[../import.md](../import.md).

## Problem

- The owner issued invoices from 2023 on in another tool. Their numbers, such as `RE-2024-017`, are
  held by customers and must never be reissued.
- solobill's counter starts at 1. The first invoice of 2026 would collide with a number a customer
  already holds, or shift the sequence.
- The EÜR follows Zufluss. Without the payments of 2026 invoices and the 2026 expenses, the first
  report is wrong.
- The asset register starts empty. Depreciation of older assets and running Sammelposten is missing.
- Imported rows cannot go through the normal write paths. The issue path allocates a number, and
  an issued document is immutable.

## Goals

- Every row of an import file is checked before anything is written. The dry run lists every row,
  every error and every collision. It writes nothing to the ledger.
- A commit is one transaction. It writes everything or nothing.
- An imported document keeps its original number, is `imported = true` and never passes through
  `document_numbers`.
- After a 2026 import the next issued number of each type continues after the highest imported one.
- Importing the same file twice changes nothing. The second dry run reports every row as a collision.
- A document, payment, expense and asset row of another tenant is never read or written.
- Money is exact. Amounts are integer cents. No float, no locale dependent parse.
- Imported 2023 to 2025 records are read only and appear in no report.

## Non goals

- Bank import.
- Recomputing a tax year before 2026. Earlier years are records, not computations.
- Importing the original PDFs in the same request. They go through `POST /api/v1/files` first.
- A converter from the owner's old tool. The format is the contract, the export script is the owner's.
- Offers, other income and customers as entities of their own. See the open questions.

## Approach

- The format is [docs/import.md](../import.md): newline delimited JSON, one file per entity.
- `POST /api/v1/imports` takes the files as multipart parts, parses them and runs the dry run.
  The batch, its findings and the normalised rows are stored in `import_batches`.
- `POST /api/v1/imports/{id}/commit` re-runs every check inside its transaction, then writes in
  dependency order: customers, documents, payments, expenses, assets.
- A document enters through `ImportedDocumentRepository`: a draft with its lines, then one UPDATE
  to issued. No trigger is relaxed.
- The frozen payload is a `FrozenPayloadV1` with `imported` set. Its totals come from the row and
  `docpayload.Validate` checks the arithmetic.
- The importer lives in `internal/importer`. It is pure up to the repository calls, so the checks
  run in unit tests without Postgres.
- `import_batches` and the batch reference on imported rows are new migrations. Every table carries
  `tenant_id` and row level security.
- Each uploaded part is stored with its SHA-256. A part already committed in an earlier batch is a
  collision. That is what makes a repeated import a no-op.

## Format options

Every option carries the same fields. They differ in how a file is produced, read and checked.

- CSV per entity.
  - Pro: the owner can edit it in a spreadsheet. A row is a line, so errors carry a line number.
  - Con: nested data (VAT buckets, address, customer) needs flat columns or a second file.
  - Con: decimal comma, quoting, encoding and Excel's date and number guessing corrupt money.
- JSON, one document per entity.
  - Pro: nesting and strict decoding, as `api.Decode` already does.
  - Con: one syntax error fails the whole file. The dry run cannot list every row error.
  - Con: no line number for a row, only an array index.
- Newline delimited JSON per entity (recommended).
  - Pro: one row per line, so a malformed row is one row error and the dry run keeps going.
  - Pro: nesting, exact integers and strict decoding as in the API.
  - Pro: line numbers match the batch shape in `docs/api.md`.
  - Con: no spreadsheet editing. The owner generates it from a script or a CSV conversion.
- XLSX.
  - Rejected: a parser dependency, cell type guessing, and no way to read a file in a review.

## Alternatives

- Import through the existing routes (`POST /api/v1/documents`, issue). Rejected: the counter
  allocates the number, so the original number would be lost.
- Relax `documents_block_issued_mutation` for imports. Rejected: the issued guarantee must stay
  structural.
- A separate archive table for 2023 to 2025. Rejected: a second model for the same record, and a
  customer's chain of corrections would span two tables.
- Recompute totals from lines. Rejected: historic invoices carry totals as printed. Their line
  rounding is unknown, so a recomputation could differ from the PDF the customer holds.

## Open questions

Each line: question, recommendation, who decides.

1. Which format? Recommend newline delimited JSON per entity. Owner decides, and approves
   `docs/import.md` before step 2.
2. What does the owner's source data look like: a spreadsheet, a database export, PDFs only?
   It decides how much conversion work the format costs. Owner.
3. Seller identity of a 2023 to 2025 document: the current seller profile, or an override per
   row? Recommend the profile by default and an optional `seller` object per row. Owner.
4. How are customers matched? Recommend by `customer.number`, otherwise name and postal code,
   and create the customer when none matches. The dry run lists every created customer. Owner.
5. Do VAT amounts as printed have to equal VAT computed once per rate (`docpayload.Validate`)?
   An invoice that rounded per line can differ by a cent. Recommend refusing, with the expected
   figure in the error, until a real case exists. Changing it edits `internal/docpayload`. Owner.
6. Are offers imported? Recommend not: no offer of 2023 to 2025 needs the archive, and a 2026
   offer can be recreated. Owner.
7. Is other income (VAT refund, asset sale) imported? The batch summary in `docs/api.md` has no
   such count. Recommend a later entity if a 2026 row exists. Owner.
8. Is a payment dated before 2026 for a 2026 invoice possible, for example an advance payment?
   Recommend a row error, since the EÜR of 2025 is not computed. Owner.
9. Is a difference between a stated opening book value and the `internal/afa` figure an error or
   a warning? Recommend a warning: the filed EÜR of 2025 is the authority, not the schedule.
   Owner.
10. Which migration range? The issue names `20261121190000` to `20261121190099`, the standing
    decision for this work is `20261128100000` to `20261128199999`. Recommend the latter and an
    update of the reservation table by the contract issue. Maintainer.
11. `internal/numbering` has no function that reads the sequence number back out of a rendered
    number. Step 2 needs one, and the package is not owned by this issue. Recommend a small
    addition to `Template`. Maintainer.

## Related

- [solobill.md](solobill.md): "Imported documents and original numbers", "Number format",
  "Corrections", "Receipt storage and GoBD", "Depreciation scope".
- [../import.md](../import.md): the format.
- [../api.md](../api.md): "Historic import".
