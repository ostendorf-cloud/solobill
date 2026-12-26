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

The libraries that read a received e-invoice bound the size of their input and not their work, and a call into them cannot be stopped. A PDF with a long object stream and an XML with a number of millions of digits each can take 20 seconds of a core or more. So the program starts itself again to read a file, PDF or XML, without the environment of the server, and kills that process after 5 seconds. The process ends itself above 128 MiB. At most two files are read at once. A limit on the length of a number would close that one case only, and would need to know which elements are numbers: an embedded attachment is long text too.

## Consequences

- An invoice issued without the data of an e-invoice never gets one.
- A new release of Typst can change the structure of the PDF. The metadata step then fails instead of writing a wrong file.
- A mixed order takes two invoices.
- A program that reads received files, a test binary included, calls `einvoice.ServeWorker` before anything else.
- The two processes add up to 256 MiB and their runtime to the memory of the server while they run.
- After the first issue of this version, an installation cannot go back to the previous release: it does not read payload version 2.
