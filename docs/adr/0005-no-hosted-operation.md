# 0005 solobill is built for SaaS but not operated as one

- Status: accepted
- Decider: the owner, on 2026-12-06.
- Date: 2026-12-06
- Issues: #175, #28

## Context

- solobill is multi tenant and has a landing site with a register button, so a hosted service is possible.
- The owner develops it and does not want to run a public service for third parties.
- Retrieving bank transactions over the XS2A interface makes the software an account information
  service. The owner's assessment is that the Zahlungsdiensteaufsichtsgesetz (ZAG) then requires a
  registration or licence from the BaFin. This is not verified here and not legal advice.
- Whoever operates the service, and not the author of the code, carries that duty.

## Decision

- Every feature that only makes sense for a public, third party service sits behind an operator
  switch. The switch is off by default, in every layer.
- Self registration: the site switch is `SITE_REGISTRATION_ENABLED`, off by default, and the chart
  value `site.registrationEnabled` is off. The app switch is planned as `REGISTRATION_ENABLED`, also
  off by default. No code reads it yet, see `docs/concepts/registration.md`.
- The landing page shows no register button unless the operator turned the site switch on.
- The first version has no bank import, see `docs/concepts/solobill.md`.
- A bank connection that reaches a bank through XS2A or an aggregator such as Enable Banking is
  planned and gets its own issue and concept. N26 support is a hard requirement. The connection
  sits behind its own switch, off by default in every layer, and starts only when the operator
  confirms that the legal basis exists.
- The aggregator client is a separate Go module, `github.com/ostendorf-cloud/enablebanking-go`. It
  holds no state and no switch. The switch lives in solobill.
- A statement file the user uploads is a separate question. This record does not decide it.

## Consequences

- A fresh install is a private tool with invite only access. An operator opens it on purpose.
- The two registration switches can drift. An operator sets both, see the section "Switch and
  configuration" in `docs/concepts/registration.md`.
- Turning a switch off removes no tenant or account that already exists.
- A future bank feature costs a switch and a documented operator duty, not only code.

## Alternatives

- Registration on by default, off by choice. Rejected: a fresh deployment would invite strangers
  before the operator accepted the duties of a public service.
- One shared switch read by the site from the app. Rejected for now: the site never reads app data,
  see `docs/concepts/site.md`.
- Build the bank connection and leave the licence to the user. Rejected: the code would offer a
  regulated service by default.
- Never build a bank connection. Rejected on 2026-12-06: the owner wants it, as an opt in feature.

## Related

- [registration concept](../concepts/registration.md): the app switch and the account model.
- [solobill concept](../concepts/solobill.md): bank import is a non goal of the first version. The
  later bank connection follows this record.
- [ADR 0002](0002-site-own-deployment.md): the site is its own deployment.
