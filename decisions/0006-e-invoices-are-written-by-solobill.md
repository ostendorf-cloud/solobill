---
status: accepted
date: 2026-12-26
---

# solobill writes e-invoices itself and makes each at most once

## Context

An issued invoice and its PDF never change. ZUGFeRD is a PDF with XML inside and its own metadata, XRechnung is XML alone. The API image holds a static program and Typst, and no Java.

## Options

- Mustang or another Java library: writes and checks both formats, and puts a JVM into the image.
- `speedata/einvoice` for the XML, Typst for the attachment and an own step for the metadata, with the validators in CI only.
- One invoice with several tax cases, or one case per document.
- XRechnung rendered at every download, or stored at the first one.

## Decision

The XML comes from `speedata/einvoice`, Typst attaches it, and `internal/pdf` adds the Factur-X metadata as an incremental update. That step refuses a PDF whose structure it does not know. Java runs only in the check `e-invoice`. A document has one tax case. The frozen payload of version 2 says which formats the document was issued in. An XRechnung is stored at its first download. A cancellation is an e-invoice of type 384 with one line of 0 EUR.

## Consequences

- An invoice issued without the data of an e-invoice never gets one.
- A new release of Typst can change the structure of the PDF. The metadata step then fails instead of writing a wrong file.
- A mixed order takes two invoices.
- After the first issue of this version, an installation cannot go back to the previous release: it does not read payload version 2.
