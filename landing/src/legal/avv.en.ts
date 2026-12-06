/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { decision, unverified, type LegalText } from './document'

// Data processing agreement under Art. 28 GDPR (issue 165), English
// convenience translation of avv.de.ts. The German text is binding. Both files
// keep the same blocks and notes in the same order, document.test.ts fails
// when they differ.
export const avvEn: LegalText = {
  title: 'Data processing agreement (DPA)',
  intro: [],
  sections: [
    {
      title: 'Parties',
      blocks: [
        {
          type: 'ul',
          items: [
            {
              text: 'Controller (the "Customer"): the user of the Service, as stated at registration.',
            },
            {
              text: 'Processor (the "Processor"): {operator}, email {email}.',
            },
          ],
        },
        {
          type: 'note',
          note: decision(
            'The Processor names a contact person for data protection questions and, if required, a data protection officer. Without a decision the email address above applies.',
          ),
        },
      ],
    },
    {
      title: '1. Subject matter, duration and scope',
      blocks: [
        {
          type: 'ol',
          items: [
            {
              text: 'The Processor runs the web application solobill at app.solobill.de. The Customer uses it for bookkeeping under the terms of use.',
            },
            {
              text: 'In doing so the Customer stores personal data of third parties in the Service, for example of customers, suppliers and contact persons. The Processor processes this data on behalf of the Customer under Art. 28 GDPR.',
            },
            {
              text: 'This agreement applies as long as the Processor processes such data for the Customer. It starts with registration and ends when the contract of use ends and the data is deleted or returned under section 9.',
            },
            {
              text: 'For the data the Processor holds about the Customer itself (account, credentials, logs) the Processor is the controller. The privacy notice of the Service covers that, not this agreement.',
            },
            {
              text: 'Acceptance of the agreement:',
              notes: [
                decision(
                  'Whether the Customer accepts the DPA separately at registration or accepting the terms of use is enough. The registration concept leaves the question open.',
                ),
              ],
            },
            {
              text: 'Who may be a Customer:',
              notes: [
                decision(
                  'The Service targets sole traders, see issue 28. A consumer who processes data only for purely personal purposes is outside the GDPR under Art. 2(2)(c). The owner decides who may be a Customer.',
                ),
              ],
            },
          ],
        },
      ],
    },
    {
      title: '2. Nature and purpose of the processing',
      blocks: [
        { type: 'p', text: 'The Processor processes the data to provide the Service:' },
        {
          type: 'ul',
          items: [
            { text: 'store, retrieve and display' },
            { text: 'compute offers and invoices and output them as PDF' },
            { text: 'record payments, expenses, other income and receipts' },
            { text: 'compute reports, for example the EÜR, and provide them as CSV' },
            {
              text: 'back up and restore',
              notes: [unverified('See annex 2 and section 9.')],
            },
          ],
        },
        {
          type: 'p',
          text: 'The Processor processes the data for no other purpose unless a law requires it. In that case it tells the Customer of the requirement beforehand, as far as the law permits.',
        },
      ],
    },
    {
      title: '3. Types of data and categories of data subjects',
      blocks: [
        {
          type: 'p',
          text: 'The data the Service can hold according to the database migrations is listed in annex 1. Categories of data subjects:',
        },
        {
          type: 'ul',
          items: [
            { text: "the Customer's customers and their contact persons" },
            { text: "the Customer's suppliers" },
            {
              text: "the Customer's users and their staff, if the Customer creates further accounts",
            },
            {
              text: 'other persons whose data the Customer enters in free text fields and receipts',
            },
          ],
        },
        {
          type: 'p',
          text: 'Special categories of personal data (Art. 9 GDPR) are not intended. The Customer does not enter them in the Service. The Customer cannot rule out that an uploaded receipt contains such details.',
          notes: [decision('The owner checks this sentence.')],
        },
      ],
    },
    {
      title: '4. Duties and rights of the Customer',
      blocks: [
        {
          type: 'ol',
          items: [
            {
              text: 'The Customer is the controller under the GDPR. The Customer is responsible for the lawfulness of the processing and for safeguarding the rights of data subjects.',
            },
            {
              text: 'The Customer gives instructions in text form. Instructions are this agreement and the use of the Service. An individual instruction beyond that goes by email to {email}.',
            },
            {
              text: 'The Customer tells the Processor without delay if it finds errors or irregularities in the processing.',
            },
            {
              text: 'The Customer names a contact person for data protection. The email address of the account applies until the Customer names another.',
            },
          ],
        },
      ],
    },
    {
      title: '5. Duties of the Processor',
      blocks: [
        {
          type: 'ol',
          items: [
            {
              text: 'The Processor processes the data only on documented instructions of the Customer (Art. 28(3)(a) GDPR). If it considers an instruction unlawful, it tells the Customer without delay. It may suspend execution until the Customer confirms or changes it.',
            },
            {
              text: 'The Processor binds the persons with access to the data to confidentiality (Art. 28(3)(b)). Currently only the Processor itself has access.',
              notes: [decision('The owner confirms that no one else has access.')],
            },
            {
              text: 'It takes the technical and organisational measures of annex 2 (Art. 28(3)(c), Art. 32 GDPR).',
            },
            {
              text: 'It assists the Customer with suitable measures in answering requests of data subjects under Chapter III GDPR (Art. 28(3)(e)). If a data subject addresses the Processor with a request that concerns the Customer, the Processor forwards it without delay and does not answer it itself.',
            },
            {
              text: 'It assists the Customer with the duties under Art. 32 to 36 GDPR (security, breach notification, impact assessment, consultation) within its means (Art. 28(3)(f)).',
            },
            {
              text: 'It keeps a record of processing activities for this processing (Art. 30(2) GDPR).',
              notes: [unverified('The record is not in the repository. The owner keeps it.')],
            },
            { text: 'Its contact point for data protection questions is {contact}.' },
          ],
        },
      ],
    },
    {
      title: '6. Breach notification',
      blocks: [
        {
          type: 'ol',
          items: [
            {
              text: 'The Processor notifies the Customer in text form without undue delay of a personal data breach it becomes aware of.',
              notes: [
                decision('The owner sets a period, for example 48 hours after becoming aware.'),
              ],
            },
            {
              text: 'The notice contains, as far as known: the nature of the breach, the categories and the approximate number of data subjects and records, the likely consequences and the measures taken or proposed.',
            },
            {
              text: 'The Processor assists the Customer with the notification to the supervisory authority and to data subjects. The notification to the authority and to data subjects rests with the Customer.',
            },
            {
              text: 'Process for security incidents:',
              notes: [
                unverified(
                  'A documented incident process (detection, responsibility, deadlines) is missing in the repository. The owner defines it.',
                ),
              ],
            },
          ],
        },
      ],
    },
    {
      title: '7. Sub-processors',
      blocks: [
        {
          type: 'ol',
          items: [
            {
              text: 'The Customer gives a general authorisation for sub-processors (Art. 28(2) GDPR). Those authorised at the start are in annex 3.',
            },
            {
              text: 'The Processor informs the Customer by email with a minimum notice period before it uses or replaces a sub-processor. Within that period the Customer may object on an important data protection ground. On an objection the parties look for a solution. If none is found, the Customer may terminate the contract of use effective on the date of use.',
              notes: [decision('The minimum notice period, for example 30 days.')],
            },
            {
              text: "The Processor binds every sub-processor by contract to the same data protection duties as in this agreement. It is liable for the sub-processor's breach as for its own.",
            },
            {
              text: 'Processing by the Processor itself on its own hardware in Germany is not sub-processing. There is no hosting provider.',
              notes: [
                decision(
                  'The owner confirms that the hardware is at their disposal and located in Germany.',
                ),
              ],
            },
          ],
        },
      ],
    },
    {
      title: '8. Place of processing',
      blocks: [
        {
          type: 'p',
          text: 'The Processor processes the data in Germany, on its own hardware. No transfer to a third country takes place.',
          notes: [
            decision(
              'This also covers backups and the SMTP service in annex 3. The owner confirms.',
            ),
          ],
        },
      ],
    },
    {
      title: '9. Deletion and return',
      blocks: [
        {
          type: 'ol',
          items: [
            {
              text: 'After the contract of use ends, the Processor returns the data on request and then deletes it, unless a law requires storage (Art. 28(3)(g) GDPR).',
            },
            {
              text: 'The Customer can download invoices as PDF and the EÜR as CSV itself.',
              notes: [
                unverified(
                  'The code has no complete export of all data of an account. The owner decides whether to build it or to deliver on request, and in which format.',
                ),
              ],
            },
            {
              text: 'The Service has no way to delete an account, a tenant or all data of an account. The Customer can delete drafts of documents, expenses and other income and single passkeys. Customers and catalogue items are only marked as deleted. Issued documents, booked payments, booked expenses, booked other income and uploaded or generated files are immutable and the application never deletes them.',
              notes: [
                unverified(
                  'Deletion after the end of the contract is not provided for technically. The owner decides how and when to delete, also with a view to the retention duties of the Customer (Section 147 AO, Section 14b UStG) that bind it as a trader.',
                ),
              ],
            },
            {
              text: 'Backups are overwritten after a period.',
              notes: [
                decision('The period.'),
                unverified('Schedule and retention of backups are unknown.'),
              ],
            },
          ],
        },
      ],
    },
    {
      title: '10. Evidence and audits',
      blocks: [
        {
          type: 'ol',
          items: [
            {
              text: 'The Processor makes available to the Customer the information needed to show compliance with the duties under Art. 28 GDPR (Art. 28(3)(h)).',
            },
            {
              text: 'The Customer may check compliance with this agreement or have it checked by a bound third party. It announces the check with reasonable notice and does not disturb operations disproportionately.',
            },
            {
              text: 'Form of the check:',
              notes: [
                decision(
                  'Whether the check first runs through written information and annex 2 and an on site visit only for good cause. The owner decides.',
                ),
              ],
            },
          ],
        },
      ],
    },
    {
      title: '11. Liability',
      blocks: [
        {
          type: 'p',
          text: 'The liability clause of the terms of use applies. Liability towards data subjects stays unaffected (Art. 82 GDPR).',
          notes: [
            decision('A lawyer checks the relation to the liability clause of the terms of use.'),
          ],
        },
      ],
    },
    {
      title: '12. Final provisions',
      blocks: [
        {
          type: 'ol',
          items: [
            { text: 'Changes and side agreements need text form.' },
            {
              text: 'If this agreement and the terms of use conflict, this agreement prevails for the processing of personal data.',
            },
            {
              text: 'German law applies. The contract language is German. The English version serves understanding. If they differ, the German version applies.',
            },
            { text: 'Invalid provisions do not affect the others.' },
          ],
        },
      ],
    },
    {
      title: 'Annex 1: Data and data subjects',
      blocks: [
        {
          type: 'p',
          text: 'Source: db/migrations, state of the repository. The Customer decides which fields to fill. Most fields are optional.',
        },
        {
          type: 'table',
          head: ['Area', 'Data', 'Data subjects'],
          rows: [
            [
              'Customers',
              'name, email, VAT ID, street, postcode, city, country, further document fields',
              'customers, contact persons',
            ],
            [
              'Documents',
              'frozen invoice and offer data with customer details, lines, amounts, numbers, notes (free text, up to 1000 characters), payment terms (free text, up to 1000 characters), customer reference (free text, up to 200 characters)',
              'customers',
            ],
            [
              'Payments',
              'amounts, date, payment method, note (free text, up to 1000 characters), link to documents',
              'customers',
            ],
            [
              'Expenses',
              'supplier (free text, up to 200 characters), description (free text, up to 1000 characters), amounts, date, receipt link',
              'suppliers',
            ],
            [
              'Other income',
              'amounts, description (free text, up to 1000 characters), date',
              'anyone, depending on free text',
            ],
            [
              'Files',
              'purpose (receipt, logo, original file of an import, generated PDF of a document), file (PDF, image or XML), file name, checksum, size, time, retention period, identifier of the uploading account',
              'anyone, depending on content. Stored invoice PDFs contain customer data.',
            ],
            ['Catalogue', 'items, prices', 'none'],
            [
              'Seller profile',
              'name, address, tax number, VAT ID, bank details, email, phone, website',
              'the Customer itself',
            ],
            ['Tenant', 'name, identifier (slug)', 'the Customer itself'],
            [
              'Customer accounts',
              'email, role, status, password hash, TOTP secret, passkey data, OIDC subject',
              "the Customer's users",
            ],
            [
              'Invitations',
              'email, role, token hash, expiry time, time of redemption, pending TOTP secret, identifier of the inviting account',
              'invited users of the Customer',
            ],
          ],
          notes: [
            unverified(
              'The list follows a read of the migrations and not every function of the code. Assets, VAT regime periods and EÜR assignments with their free text fields are still missing. Before publication it is compared field by field with the schemas.',
            ),
          ],
        },
      ],
    },
    {
      title: 'Annex 2: Technical and organisational measures',
      blocks: [
        {
          type: 'p',
          text: 'Each line names where the statement comes from. A measure without evidence in the repository is marked not verified.',
        },
        { type: 'h3', text: 'Confidentiality' },
        {
          type: 'ul',
          items: [
            {
              text: 'Tenant separation: every table with a tenant identifier has row level security. The table tenants has none, because a row there is a tenant and belongs to no one. It holds only the name and identifier (slug) of the tenant. The application resolves the slug before a tenant is set. The application connects with a role without superuser and without BYPASSRLS. Evidence: db/migrations, AGENTS.md, charts/solobill/README.md. The chart cannot enforce the right role.',
              notes: [unverified('Actual role in production.')],
            },
            {
              text: 'Access control: passwords are stored as an Argon2id hash. TOTP as a second factor, passkeys and OIDC login exist. Evidence: internal/auth.',
              notes: [unverified('Argon2id parameters.')],
            },
            {
              text: 'The TOTP secret sits in plain text (Base32) in the database. The same holds for the pending secret of an invitation. There is no application level encryption. Evidence: db/migrations/20261112233249_create_accounts.sql, db/migrations/20261112233253_create_invites.sql.',
            },
            {
              text: 'Sessions: a cookie with a random identifier that has no meaning of its own. The state of the session sits in a store on the server. The cookie is HttpOnly, Secure and has the __Host- prefix in production. Evidence: internal/config/config.go, govue session.',
            },
            {
              text: 'CSRF protection for state changing requests. Evidence: govue csrf, internal/httpapi.',
            },
            {
              text: 'Rate limits for login attempts per address and account. Evidence: internal/httpapi/login_limits.go.',
            },
            {
              text: 'Encrypted transport: TLS at the ingress.',
              notes: [
                unverified(
                  'The chart has no certificate management. The evidence is in the infrastructure repository.',
                ),
              ],
            },
            {
              text: 'Encryption at rest:',
              notes: [
                unverified(
                  'Disk, database and object store are not encrypted according to the repository. The owner states the current position.',
                ),
              ],
            },
          ],
        },
        { type: 'h3', text: 'Integrity' },
        {
          type: 'ul',
          items: [
            {
              text: 'Issued documents, their lines, payments, booked expenses, booked other income and file records are immutable through triggers and grants. Evidence: db/migrations, docs/concepts/solobill.md.',
            },
            {
              text: 'Receipts carry a SHA-256 checksum. It is recomputed on download. Evidence: docs/concepts/solobill.md.',
            },
            {
              text: 'The object store is to get versioning and object lock.',
              notes: [
                unverified(
                  'The concept names both as an operating requirement. Whether they are active is not in the repository. Per the concept, support in SeaweedFS is not checked against the version in use.',
                ),
              ],
            },
          ],
        },
        { type: 'h3', text: 'Availability and resilience' },
        {
          type: 'ul',
          items: [
            {
              text: 'The Service runs as one instance of the application. A restart signs all users out. Evidence: charts/solobill/README.md.',
            },
            {
              text: 'Backup of the database and the object store:',
              notes: [
                unverified(
                  'The concept names the backup of the cluster for the metadata and a separate backup of the bucket. Schedule, location, encryption and restore test are not evidenced.',
                ),
              ],
            },
            {
              text: 'Health endpoints and metrics: /healthz, /readyz, /metrics, not routed publicly. Evidence: AGENTS.md.',
            },
          ],
        },
        { type: 'h3', text: 'Separation' },
        {
          type: 'ul',
          items: [
            {
              text: 'The data of different Customers lives in the same database, separated by row level security. There are no separate databases per Customer.',
            },
            {
              text: 'The object key contains the tenant id. Evidence: docs/concepts/solobill.md.',
            },
          ],
        },
        { type: 'h3', text: 'Review' },
        {
          type: 'ul',
          items: [
            {
              text: 'Tests that check tenant separation run in CI (task test:integration). Evidence: AGENTS.md.',
            },
            {
              text: 'Regular review of the measures and penetration test:',
              notes: [unverified('Not evidenced.')],
            },
            {
              text: 'An access log with time, address, route and status. There is no log of access to individual records (audit log).',
            },
          ],
        },
      ],
    },
    {
      title: 'Annex 3: Sub-processors',
      blocks: [
        {
          type: 'p',
          text: 'As of this draft there is no sub-processor.',
        },
        {
          type: 'ul',
          items: [
            {
              text: 'Hosting: own operation in Germany. There is no hosting provider.',
              notes: [decision('Confirm.')],
            },
            {
              text: 'Email sending: as of the repository the application sends no email. The planned registration (issue 175) brings sending over SMTP.',
              notes: [
                decision(
                  'Name, seat and operator of the SMTP service. If it is an own mail server, there is no sub-processor. If it is a provider, it is entered here and needs its own contract.',
                ),
              ],
            },
            {
              text: 'Identity provider: OIDC sign in uses an identity provider (currently Keycloak).',
              notes: [
                decision(
                  'Who runs it and whether it is open to users of the application. If a third party runs it, that party is entered here for users who sign in over OIDC.',
                ),
              ],
            },
            {
              text: 'Backup storage:',
              notes: [
                decision(
                  'Location and operator. If a third party holds it, that party is entered here.',
                ),
              ],
            },
          ],
        },
      ],
    },
  ],
  stand: {
    text: 'Date:',
    notes: [decision('Date and version of the agreement')],
  },
}
