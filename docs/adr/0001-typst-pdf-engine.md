# 0001 Typst renders the document PDFs

- Status: proposed
- Date: 2026-11-25
- Issues: #74 (spike), #139 (image)

## Context

- An issued document is rendered from its frozen payload and must give the same PDF on every
  render.
- The PDF must be PDF/A-3b, the base of a later ZUGFeRD file with attachments.
- The runtime image is `gcr.io/distroless/static-debian12:nonroot`: no shell, no libc, non root.
- Every published image targets `linux/amd64` and `linux/arm64`.
- A downloaded binary is pinned by version and by checksum per architecture.

## Decision

- `internal/pdf` renders through `typst compile` from Typst 0.15.1, in the image and in the tests.
- The spike in #74 kept Typst: the renderer, the template `document-v1` and the golden tests
  merged with it.
- Typst enforces PDF/A-3b (`pdf.PDFStandard`) and reads only the bundled fonts.
- The image carries the upstream static musl build at `/usr/local/bin/typst` for both
  architectures. The build verifies the SHA-256 of the release archive per architecture.
- The image build runs `typst --version` as the non root user in the final stage.
- The Dockerfile's `TYPST_VERSION` equals the pin in `mise.toml`, enforced by `internal/envsync`.
- So is `pdf.TypstVersion`, the constant the startup check compares the binary with.

## Consequences

- Licence: Apache-2.0, read from the `LICENSE` of the local 0.15.1 install
  (the `LICENSE` is byte identical to the one of 0.14.2). `LICENSE` and
  `NOTICE` ship under `/usr/local/share/doc/typst/`.
- Image size added: not measured. The `build-image` log prints no size, and no image is published
  before the first release. The release archives are 17,462,992 bytes (amd64) and 16,216,812 bytes
  (arm64), read from the GitHub release API of v0.15.1. The unpacked binary is larger.
- CI built and ran both architectures. The `build-image (api, ...)` jobs of the `checks` run
  47301876213 on `main` (2026-12-04) are green, `linux/amd64` on `ubuntu-latest` and `linux/arm64`
  on `ubuntu-24.04-arm`, each natively.
- In both jobs the SHA-256 check of the archive printed `OK`. `typst --version` printed
  `typst 0.15.1 (9dfd3a08)` in the typst stage and again in the `api` stage, after `USER 65532:65532`.
  The log does not print the user, the `Dockerfile` order shows it.
- The two archive checksums equal the digests the GitHub release API lists for v0.15.1.
- Nothing here was built or run on a developer machine.
- The worst case payloads render to at most 2.0 MB in total and 44 KB a page with 0.15.1
  (`TestWorstCaseRender`, 53 KB a page with 0.14.2). The earlier figure of 18 KB a page did not
  match a re-measure with 0.14.2.
- Renovate moves the version but not the checksums. Every bump needs the two release asset
  digests copied by hand, and the image build fails until they are.
- Every bump also needs two more manual steps: the Go constant `pdf.TypstVersion` and the golden
  files in `internal/pdf/testdata/golden`. `internal/envsync` fails until the constant matches
  `mise.toml`.
- A Typst bump can change the layout of issued documents. The golden tests catch it before merge.

## Alternatives

- A pure Go PDF library: no PDF/A, which the ZUGFeRD goal needs. It stays the fallback.
- Building Typst from source with cargo: a Rust toolchain stage and a much longer image build.
- Typst only in `mise.toml`, not in the image: the image could not render a PDF.

## Related

- Concept: `docs/concepts/solobill.md`, section "Decisions of the owner".
