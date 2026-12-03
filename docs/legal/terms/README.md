# Terms of use for the solobill app (draft)

Draft terms for the app at `app.solobill.de`, for issue 164.
They are review material for the owner and a lawyer. They are not legal advice.

## Where the text lives

The terms moved from the app to the marketing site with issue 206. One set of legal documents
covers the site and the app.

- `landing/src/legal/terms.de.ts`: formal German text. It is binding.
- `landing/src/legal/terms.en.ts`: English convenience translation, one to one in structure.
- `landing/src/legal/terms.ts`: the types of both texts and `toLegalText`, which turns a terms
  text into the shape every other legal text of the site has.
- `landing/src/components/TermsPage.vue`: the page, rendered through `LegalDocument.vue` in
  govue's `GovueLegalPage`, with the draft notice, the binding notice and the labels of the notes
  of every other legal page.
- `landing/src/pages.ts` and `landing/src/site.ts`: the `terms` legal page and its place in the
  footer, after the privacy notice.
- `landing/src/legal/document.test.ts` fails when a section, a paragraph or a note exists in one
  language only, and on a dispute resolution clause, a dash or a typographic quote.
- `landing/src/components/TermsPage.test.ts` covers the rendered page.
- The app has no terms view, no terms route and no terms strings any more.

## Visible notes in the page

- The page shows every open point as a note inside the text.
- `OWNER DECISION:` marks a choice or a check only the owner or a lawyer can make.
- `NOT VERIFIED:` marks a statement the code or the concepts do not prove.
- The label is English in both languages, so one search finds every open point.
- The notes and the draft notice leave the page once the owner has reviewed both languages.
- Merging this change publishes the draft with all notes at `solobill.de/de/terms` and
  `solobill.de/en/terms`.

## Routes and redirects

- The site serves `/de/terms` and `/en/terms`. govue's prerendered mode serves the unprefixed
  `/terms` and the alias `/agb` too, because the build has a terms page in every language. They
  redirect by locale, `/agb` always to the German page.
- The app host redirects `/terms`, `/agb` and `/{de,en}/terms` to the site with a `302` and an
  absolute `Location`. Code: `LegalConfig{Terms: true}` in `internal/frontendserver/server.go`.
  The origin is `SITE_URL`.
- The footer of the app links the imprint, the privacy notice and the terms. All three live on
  the marketing site and the app host redirects them, see `docs/legal/app/README.md`.

## Deviations and lawyer questions

- The terms contain no dispute resolution clause. The `website-conventions` rule names the
  imprint only. `docs/concepts/site.md` (decision 2026-11-25) and issue 160 put a section in
  the imprint, so the imprint and the terms may differ. The owner decides.
- Question for a lawyer: a business offering to consumers can owe the information under
  Section 36 VSBG. The draft states nothing.
  The question disappears if the service admits business users only.
- Question for a lawyer: the deemed consent in section 11.
- Question for a lawyer: the limit of liability in section 9 and the data loss clause in 9.5.
- Question for a lawyer: the retention periods in 7.3 against the current statute text.
- Question for a lawyer: the choice of law for consumers in 12.1.

## Statement to code checklist

| Statement | Terms | Evidence | Result |
| --- | --- | --- | --- |
| Offers, invoices, payments, expenses, other income, receipts | 2.1 | `internal/httpapi/routes_*.go`, `db/migrations` | verified by file read |
| Asset register with a depreciation schedule | 2.1 | `db/migrations`, `internal/httpapi/routes_*.go` | verified by file read |
| EÜR from the user's entries, disclaimer | 2.1, 3 | `routes_reports.go`, `web/src/i18n/locales/*/reports.json` | verified by file read |
| Issued documents, booked rows, receipts are immutable | 7.2 | triggers in `db/migrations`, `docs/concepts/solobill.md` | verified by file read, not run |
| Correction invoice instead of editing | 7.2 | `db/migrations`, `internal/httpapi/routes_*.go` | verified by file read |
| Invoice PDF and EÜR CSV | 7.4 | `GET /api/v1/documents/{id}/pdf`, `GET /api/v1/reports/euer/{year}/csv` | verified by file read |
| Complete export of all account data | 7.4 | none | not verified, no such route |
| Receipts are JPEG, PNG or PDF | 7.6 | upload handling in `internal/httpapi` | verified by file read |
| Single instance, sessions in memory, restart signs out | 6.3 | `charts/solobill/README.md` | verified by file read |
| Password, TOTP, passkey | 4.3 | `internal/auth`, migration `passkey_credentials` | verified by file read |
| Public registration | 4.1 | none, accounts come from invites | not verified, no such route |
| Record of terms version and time | 4.5 | `docs/concepts/self-registration.md` | not verified, planned |
| Backups | 7.5 | `docs/concepts/solobill.md` line 462, `charts/solobill/values.yaml` line 660 | a cluster database backup is stated there, no operating proof, the text makes no promise |
| Account deletion, deletion of receipts | 10.3 | none, `storage.ObjectStore` has no delete | not verified, no such path |
| Retention periods named | 7.3 | Section 147 AO, Section 14b UStG, `docs/concepts/solobill.md` | taken from the concept doc, not checked against the statute text |
| Provider details | 1.2 | landing imprint draft (pull request 192, not merged), `docs/concepts/site.md` | taken from the draft, the owner confirms |
| Privacy notice and AVV of the app linked | 7.1 | `docs/legal/app` | not verified, drafts (issue 165), not linked in the app |

## Open owner decisions

The page carries 17 `OWNER DECISION:` notes and 6 `NOT VERIFIED:` notes in each language.
The decisions in short:

- Who the users are: business only or consumers too (issue 28). This changes sections 1, 9, 11
  and 12.
- Provider details of the app, section 1.2.
- Pricing model: price, billing period, payment, trial. Section 5 is empty until then.
- Whether `/terms` and `/agb` exist at all if the app stays free. `website-conventions` allows
  them only for a site that sells something.
- Availability promise in percent, section 6.1.
- Backups: whether the Provider promises them, section 7.5.
- Retention periods checked by a lawyer, section 7.3.
- Complete export before registration opens, or an export on request, section 7.4.
- Liability wording, section 9, the cap in 9.3 and the data loss clause in 9.5.
- Notice period of the Provider and the export period after termination, section 10.
- Deletion of bookkeeping data after the export period, section 10.3.
- Notice period for term changes and the deemed consent, section 11.
- Choice of law for consumers and place of jurisdiction, section 12.
- Date and version of the terms.

## Placeholders in the text

- `[period]` and `[Frist]` mark a period the owner names.
- `[date and version]` and `[Datum und Version]` mark the version line.
- `[Rule on database backups]` and `[Regelung zu Sicherungen der Datenbank]` mark the backup
  item that stays without a promise.
