# Concept of solobill

## Purpose

A sole trader in Germany needs invoices with a number without gaps that stay as they were sent. solobill writes them on a server of the trader's own.

## Users

Sole traders in Germany, with or without VAT, and the people who help them with their invoices.

## What it does

A person signs in through an OpenID provider and sets up a business, with its tax numbers, VAT periods and number format. Others join by invitation as owner, member or reader. They keep customers, write a draft invoice in German or English, and issue it. Issuing gives the next number of the year and freezes what the invoice prints. The PDF is rendered once and stored.

## What it does not do

- No hosted service: whoever uses solobill runs it.
- No double-entry bookkeeping: it writes invoices and leaves the books to other tools.
- No tax advice: it cannot judge the case of a person.
- No change of an issued invoice: the recipient has that document. There are no corrections yet.
- No currency but the euro: amounts and tax notes are made for Germany.

## Basics

- A business is the unit of separation. Row-level security in the database enforces it.
- A draft can change, an issued invoice never does. See [decisions/0001](decisions/0001-issued-documents-are-frozen.md).
- A number is taken in the transaction that issues, so no number is lost or given twice.
- The server computes every amount, in cents.
