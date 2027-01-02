# Concept of solobill

## Purpose

A sole trader in Germany needs invoices numbered without gaps that stay as sent, and needs to know what is paid, what the business bought and what goes into the income surplus statement. solobill does this on the trader's own server.

## Users

Sole traders in Germany, with or without VAT, and the people who help them with their invoices.

## What it does

A person signs in through an OpenID provider, or afterwards with a password or a passkey, and manages their own account: name, picture, sign-in, download and deletion. With operator mail, deletion needs confirmation by email. Account mail uses only the operator’s relay. A business without another member is deleted with the last member’s account. They set up a business, with its tax numbers, VAT periods and number format. Others join by invitation as owner, member or reader. They keep customers, write a draft invoice in German or English, and issue it. Issuing gives the next number of the year and freezes what the invoice prints. The PDF is rendered once and stored. An owner can set a logo, which documents issued afterwards print.

An owner reviews invoice and quote PDFs from Lexware Office or Papierkram alongside the originals and imports them with confirmed payments and quote responses. Payments before the books began reduce the balance without a booking. An owner imports the books of 2024 and later from one ZIP file with CSV tables and the original files. A person enters the figures of a filed statement, and solobill compares them.

Owners and members can download an issued invoice or quote or email the same PDF through the business’s mail server. Owners configure the server, templates and optional blind copy. The business archives correspondence separately. Sending history lasts 90 days.

A quote has a number series of its own and a validity date, and becomes a draft invoice on request. Lines and whole documents can have a discount, as a percentage or an amount. A correction replaces an issued invoice with a document of its own, and a cancellation cancels it in full.

An owner can give a program a token for one business with one of three rights. It can read, read and create drafts, or perform all member actions. Administration stays in the app. Each handover creates at most one draft. Staff can edit the discounts and their reasons before they issue the quote. The quote PDF shows the reasons. An invoice made from the quote takes the discounts without their reasons.

A person records payments and refunds on a money account, also in parts, writes off a rest and records income without an invoice. A booking is never changed: a reversal undoes it.

A person books each expense by category and VAT rate with its receipt.
Other income can have a receipt. A person can change the receipt link without changing the booked figures. The link history and every uploaded file stay.

A person imports a CSV export of N26 or a CAMT.053 file, or an owner connects a bank through Enable Banking. solobill suggests the invoice or booking of each transaction, and the person confirms it, splits it or marks it as transfer or private. An owner can get a push message when a bank consent ends or syncs keep failing.

The purchase of an asset is not deducted: a register of assets holds it, or an older asset with its remaining value. solobill computes for each year the linear, degressive, low-value, pool or one-year depreciation, the value left at a disposal and the value of a private withdrawal. An entry is never edited: a reversal undoes it.

The user's file store locks each receipt and logo for years.

The income surplus statement of a year shows the amounts by line of Anlage EÜR, with the depreciation of the register and amounts a person enters by hand. The asset schedule shows the assets and pools of the register by line of Anlage AVEÜR, and closing a year stores it. A person assigns a payment around the turn of the year to the year it belongs to. An owner closes a year, after which the database refuses every change of its figures, and can open it again with a reason. Every role exports all data and files of a business for a tax audit.

An invoice whose data is complete is issued as a ZUGFeRD e-invoice, and offers an XRechnung where the data for it is complete too. A document can be taxed as domestic, as reverse charge under § 13b UStG, as a service to a business in the EU or outside it, or as exempt. A received e-invoice is shown readably and proposes the expense.

## What it does not do

- No hosted service.
- No double-entry bookkeeping: an income surplus statement needs none. See [decisions/0003](decisions/0003-single-entry-bookkeeping.md).
- No booking without a confirmation: a suggestion can be wrong.
- No CSV file of a bank other than N26.
- No unpaid expenses, money back from a supplier, reverse charge on purchases or foreign VAT.
- No invoice with several tax cases, no export or intra-Community supply of goods, no recapitulative statement, and no incoming mail or Peppol.
- No annex of the EÜR besides Anlage AVEÜR, and in it no land, buildings, financial or current assets and no special depreciation. No lines below the sum of expenses and so no taxable profit, and no transfer to ELSTER.
- No deduction under § 7g EStG, no schedule for electric vehicles, no assets brought in from private property.
- No removal of a stored file: a receipt has to be kept unchanged.
- No tax advice: it cannot judge the case of a person.
- No vendor sign-in, synchronization or optical character recognition.
- No change of an issued invoice: the recipient has that document.
- No currency but the euro: amounts and tax notes are made for Germany.

## Basics

- An e-invoice is made at most once, and solobill writes it itself. See [decisions/0006](decisions/0006-e-invoices-are-written-by-solobill.md).
- A transaction of a bank file is recognized when it is imported again. See [decisions/0008](decisions/0008-how-a-bank-transaction-is-recognized-again.md).
- A business is the unit of separation. Row-level security in the database enforces it.
- A stored file never changes, and solobill cannot delete it. The locked objects stay even when the last member deletes the business with their account. See [decisions/0012](decisions/0012-a-restored-receipt-is-found-by-its-key.md).
- A draft can change, an issued document never does. See [decisions/0001](decisions/0001-issued-documents-are-frozen.md).
- A correction replaces the invoice in full. See [decisions/0002](decisions/0002-a-correction-replaces-the-invoice.md).
- A number is taken in the transaction that issues, so no number is lost or given twice.
- The server computes every amount, in cents.
- Bookkeeping is single entry on a cash basis: the payment date decides the tax year.
