# Concept of solobill

## Purpose

A sole trader in Germany needs invoices with a number without gaps that stay as they were sent, and needs to know which of them are paid, what the business paid for and what goes into the income surplus statement. solobill writes them and records income, expenses and assets on a server of the trader's own.

## Users

Sole traders in Germany, with or without VAT, and the people who help them with their invoices.

## What it does

A person signs in through an OpenID provider and sets up a business, with its tax numbers, VAT periods and number format. Others join by invitation as owner, member or reader. They keep customers, write a draft invoice in German or English, and issue it. Issuing gives the next number of the year and freezes what the invoice prints. The PDF is rendered once and stored. An owner can set a logo, which documents issued afterwards print.

A quote has a number series of its own and a validity date, and becomes a draft invoice on request. Lines and whole documents can have a discount, as a percentage or an amount. A correction replaces an issued invoice with a document of its own, and a cancellation cancels it in full.

A person records payments and refunds of an invoice on a money account, also in parts, and writes off a rest. The invoice shows what is open. Income without an invoice is recorded as well. A booking is never changed: a reversal undoes it.

A person uploads a receipt and books the expense by category and VAT rate. Every expense has a receipt.

A person imports a CSV export of N26 or a CAMT.053 file of a bank. solobill suggests the invoice or booking of each transaction, and the person confirms it, splits it over several bookings or marks it as a transfer or private.

The purchase of an asset is booked as an expense that is not deducted. The person enters it in a register of assets, or enters an older asset with its remaining value. solobill computes for each year the linear, degressive, low-value, pool or one-year depreciation, the value left at a disposal and the value of a private withdrawal. An entry is never edited: a reversal undoes it.

Receipts and logos are kept in a store of the user that locks each file for years.

The income surplus statement of a year shows the amounts by line of Anlage EÜR, with the depreciation of the register and amounts a person enters by hand. The asset schedule shows the assets and pools of the register by line of Anlage AVEÜR, and closing a year stores it. A person assigns a payment around the turn of the year to the year it belongs to. An owner closes a year, after which the database refuses every change of its figures, and can open it again with a reason. Every role exports all data and files of a business for a tax audit.

An invoice whose data is complete is issued as a ZUGFeRD e-invoice, and offers an XRechnung where the data for it is complete too. A document can be taxed as domestic, as reverse charge under § 13b UStG, as a service to a business in the EU or outside it, or as exempt. A received e-invoice is shown readably and proposes the expense.

## What it does not do

- No hosted service: whoever uses solobill runs it.
- No double-entry bookkeeping: an income surplus statement needs none. See [decisions/0003](decisions/0003-single-entry-bookkeeping.md).
- No booking without a confirmation: a suggestion can be wrong.
- No CSV file of a bank other than N26, and no connection to a bank: the person brings the file.
- No unpaid expenses, money back from a supplier, reverse charge on purchases or foreign VAT.
- No invoice with several tax cases, no export or intra-Community supply of goods, no recapitulative statement, and no sending or receiving by mail or Peppol.
- No annex of the EÜR besides Anlage AVEÜR, and in it no land, buildings, financial or current assets and no special depreciation. No lines below the sum of expenses and so no taxable profit, and no transfer to ELSTER.
- No deduction under § 7g EStG, no schedule for electric vehicles, no assets brought in from private property, no buildings or land.
- No removal of a stored file: a receipt has to be kept unchanged.
- No tax advice: it cannot judge the case of a person.
- No change of an issued invoice: the recipient has that document. A correction or a cancellation is a new document.
- No currency but the euro: amounts and tax notes are made for Germany.

## Basics

- An e-invoice is made at most once, and solobill writes it itself. See [decisions/0006](decisions/0006-e-invoices-are-written-by-solobill.md).
- A transaction of a bank file is recognized when it is imported again. See [decisions/0008](decisions/0008-how-a-bank-transaction-is-recognized-again.md).
- A business is the unit of separation. Row-level security in the database enforces it.
- A stored file never changes, and solobill cannot delete it. See [decisions/0004](decisions/0004-receipts-are-locked-in-an-object-store.md).
- A draft can change, an issued document never does. See [decisions/0001](decisions/0001-issued-documents-are-frozen.md).
- A correction replaces the invoice in full. See [decisions/0002](decisions/0002-a-correction-replaces-the-invoice.md).
- A number is taken in the transaction that issues, so no number is lost or given twice.
- The server computes every amount, in cents.
- Bookkeeping is single entry on a cash basis: the payment date decides the tax year.
