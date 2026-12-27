---
title: solobill
description: Invoicing for sole traders in Germany that you run yourself.
icon: lucide:house
---

solobill writes invoices for a sole trader in Germany. You run it on your own server. You keep your customers, write a draft and issue it. The issued invoice has a number without gaps and a PDF that stays the same.

- [Run solobill](/getting-started/run-solobill) on your machine with Compose.
- [Install solobill with Helm](/getting-started/install-with-helm) on a Kubernetes cluster.
- [Set up a business](/guides/set-up-a-business).
- [Write and issue an invoice](/guides/write-and-issue-an-invoice).
- [Write a quote and turn it into an invoice](/guides/write-a-quote).
- [Correct or cancel an invoice](/guides/correct-or-cancel-an-invoice).
- [Record payments](/guides/record-payments).
- [Record other income](/guides/record-other-income).
- [Record expenses](/guides/record-expenses) with their receipts.
- [Import bank transactions](/guides/import-bank-transactions) and match them.
- [Connect a bank](/guides/connect-a-bank), so that they arrive by themselves.
- [Get notifications](/guides/get-notifications) when a bank consent ends or syncs keep failing.
- [Keep the asset register](/guides/keep-the-asset-register) and see the depreciation of each year.
- [Send and receive e-invoices](/guides/e-invoices) as ZUGFeRD and XRechnung.
- [Close a year](/guides/close-a-year) with the figures of Anlage EÜR.
- [Import earlier years](/guides/import-earlier-years) from 2024 and compare them with the filed figures.
- [Export data for a tax audit](/guides/export-data-for-a-tax-audit).
- [Write your procedure documentation](/guides/write-your-procedure-documentation).
- [What a tax advisor must check](/concepts/what-a-tax-advisor-must-check) before you rely on it.

solobill gives no tax advice. No authority certifies software of this kind, and nobody has reviewed solobill.

## Limits

- An issued invoice cannot be changed. A [correction or a cancellation](/guides/correct-or-cancel-an-invoice) is a new document.
- The only currency is the euro.
- solobill computes the figures of Anlage EÜR and Anlage AVEÜR and sends nothing to the tax office.
- Receipts and logos need an [S3 store with object lock](/operations/file-store).
- It sends no mail.
- There is no hosted service.
