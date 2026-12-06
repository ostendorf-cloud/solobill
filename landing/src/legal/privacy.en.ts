/**
 * Copyright 2026 Simon Ostendorf
 * SPDX-License-Identifier: Elastic-2.0
 */

import { decision, unverified, type LegalText } from './document'

// Privacy notice of the service (issue 165), English convenience translation
// of privacy.de.ts. The German text is binding. Both files keep the same
// blocks and notes in the same order, document.test.ts fails when they differ.
export const privacyEn: LegalText = {
  title: 'Privacy notice',
  intro: [
    {
      type: 'p',
      text: 'This notice covers the website solobill.de and the application at app.solobill.de. It describes what solobill itself processes about its users and visitors. For the data a user stores about their own customers in the Service, the user is the controller and solobill is their processor, see the data processing agreement.',
      notes: [
        decision(
          'What the website itself processes, such as server logs. Today the website has no form and no analytics. A later waitlist needs its own section. The owner confirms.',
        ),
      ],
    },
  ],
  sections: [
    {
      title: '1. Summary',
      blocks: [
        {
          type: 'ul',
          items: [
            { text: 'We store your account data to sign you in and to provide the Service.' },
            {
              text: 'We set only the cookies needed for signing in. There are no advertising or analytics cookies.',
            },
            {
              text: 'We run the Service on our own hardware in Germany, without a hosting provider.',
              notes: [decision('The owner confirms.')],
            },
            {
              text: 'We use no analytics service in the application.',
              notes: [unverified('A search of the code found none. The owner confirms.')],
            },
          ],
        },
      ],
    },
    {
      title: '2. Controller',
      blocks: [
        { type: 'lines', lines: ['{address}'] },
        { type: 'p', text: 'Email: {email}' },
        {
          type: 'note',
          note: decision(
            'Contact person for data subjects and, if required, a data protection officer.',
          ),
        },
      ],
    },
    {
      title: '3. Which data we process',
      blocks: [
        { type: 'h3', text: 'Account' },
        { type: 'p', text: 'If you have an account, we store:' },
        {
          type: 'ul',
          items: [
            { text: 'your email address' },
            { text: 'your role (owner or member) and the status of the account' },
            {
              text: 'your password as an Argon2id hash, not in plain text, if you sign in with a password',
            },
            {
              text: 'your TOTP secret for the second factor and the counter of the last code used',
            },
            { text: 'your passkeys: identifier, name, public key, counter, times of use' },
            {
              text: 'the user handle of your account for passkeys, a random value that exists while you hold at least one passkey',
            },
            {
              text: 'the identifier (subject) of your account at the identity provider, if you sign in over OIDC',
            },
            { text: 'the times the account was created and changed' },
          ],
        },
        {
          type: 'note',
          note: unverified(
            'The list follows a read of the migrations for accounts, invites and passkeys. It is compared with the schemas before publication.',
          ),
        },
        {
          type: 'p',
          text: 'The TOTP secret sits in plain text in the database. We say so openly because it matters for your risk assessment.',
        },
        { type: 'h3', text: 'Invitation' },
        {
          type: 'p',
          text: 'If someone invites you, we store your email address, the role, a hash of the invite token, the expiry time, the time of redemption and the identifier of the account that created the invitation. An invitation is valid for seven days by default.',
        },
        {
          type: 'p',
          text: 'When you redeem it, we generate the TOTP secret for your new account and store it with the invitation until you confirm it with a code. This secret also sits in plain text in the database.',
        },
        { type: 'h3', text: 'Seller profile and entries' },
        {
          type: 'p',
          text: 'Your seller profile (name, address, tax number, VAT ID, bank details, email, phone, website) and your entries are your data as a user. We process them to provide the Service. They may contain data of your customers. The data processing agreement covers that.',
        },
        { type: 'h3', text: 'Registration' },
        {
          type: 'note',
          note: decision(
            'Registration is not enabled in the code yet (issue 175). Per the concept the text names the version of the terms of use and the time of acceptance. Further data at registration, for example a confirmation email, is for the owner to set.',
          ),
        },
        { type: 'h3', text: 'Server logs' },
        {
          type: 'p',
          text: 'The application writes one log line per request with time, IP address, method, route pattern, status code, number of bytes and duration. It contains neither your input nor the browser type.',
          notes: [
            unverified(
              'The fields follow the govue access log (middleware.AccessLog) and must be checked against the output of the application.',
            ),
          ],
        },
        {
          type: 'p',
          text: 'The ingress keeps its own access log.',
          notes: [
            unverified(
              'Content and retention of the ingress log. Both are in the infrastructure repository.',
            ),
          ],
        },
        {
          type: 'p',
          text: 'Retention:',
          notes: [
            decision(
              'Retention of the logs. For ostendorf.tech it is 30 days. The owner sets the period for solobill.',
            ),
          ],
        },
        { type: 'h3', text: 'Protection against overload and abuse' },
        {
          type: 'p',
          text: 'We limit login attempts per IP address and per account. The counters live in working memory and expire on their own. For this limit the address of a request is evaluated. For IPv6 the network of the first 64 bits counts.',
        },
      ],
    },
    {
      title: '4. Cookies and local storage',
      blocks: [
        {
          type: 'p',
          text: 'We set only technically necessary cookies. A consent banner is not needed for them (Section 25(2) no. 2 TDDDG).',
        },
        {
          type: 'table',
          head: ['Cookie', 'Purpose', 'Duration'],
          rows: [
            ['__Host-session', 'keeps your session after sign in', 'until sign out or expiry'],
            [
              '__Host-login',
              'holds the state of a sign in in progress over OIDC',
              'short, for that flow only',
            ],
            [
              'solobill_invite_oidc',
              'holds an invitation in progress over OIDC',
              'until the sign in returns, otherwise until you close the browser',
            ],
            [
              '__Host-govue-passkey',
              'holds the state of a passkey sign in in progress',
              'short, for that flow only',
            ],
            [
              '__Host-solobill_invite',
              'carries an invitation with a local account in progress',
              'one hour',
            ],
          ],
        },
        {
          type: 'p',
          text: 'The cookie __Host-solobill_invite carries the tenant identifier and the invite token from the request for the TOTP secret to its confirmation. It is HttpOnly, Secure and SameSite Strict. It holds only values the invite link already gave your browser.',
        },
        {
          type: 'note',
          note: unverified(
            'The names in the first, second and fourth row come from the govue documentation and are still to be checked against the running Service. The details of the fifth row come from the code (internal/httpapi/auth_handlers.go), not from a running Service. Without TLS (development only) the cookie prefix is missing. The details of the third row come from the code (internal/auth/oidc.go): HttpOnly, Secure, SameSite Lax, no __Host- prefix and no Max-Age, so the browser drops it when it closes. The sign in callback clears it as soon as it reaches the session step, whatever the outcome. Its signed value is valid for 10 minutes. The session lasts 2 hours without activity and at most 12 hours. These are govue defaults (session.DefaultIdle and session.DefaultLifetime in govue v0.15.0). solobill passes only the store and the plain HTTP flag to the session manager (cmd/solobill/main.go), so it sets no value of its own.',
          ),
        },
        {
          type: 'p',
          text: 'CSRF protection uses no cookie of its own. The token is derived from the session.',
        },
        {
          type: 'p',
          text: "Your browser's local storage (localStorage) holds your colour mode choice (govue-theme) and your language choice. Both stay on your device and only restore your choice.",
          notes: [unverified('Name of the key for the language choice.')],
        },
      ],
    },
    {
      title: '5. Legal bases',
      blocks: [
        {
          type: 'ul',
          items: [
            {
              text: 'Account, sign in, session and provision of the Service: contract, Art. 6(1)(b) GDPR.',
            },
            {
              text: 'Server logs and protection against abuse: legitimate interest, Art. 6(1)(f) GDPR. Our interest is secure and stable operation.',
            },
            {
              text: 'Retention of bookkeeping data where we ourselves are legally bound: Art. 6(1)(c) GDPR.',
              notes: [
                decision(
                  'A lawyer checks whether and which duties bind the provider itself. The retention duties of the user (Section 147 AO, Section 14b UStG) bind the user, not the provider.',
                ),
              ],
            },
          ],
        },
      ],
    },
    {
      title: '6. Recipients',
      blocks: [
        {
          type: 'ul',
          items: [
            {
              text: 'We run the Service ourselves on our own hardware in Germany. There is no hosting provider.',
              notes: [decision('The owner confirms.')],
            },
            {
              text: 'Email: as of the repository the application sends no email. The planned registration brings it.',
              notes: [
                decision(
                  'Name and operator of the SMTP service, see annex 3 of the data processing agreement.',
                ),
              ],
            },
            {
              text: 'Identity provider: if you sign in over OIDC, the sign in uses the identity provider of the Service (currently Keycloak).',
              notes: [
                decision(
                  'Who runs it and whether it is open to users of the application. The owner decides whether OIDC sign in applies to public users.',
                ),
              ],
            },
            {
              text: 'There are no further recipients.',
              notes: [decision('The owner confirms.')],
            },
          ],
        },
        {
          type: 'p',
          text: 'No transfer to a third country takes place.',
          notes: [decision('This also covers backups and the email service.')],
        },
      ],
    },
    {
      title: '7. Retention',
      blocks: [
        {
          type: 'ul',
          items: [
            {
              text: 'Account and entries: until the end of the contract. Issued documents, booked payments, booked expenses, booked other income, receipts and other files are immutable. The application does not delete them. You can delete drafts of documents, expenses and other income and single passkeys. Customers and catalogue items are only marked as deleted.',
              notes: [
                unverified(
                  'There is no way to delete an account, a tenant or all data of an account. The owner decides when and how to delete after the contract ends, see the data processing agreement, section 9.',
                ),
              ],
            },
            {
              text: 'Invitations: until redemption or expiry.',
              notes: [unverified('Whether expired invitations are deleted.')],
            },
            { text: 'Logs:', notes: [decision('Period')] },
            { text: 'Backups:', notes: [decision('Schedule and retention')] },
          ],
        },
      ],
    },
    {
      title: '8. Your rights',
      blocks: [
        { type: 'p', text: 'You have the right to:' },
        {
          type: 'ul',
          items: [
            { text: 'access (Art. 15 GDPR)' },
            { text: 'rectification (Art. 16 GDPR)' },
            { text: 'erasure (Art. 17 GDPR), unless a retention duty prevents it' },
            { text: 'restriction of processing (Art. 18 GDPR)' },
            { text: 'data portability (Art. 20 GDPR)' },
            { text: 'object to processing based on Art. 6(1)(f) GDPR (Art. 21 GDPR)' },
          ],
        },
        {
          type: 'p',
          text: 'Contact {contact}. Data of your customers in the Service concerns the user as controller. If you are a customer of a user and want access, contact that user.',
        },
        {
          type: 'p',
          text: 'You have the right to lodge a complaint with a supervisory authority.',
          notes: [
            decision(
              'The competent supervisory authority with its address. Proposal: the State Commissioner for Data Protection and Freedom of Information of North Rhine-Westphalia. The owner confirms.',
            ),
          ],
        },
        {
          type: 'p',
          text: 'The provision of data is contractual: without an email address and credentials we cannot run an account. No automated decision making including profiling takes place.',
        },
      ],
    },
    {
      title: '9. Security',
      blocks: [
        {
          type: 'p',
          text: 'The connection to the application is encrypted with TLS. Further measures are in annex 2 of the data processing agreement.',
          notes: [unverified('TLS at the ingress.')],
        },
      ],
    },
    {
      title: '10. Changes',
      blocks: [
        {
          type: 'p',
          text: 'We adapt this notice when the Service or the law changes.',
        },
      ],
    },
  ],
  stand: {
    text: 'Date:',
    notes: [decision('Date of publication')],
  },
}
