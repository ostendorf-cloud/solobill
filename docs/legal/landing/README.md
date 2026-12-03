# Landing site legal texts (draft)

Drafts of the imprint and the privacy policy of solobill.de, for issue 160.
They are review material for the owner and a lawyer. They are not legal advice.

## Files

- `imprint.de.md` and `imprint.en.md`: the imprint. The German text is binding.
- `privacy.de.md` and `privacy.en.md`: the privacy policy. The German text is binding.

## Why markdown under docs/

- The landing frontend and its server (`landing/`, `internal/siteserver`) exist on main. Its
  imprint is still a placeholder. The waitlist API and the Umami wiring do not exist on main yet.
- The privacy page of the site does not render `privacy.{de,en}.md`. It renders the notice from
  `landing/src/legal/privacy.{de,en}.ts` at solobill.de/{de,en}/privacy. That notice covers the
  website and the app, see `docs/legal/app/README.md`.
- The privacy draft in this directory is superseded by that notice. The owner checks during
  review whether website facts from it are missing in the rendered text.
- The imprint page takes `imprint.{de,en}.md` as the starting point, see `website-conventions`.
  Wiring it into the page is application code and is out of scope.

## Deviation from the issue

- Issue 160 and `docs/concepts/site.md` list a dispute resolution section in the imprint.
- The website conventions forbid it: no arbitration statement, no online dispute platform link.
- The draft omits it. Open question in `docs/concepts/site.md` already names the conflict.

## Facts taken from the repository or the issue

- Provider data (name, address, phone, VAT ID): the values equal the published ostendorf.tech
  imprint (`web/src/views/ImprintView.vue` in the ostendorf.tech repository).
  `docs/concepts/site.md` holds none of them. The owner confirms they apply to solobill.de.
- Imprint mail `info@solobill.de`: `docs/concepts/site.md`.
- Waitlist rules (48 hours, immediate deletion on unsubscribe, 12 months after the launch mail,
  no IP address): `docs/concepts/site.md` and the govue `optin` package documentation.
- Umami, proof of work, theme key `govue-theme`: govue v0.12.0 sources.
- Access log fields of the website (time, client address, method, route pattern, status, bytes,
  duration, no user agent): the `middleware.AccessLog` that govue v0.12.0 `frontend.New` sets up.
- Request limit on the whole website, keyed by IPv4 address or IPv6 /64, kept in memory:
  `internal/siteserver/server.go` passes `middleware.NewRateLimit` as `frontend.Config.RateLimit`.
  govue v0.12.0 applies it to every route.
- Language choice key `govue-language`, local storage or cookie: govue v0.12.0
  `web/src/i18n/languageStorage.ts` and `language/language.go`.
- Send counter that outlives an unsubscribe, per mailbox limit in the store: govue `optin`
  package documentation. `docs/concepts/site.md` says no trace of an unsubscribed address stays.
  The privacy policy follows the package documentation.
- Umami derived country, region, city and the monthly visitor id: `PrivacyView.vue` in the
  ostendorf.tech repository and govue `analytics`.

## Placeholders and open facts for the owner

- `[OPEN]` Storage kind of the language choice (local storage or cookie). It decides the
  statements "no cookies" and "no cookie banner".
- `[OPEN]` Same Umami instance as ostendorf.tech, and whether it runs on own hardware in
  Germany.
- `[OPEN]` Hosting of solobill.de on the same own hardware as ostendorf.tech.
- `[OPEN]` Retention of server logs (ostendorf.tech: 30 days).
- `[OPEN]` Retention of Umami data (ostendorf.tech: 14 months).
- `[OPEN]` Name and operator of the SMTP service, and whether a data processing agreement is
  needed.
- `[OPEN]` Consent under Art. 6(1)(a) GDPR for the waitlist (assumed, not confirmed).
- `[OPEN]` Competent supervisory authority.
- `[OPEN]` Date of publication.

## Statements the code does not prove yet

- `[NOT VERIFIED]` The website uses no third party service. The landing frontend and server
  exist, the waitlist API, the Umami wiring and the real legal texts do not.
- `[NOT VERIFIED]` No cookies. It holds only with the local storage kind for the language choice.
- `[NOT VERIFIED]` Fields of the ingress log.
- `[NOT VERIFIED]` Limit on the whole website. It is set in `internal/siteserver`. Recheck it when
  the waitlist API lands.
- `[NOT VERIFIED]` Limit per IP address on the waitlist form. The concept names only a limit per
  mailbox.
- `[NOT VERIFIED]` Umami derived data and monthly visitor id for the instance of solobill.de.
- `[NOT VERIFIED]` A privacy notice of the application exists. Issue 165 tracks it.
- `[NOT VERIFIED]` Umami is wired through govue `analytics` as described.
- `[NOT VERIFIED]` The deletion of confirmed entries 12 months after the launch message. govue
  `optin` offers `DeleteConfirmedBefore`, but stores no launch time.
- `[NOT VERIFIED]` Interval of the purge job.
- `[NOT VERIFIED]` DKIM, SPF and DMARC for solobill.de.
- `[NOT VERIFIED]` TLS at the ingress.

## Checklist when the site is built

- Compare every statement in the privacy policy with the code of `landing/`.
- The access log of `frontend.New` (client address, no user agent) settles the log field claim of
  the website. Only the ingress log stays unverified.
- Remove each marker once the owner supplied the fact or the code proves it.
- Check that the footer links both pages on every page and that the routes redirect by locale.
