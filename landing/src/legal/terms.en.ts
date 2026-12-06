/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import type { TermsText } from './terms'

// Convenience translation of terms.de.ts. The German text is binding. The
// structure matches the German text one to one: document.test.ts fails when a
// section, a paragraph or a note is missing in one language.
export const termsEn: TermsText = {
  title: 'Terms and conditions',
  sections: [
    {
      title: '1. Scope and contracting party',
      items: [
        {
          text: 'These terms apply to the use of the web application solobill at app.solobill.de (the "Service").',
        },
        {
          text: 'The provider and contracting party is {operator}, email {email} (the "Provider").',
          notes: [
            {
              kind: 'decision',
              text: 'The owner confirms that these details apply to the Service. They come from the imprint of the website solobill.de, the landing imprint (pull request 192).',
            },
          ],
        },
        {
          text: 'A user is anyone who has an account in the Service.',
          notes: [
            {
              kind: 'decision',
              text: 'The Service targets self-employed people and sole traders (business users under Section 14 of the German Civil Code). The owner decides whether consumers are admitted too, see issue 28. Right of withdrawal, liability and price statements depend on it. If the Service sells to businesses only, registration needs a confirmation that the user acts as a business.',
            },
          ],
        },
        {
          text: 'Conflicting terms of the user do not apply, even if the Provider does not expressly object to them.',
        },
        {
          text: 'The terms of ostendorf.tech do not apply to the Service.',
        },
      ],
    },
    {
      title: '2. Service',
      items: [
        {
          text: "solobill supports the bookkeeping of a sole trader. The Service creates offers and invoices, records payments, expenses and other income, keeps an asset register with a depreciation schedule, manages receipts and calculates a cash basis profit statement (EÜR) from the user's entries.",
        },
        {
          text: 'The Service is software that the Provider makes available over the internet. The user gets no right to source code or software. The user gets a simple, non-transferable right to use the Service for their own purposes for as long as the contract runs.',
        },
        {
          text: 'The scope follows the description of the Service at the time of registration. The Provider may develop the Service and change features if the core of the service stays and the change is reasonable for the user.',
        },
        {
          text: 'The Provider owes no particular result, for example no particular tax treatment.',
        },
      ],
    },
    {
      title: '3. No tax or legal advice',
      items: [
        {
          text: 'The Service supports bookkeeping. It does not replace tax advice or legal advice. The Provider does not advise.',
        },
        {
          text: "Reports, in particular the EÜR, are calculated from the user's entries. The user checks every value before taking it into a tax return or a document.",
        },
        {
          text: 'The duties of proper bookkeeping, of retention, of filing tax and VAT returns and of correct invoice details stay with the user. The user is responsible for the content and correctness of their invoices and entries.',
        },
      ],
    },
    {
      title: '4. Registration and account',
      items: [
        {
          text: 'Use requires an account.',
          notes: [
            {
              kind: 'unverified',
              text: 'The code has no public registration yet. Accounts are currently created by invitation. Who may register and how depends on issue 28 and issue 175.',
            },
          ],
        },
        {
          text: 'The user gives truthful details at registration and keeps them up to date.',
        },
        {
          text: 'Every user has their own account. The credentials are kept secret and are not passed to third parties. The user uses a strong password and, where offered, a second factor (TOTP) or a passkey.',
        },
        {
          text: 'The user informs the Provider without delay if they suspect misuse of their account.',
        },
        {
          text: 'By registering, the user confirms these terms. The Provider records the version of the terms and the time of the confirmation.',
          notes: [
            {
              kind: 'unverified',
              text: 'Storing version and time is planned in the registration concept (docs/concepts/self-registration.md) but not implemented.',
            },
          ],
        },
      ],
    },
    {
      title: '5. Price and payment',
      notes: [
        {
          kind: 'decision',
          text: 'The pricing model is not set. The owner decides: free or paid, price, billing period, payment method, VAT, late payment and a trial period. Until then the draft has no payment clause.',
        },
        {
          kind: 'decision',
          text: 'By the website rule, terms exist only for a service that sells something. If the Service stays free, the owner decides whether this page and the footer link stay.',
        },
      ],
      items: [],
    },
    {
      title: '6. Availability and maintenance',
      items: [
        {
          text: 'The Provider aims for trouble free operation. It owes no particular availability.',
          notes: [
            {
              kind: 'decision',
              text: 'The owner decides whether to promise an availability in percent.',
            },
          ],
        },
        {
          text: "Maintenance, updates and disruptions outside the Provider's control can interrupt the Service for a time. The Provider announces planned maintenance where possible.",
        },
        {
          text: 'The Service currently runs as a single instance of the application. Sessions live in working memory. A restart, for example for an update, signs all users out. Stored data stays.',
          notes: [
            {
              kind: 'unverified',
              text: 'The statement follows charts/solobill/README.md and changes when operation moves to several instances.',
            },
          ],
        },
      ],
    },
    {
      title: '7. User data, export, retention',
      items: [
        {
          text: "The data the user records in the Service remains the user's data. The Provider uses it only to provide the Service. The privacy notice and the data processing agreement of the Service regulate the details.",
          notes: [
            {
              kind: 'unverified',
              text: 'The privacy notice and the data processing agreement of the Service are drafts (issue 165) and not yet linked in the Service.',
            },
          ],
        },
        {
          text: 'Issued invoices, booked expenses and payments and uploaded receipts are immutable, so that the records meet the principles of proper bookkeeping. The user corrects them with a new entry, for example a correction invoice, not by editing or deleting. The user therefore cannot have issued documents and receipts deleted on request while the statutory retention period runs.',
        },
        {
          text: 'The user is responsible for retaining their records (Section 147 of the German Fiscal Code: ten years for books, eight years for accounting vouchers; Section 14b of the German VAT Act: eight years for invoices). The Provider recommends keeping your own regular copies of invoices and reports.',
          notes: [
            {
              kind: 'decision',
              text: 'A lawyer checks the periods against the current statute text. They come from the concept of the Service and are not checked against the statute.',
            },
          ],
        },
        {
          text: 'Export: the user can download invoices as PDF and export the EÜR of a year as CSV.',
          notes: [
            {
              kind: 'unverified',
              text: 'The code has no complete export of all data of an account. The owner decides whether to build it before registration opens or to promise an export on request.',
            },
          ],
        },
        {
          text: '[Rule on database backups]',
          notes: [
            {
              kind: 'decision',
              text: 'This repository holds no evidence of backups. The owner decides whether the Provider promises backups and names the schedule, the retention of backups and the restore. Until then the draft makes no promise about backups or restoring.',
            },
          ],
        },
        {
          text: 'The user does not upload unlawful content or malware. Receipts are images (JPEG or PNG) or PDF documents the user needs for bookkeeping.',
        },
      ],
    },
    {
      title: '8. User duties, permitted use',
      items: [
        {
          text: 'The user uses the Service only within the law and these terms.',
        },
        {
          text: 'The following is not permitted:',
          bullets: [
            'attacks on the Service, bypassing protections and overloading the Service',
            'automated bulk requests',
            'access to the data of other users or attempts to gain it',
            'passing the access to third parties',
            'use for invoices that break the law',
          ],
        },
        {
          text: 'In case of a breach the Provider may block the account, after a prior warning where possible.',
        },
      ],
    },
    {
      title: '9. Liability',
      notes: [
        {
          kind: 'decision',
          text: 'The owner and a lawyer set the wording. The draft names the usual frame for contracts with business users. Consumers get narrower limits, see section 1 paragraph 3.',
        },
      ],
      items: [
        {
          text: 'The Provider is liable without limit for intent and gross negligence, for injury to life, body and health, under the Product Liability Act and where it gave a guarantee.',
        },
        {
          text: 'For slight negligence the Provider is liable only for the breach of an essential contractual duty. These are duties whose fulfilment makes the proper performance of the contract possible and on which the user can regularly rely. Liability is then limited to the foreseeable damage typical for this kind of contract.',
        },
        {
          text: 'The liability under paragraph 2 is limited in amount.',
          notes: [
            {
              kind: 'decision',
              text: 'Liability cap, for example the fee of one year. Cannot be set without a pricing model.',
            },
          ],
        },
        {
          text: "The Provider is not liable for tax consequences that result from the user's entries or from using reports without checking them, except in the cases of paragraph 1.",
        },
        {
          text: 'For loss of data the Provider is liable only if the user regularly backed up their data themselves and the damage would not have occurred with that backup.',
          notes: [
            {
              kind: 'decision',
              text: 'Check this paragraph with particular care, including its validity. It must not undermine the duties in section 7.',
            },
          ],
        },
        {
          text: 'The personal liability of employees and agents of the Provider follows paragraphs 1 to 5.',
        },
      ],
    },
    {
      title: '10. Term and termination',
      items: [
        {
          text: 'The contract runs for an indefinite time. The user can terminate at any time, where a fee is charged, at the end of the current billing period. The Provider can terminate with a notice of [period].',
          notes: [
            {
              kind: 'decision',
              text: 'Term and notice periods depend on the pricing model. The owner names the notice period of the Provider. The paragraph is a proposal.',
            },
          ],
        },
        {
          text: 'The right to terminate for good cause stays unaffected.',
        },
        {
          text: 'After the contract ends, the user can export their data for [period]. After that the Provider deletes the account and the data, unless the law requires it to keep them.',
          notes: [
            {
              kind: 'decision',
              text: 'The owner names the export period, for example 30 days, and decides when bookkeeping data that must be kept by law is deleted.',
            },
            {
              kind: 'unverified',
              text: 'The code has no account deletion and no way to delete receipts in the object store. See the privacy notice of the Service.',
            },
          ],
        },
      ],
    },
    {
      title: '11. Changes to the terms',
      items: [
        {
          text: 'The Provider may change these terms for an objective reason, for example a change in the law, new features or a gap in the text.',
        },
        {
          text: 'It announces the change by email at least [period] before it takes effect and points to the right to object and its consequences.',
          notes: [
            {
              kind: 'decision',
              text: 'The owner names the period, for example six weeks.',
            },
          ],
        },
        {
          text: 'If the user does not object within the period, the new terms apply. If the user objects, either side can terminate the contract when the change takes effect.',
          notes: [
            {
              kind: 'decision',
              text: 'A lawyer checks this deemed consent. It is only limitedly valid for consumers.',
            },
          ],
        },
      ],
    },
    {
      title: '12. Final provisions',
      items: [
        {
          text: 'German law applies, excluding the UN Convention on Contracts for the International Sale of Goods. Towards consumers this choice of law applies only as far as it does not remove the protection of mandatory provisions of their country of residence.',
          notes: [
            {
              kind: 'decision',
              text: 'A lawyer checks the sentence about consumers. If consumers are excluded, it goes.',
            },
          ],
        },
        {
          text: 'The place of jurisdiction is Aachen where the user is a merchant, a legal entity under public law or a special fund under public law.',
          notes: [
            {
              kind: 'decision',
              text: 'The owner confirms the place of jurisdiction.',
            },
          ],
        },
        {
          text: 'If a provision is invalid, the rest stays valid. The statutory rule replaces the invalid provision.',
        },
        {
          text: 'The contract language is German. The English version serves understanding. If they differ, the German version applies.',
        },
      ],
    },
  ],
  stand: {
    text: 'As of: [date and version]',
    notes: [
      {
        kind: 'decision',
        text: 'The owner sets date and version. The version is the value that registration stores together with the confirmation.',
      },
    ],
  },
}
