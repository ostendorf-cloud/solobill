# Changelog

## [v0.9.0](https://github.com/ostendorf-cloud/solobill/compare/v0.8.0...v0.9.0) (2027-01-02)

### Features

- **pdf:** put VAT before unit price and use euro sign in German sums ([#76](https://github.com/ostendorf-cloud/solobill/pull/76))
- show the live PDF beside invoice and quote drafts ([#74](https://github.com/ostendorf-cloud/solobill/pull/74))
- book expenses beside the receipt with payee and line purpose ([#73](https://github.com/ostendorf-cloud/solobill/pull/73))
- add business API tokens with three access levels ([#75](https://github.com/ostendorf-cloud/solobill/pull/75))

### Bug Fixes

- **bank:** limit each comparison to ten seconds ([#71](https://github.com/ostendorf-cloud/solobill/pull/71))

## [v0.8.0](https://github.com/ostendorf-cloud/solobill/compare/v0.7.0...v0.8.0) (2027-01-01)

### Features

- add the overview, the grouped menu and the new invoice list ([#70](https://github.com/ostendorf-cloud/solobill/pull/70))
- **web:** center pages and save settings on change ([#68](https://github.com/ostendorf-cloud/solobill/pull/68))
- **import:** import original invoice and quote PDFs ([#63](https://github.com/ostendorf-cloud/solobill/pull/63))

### Bug Fixes

- **landing:** show the note on consumer dispute resolution ([#69](https://github.com/ostendorf-cloud/solobill/pull/69))
- recover booking lists after business details fail ([#67](https://github.com/ostendorf-cloud/solobill/pull/67))

### Performance

- **import:** bound upload and payment processing work ([#65](https://github.com/ostendorf-cloud/solobill/pull/65))

## [v0.7.0](https://github.com/ostendorf-cloud/solobill/compare/v0.6.0...v0.7.0) (2026-12-30)

### Breaking Changes

- **accounts:** confirm account deletion by email ([#55](https://github.com/ostendorf-cloud/solobill/pull/55))

### Features

- add receipts for other income and preview documents beside bookings ([#61](https://github.com/ostendorf-cloud/solobill/pull/61))
- **quotes:** accept quote handovers from Casecount ([#60](https://github.com/ostendorf-cloud/solobill/pull/60))

### Bug Fixes

- **web:** complete provider sign-in and adopt responsive page frames ([#59](https://github.com/ostendorf-cloud/solobill/pull/59))
- **web:** show bank and receipt upload limits in MiB ([#58](https://github.com/ostendorf-cloud/solobill/pull/58))
- **deps:** update vue-router to v5.7.7 ([#57](https://github.com/ostendorf-cloud/solobill/pull/57))
- **web:** protect form edits and restore list retries ([#54](https://github.com/ostendorf-cloud/solobill/pull/54))
- **deps:** update @pinia/colada to v2.0.4 ([#53](https://github.com/ostendorf-cloud/solobill/pull/53))
- **ci:** read Postgres image from Compose and omit sqlc versions ([#49](https://github.com/ostendorf-cloud/solobill/pull/49))
- **deps:** update minor and patch updates ([#41](https://github.com/ostendorf-cloud/solobill/pull/41))

## [v0.6.0](https://github.com/ostendorf-cloud/solobill/compare/v0.5.0...v0.6.0) (2026-12-29)

### Features

- use shared settings page, user menu and sign-in buttons ([#45](https://github.com/ostendorf-cloud/solobill/pull/45))
- **invoice:** add v5 layout, payment terms and larger logos ([#42](https://github.com/ostendorf-cloud/solobill/pull/42))

### Bug Fixes

- **pdf:** refine the v5 invoice layout ([#46](https://github.com/ostendorf-cloud/solobill/pull/46))

## [v0.5.0](https://github.com/ostendorf-cloud/solobill/compare/v0.4.0...v0.5.0) (2026-12-29)

### Breaking Changes

- **accounts:** sign in and manage accounts with accounts-go ([#36](https://github.com/ostendorf-cloud/solobill/pull/36))

### Features

- **web:** show the solobill version beside legal links ([#32](https://github.com/ostendorf-cloud/solobill/pull/32))

### Bug Fixes

- **files:** wait until the store shows a new file ([#40](https://github.com/ostendorf-cloud/solobill/pull/40))
- **docs:** keep navigation in sync when switching languages ([#35](https://github.com/ostendorf-cloud/solobill/pull/35))
- spell Solobill consistently and simplify landing installation ([#34](https://github.com/ostendorf-cloud/solobill/pull/34))

## [v0.4.0](https://github.com/ostendorf-cloud/solobill/compare/v0.3.0...v0.4.0) (2026-12-28)

### Features

- **mail:** send invoices and quotes by email ([#30](https://github.com/ostendorf-cloud/solobill/pull/30))
- **landing:** use the shared block on the copies at Hetzner ([#25](https://github.com/ostendorf-cloud/solobill/pull/25))

### Bug Fixes

- **landing:** place documentation beside the product name ([#29](https://github.com/ostendorf-cloud/solobill/pull/29))

## [v0.3.0](https://github.com/ostendorf-cloud/solobill/compare/v0.2.0...v0.3.0) (2026-12-27)

### Features

- import earlier years and compare them with the filed EÜR ([#23](https://github.com/ostendorf-cloud/solobill/pull/23))
- name the copies at Hetzner on the privacy page ([#21](https://github.com/ostendorf-cloud/solobill/pull/21))

### Performance

- raise static-server to 0.4.2 ([#24](https://github.com/ostendorf-cloud/solobill/pull/24))

## [v0.2.0](https://github.com/ostendorf-cloud/solobill/compare/v0.1.0...v0.2.0) (2026-12-27)

### Features

- **chart:** add the landing page and the documentation site ([#20](https://github.com/ostendorf-cloud/solobill/pull/20))
- keep receipts readable after a restore of the file store ([#18](https://github.com/ostendorf-cloud/solobill/pull/18))
- send web push messages about the bank connection ([#16](https://github.com/ostendorf-cloud/solobill/pull/16))

## v0.1.0 (2026-12-26)

### Features

- connect a bank account through Enable Banking ([#15](https://github.com/ostendorf-cloud/solobill/pull/15))
- import bank files and match their transactions with bookings ([#13](https://github.com/ostendorf-cloud/solobill/pull/13))
- show and store the figures of Anlage AVEÜR ([#12](https://github.com/ostendorf-cloud/solobill/pull/12))
- add the income surplus statement, closing a year and the audit export ([#11](https://github.com/ostendorf-cloud/solobill/pull/11))
- write ZUGFeRD and XRechnung and read received e-invoices ([#10](https://github.com/ostendorf-cloud/solobill/pull/10))
- keep a register of assets with depreciation ([#9](https://github.com/ostendorf-cloud/solobill/pull/9))
- record expenses with receipts in unchangeable storage ([#8](https://github.com/ostendorf-cloud/solobill/pull/8))
- record payments, write-offs and other income ([#7](https://github.com/ostendorf-cloud/solobill/pull/7))
- add quotes, corrections, cancellations and discounts ([#5](https://github.com/ostendorf-cloud/solobill/pull/5))
- add the documentation site and the landing page ([#4](https://github.com/ostendorf-cloud/solobill/pull/4))
- add a Helm chart and publish the images ([#3](https://github.com/ostendorf-cloud/solobill/pull/3))
- add the repository base and invoices for sole traders ([#1](https://github.com/ostendorf-cloud/solobill/pull/1))

### Bug Fixes

- **app:** wrap the form address in the tax year notices ([#14](https://github.com/ostendorf-cloud/solobill/pull/14))
