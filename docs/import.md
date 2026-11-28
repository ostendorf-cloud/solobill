# Import format

The format of `POST /api/v1/imports` (issue #81). The design and the options considered are in
[concepts/import.md](concepts/import.md). The flow and the batch shape are in
[api.md](api.md), "Historic import".

The owner has not approved this format yet. No importer code exists before that.

## Files

- Four optional multipart parts: `documents`, `payments`, `expenses`, `assets`.
- One example file per part is in [import-examples/](import-examples/).
- Encoding is UTF-8 without a byte order mark. Line ends are `\n` or `\r\n`.
- One JSON object per line. A blank line is skipped and still counts in line numbers.
- A line that is not one JSON object is an error of that line. The dry run goes on with the next line.
- An unknown field is an error of its line, as in `api.Decode`.
- Line numbers in the dry run are 1 based and per part.
- The whole request is limited to 10 MiB. The files hold rows, never PDFs.

## Types

- Amount: a JSON integer in cents, for example `119000`. A fraction, an exponent or a string is an
  error. Every amount is at most 100000000000.
- Rate: a JSON integer in permyriad, `1900` is 19.00 percent, `0` to `10000`.
- Date: a string `YYYY-MM-DD`, a real calendar date.
- Id: a lowercase UUID string.
- Text: at most the length the matching column allows, no control character.
- Number: an original number as the customer holds it. It must pass `numbering.ValidNumber`: ASCII
  letters, digits, `-`, `_`, `.` and `/`, at most 36 characters, not starting with `.`, `-` or `/`.
  `RE 2024 "17"` is a row error.

## Order and references

- The importer reads the parts in the order documents, payments, expenses, assets.
- A document row refers to another document, a payment row to a document, by original number.
- A reference names a row earlier in the same batch. The documents part counts as earlier than the
  payments part. A correction may also name an issued or imported document already in solobill.
- A payment names a document row of the same batch only. This keeps a repeated payment file from
  adding the payment twice.

## `documents`

One row per invoice or correction. The type `offer` is not imported.

| Field | Type | Required | Rule |
| --- | --- | --- | --- |
| `type` | `invoice` or `correction` | yes | |
| `original_number` | Number | yes | Unique in the batch and in the tenant, across both types |
| `number_value` | integer | no | Counter key override, 1 or higher, with `number_year` |
| `number_year` | integer | no | Counter key override, 2000 to 2100, with `number_value` |
| `issue_date` | Date | yes | The year decides archive or 2026, see below |
| `service_date_from` | Date | no | |
| `service_date_to` | Date | no | Needs `service_date_from`, not before it |
| `due_date` | Date | no | |
| `language` | `de` or `en` | no | Default `de` |
| `vat_regime` | `standard` or `kleinunternehmer` | yes | |
| `customer` | object | yes | See below |
| `customer_reference` | Text | no | At most 200 characters |
| `payment_terms` | Text | no | At most 1000 characters |
| `notes` | Text | no | At most 1000 characters |
| `seller` | object | no | Overrides the seller profile snapshot, see below |
| `totals` | object | yes | See below |
| `corrects` | Number | correction only | Original number of the invoice the chain starts with |
| `correction_seq` | integer | no | 1 to 999. Default: the next free sequence of the chain |
| `file_id` | Id | yes | A `files` row of this tenant with purpose `import_original` |

`customer`:

- `number` (optional), `name`, `vat_id` (optional).
- `address`: `street`, `line2` (optional), `postal_code`, `city`, `country_code`. The four others
  are required, as `docpayload.Validate` requires them.

`seller`, optional:

- `legal_name`, `address` as above, and one of `tax_number`, `vat_id`, `kleinunternehmer_id`.
- Without it the frozen payload carries the seller profile as it is at commit.

`totals`:

- `net_total_cents`: sum of the net amounts before the document discount.
- `document_discount_cents`: default 0.
- `vat`: at least one bucket `{rate_permyriad, net_cents, vat_cents}`. A document under the
  Kleinunternehmer regime has one bucket with rate 0.
- `grand_total_cents`: the amount payable.

Checks on the totals, all exact integer arithmetic:

- The bucket nets add up to `net_total_cents` minus `document_discount_cents`.
- Each bucket's `vat_cents` is its net times its rate, rounded half away from zero, once per bucket.
- `grand_total_cents` is the net after discount plus the sum of `vat_cents`.
- Under the Kleinunternehmer regime every `vat_cents` is 0.
- A failed check names the expected figure in the row error.

Correction rows:

- `corrects` is required and names an invoice that is in solobill or a row earlier in the batch.
  Any other value is a row error and the batch cannot be committed.
- The correction keeps its own `original_number`. The `-N` suffix rule does not apply.
- It carries the full corrected totals, never a difference.
- Its counter key is its original's, as for every correction.
- `corrects.id` of the frozen payload is the id of the original, found by that number.

Number key rule:

1. When `number_value` and `number_year` are set, they are used as given.
2. Otherwise, when `original_number` renders under the type's number template, the sequence and
   the year are read back from it. `RE-20260009` under `RE-{year}{seq:4}` is 9 of 2026.
3. Otherwise the year is the year of `issue_date` and the sequence is the last run of digits of
   `original_number`, without leading zeros. `RE-2024-017` is 17 of 2024.
4. A number without a digit and without an override is a row error.
5. A correction ignores these steps and repeats the key of its original.

Collisions, reported before the commit and again inside it:

- `original_number` equals the `display_number` of a document in solobill or an earlier row.
- The counter key `(type, number_year, number_value)` is taken, for a row that is not a correction.
- A part with the same SHA-256 was committed in an earlier batch.

Archive and 2026:

- A document with an `issue_date` before 2026 is an archive record. It is issued, so it is read
  only. No payment may name it. It never moves a counter and appears in no report.
- A document with an `issue_date` in 2026 or later counts for the counter. At commit the counter of
  its type is raised to the highest imported `number_value` of that year. It is never lowered.
- Under the standard regime and the Kleinunternehmer regime alike, the regime of a 2026 row must
  equal the regime period of its issue date, or the row is an error.

Stored values:

- `imported = true`, `original_number` and `display_number` both the original number.
- The frozen payload has `imported` set, `number` the original number, and `original` with the file
  id and the SHA-256 of that file.

## `payments`

Payments of imported 2026 invoices. They are what the EÜR counts.

| Field | Type | Required | Rule |
| --- | --- | --- | --- |
| `document` | Number | yes | Original number of an invoice row in the same batch |
| `received_on` | Date | yes | In 2026 or later, and not before the invoice's issue date |
| `amount_cents` | integer | yes | Not 0. Negative is a refund |
| `method` | enum | yes | `bank_transfer`, `cash`, `card`, `paypal`, `other` |
| `note` | Text | no | At most 1000 characters |

- The document must be an invoice, not a correction. The chain root receives the payment.
- A reversal row is not importable. A correction of a mistake is fixed in the file.
- Two rows with equal fields are allowed, since two equal partial payments exist. A repeated file
  is caught by its hash.
- The sum of a chain's payments may exceed the invoice total. That is a refund due, as in the app.
- The stored row has `imported = true`.

## `expenses`

| Field | Type | Required | Rule |
| --- | --- | --- | --- |
| `paid_on` | Date | yes | The Abfluss date |
| `receipt_date` | Date | no | |
| `supplier` | Text | yes | At most 200 characters |
| `description` | Text | no | At most 1000 characters |
| `gross_cents` | integer | yes | Positive |
| `net_cents` | integer | yes | Not negative |
| `vat_rate_permyriad` | Rate | yes | |
| `vat_cents` | integer | yes | Not negative |
| `category` | EÜR key | yes | A key of kind `expense` from `internal/category` |
| `file_id` | Id | no | A `files` row with purpose `receipt`. No receipt is flagged, not refused |
| `distinct` | boolean | no | `true` allows an exact repeat, see below |

- `net_cents` plus `vat_cents` equals `gross_cents`.
- When the rate is above 0, `vat_cents` is `net_cents` times the rate, rounded half away from zero.
- For a `paid_on` in 2026 or later the regime period of that day decides: under the
  Kleinunternehmer regime `net_cents` equals `gross_cents` and `vat_cents` is 0.
- Rows before 2026 are archive records. No regime period is checked for them.
- Every row is booked at the commit with `imported = true`. A booked row is immutable.
- A row is a collision when an imported expense of this tenant, or an earlier row, has the same
  `paid_on`, `supplier`, `description` and `gross_cents`. `distinct: true` on the later row allows it.

## `assets`

The opening register: assets that still have a book value on 1 January 2026, and Sammelposten that
are still running. An asset fully deducted before 2026 is not imported. An asset acquired in 2026
is entered through its expense.

| Field | Type | Required | Rule |
| --- | --- | --- | --- |
| `name` | Text | yes | 1 to 200 characters |
| `acquired_on` | Date | yes | Before 2026-01-01 |
| `cost_basis_cents` | integer | yes | Positive. Net under the standard regime, gross under the Kleinunternehmer regime |
| `method` | `linear` or `sammelposten` | yes | `gwg` and `immediate` have no book value left |
| `group` | `intangible`, `office_equipment` or `other_movable` | yes | |
| `useful_life_months` | integer | linear only | 1 to 600 |
| `opening_book_value_cents` | integer | yes | Above 0 and at most `cost_basis_cents` |

- The opening year is always 2026. The schedule continues from the stated value and never
  recomputes earlier years.
- A `sammelposten` costs more than 250.00 EUR and at most 1,000.00 EUR, and its fifth year has not
  ended before 2026.
- `internal/afa` computes the expected opening value from the acquisition date. A difference is a
  warning with the expected figure, not an error. The filed EÜR is the authority.
- `internal/afa`'s own checks (`afa.Validate`) apply to every other field.
- The stored row has `imported = true` and no expense reference.

## Dry run and commit

- The dry run reads every part completely. It reports every row, every error and every collision.
  It checks that every referenced file exists, belongs to this tenant and has the right purpose.
  It writes nothing to the ledger. The batch and its findings are kept.
- A row is `ok`, or `warning` with a reason. An error or a collision makes the batch uncommittable.
- The commit repeats every check inside its transaction against the current ledger. A new
  collision, a changed regime period or a file that vanished refuses it with `409`.
- One transaction writes the customers, the documents, the payments, the expenses and the assets,
  raises the counters, and marks the batch committed. A failure writes nothing.
- A committed batch cannot be committed again.

## Customers

- A customer is matched by `customer.number` when it is set, otherwise by name and postal code,
  both compared case insensitively. No match creates a customer.
- The dry run lists every customer it would create.
- The frozen payload carries the customer as written in the row.

## Example

The files in [import-examples/](import-examples/) cover:

- Both VAT regimes.
- A correction.
- A document with two rates and a rounding case (`RE-2023-004`).
- A 2026 invoice with a document discount and two partial payments.
- An expense with a receipt, one without, and an exact repeat allowed by `distinct`.
- Both asset methods, a linear asset and a Sammelposten.

The 2026 rows assume the Kleinunternehmer regime in 2026, the 2023 row the standard regime in 2023.
The file ids are placeholders for files uploaded through `POST /api/v1/files` first.
