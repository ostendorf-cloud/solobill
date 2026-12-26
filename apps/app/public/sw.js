// SPDX-License-Identifier: Elastic-2.0

// The service worker of solobill. It does one thing: it shows the notification of a web push and
// opens the page of its kind on a click. It keeps nothing and answers no request of the app. The
// only file it reads is push-texts.json, the texts in each language, which `task generate:web-push`
// writes from the message files of the app.

/** The page of the business that a click on each kind of message opens. */
const pages = {
  consent_ending: 'bank/connection',
  consent_ended: 'bank/connection',
  sync_failing: 'bank/connection',
}

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

/** The language of the payload when the app has it, else the first one. */
function pickLocale(locale, texts) {
  const known = Object.keys(texts || {})
  return known.includes(locale) ? locale : known[0] || 'en-US'
}

/**
 * The notification for a payload `{ kind, locale, business_id }`. `texts` maps a language to the
 * text of each kind. Without a text it says only the name of the app: a push must always show
 * something. An unknown kind or a business ID that is no UUID opens the start page of the language.
 */
function buildNotification(payload, texts, base = '/') {
  const kind = payload && typeof payload.kind === 'string' ? payload.kind : ''
  const business =
    payload && typeof payload.business_id === 'string' && uuid.test(payload.business_id)
      ? payload.business_id
      : ''
  const locale = pickLocale(payload && payload.locale, texts)
  const text = texts && texts[locale] ? texts[locale][kind] : undefined
  const page = business && Object.hasOwn(pages, kind) ? `/businesses/${business}/${pages[kind]}` : ''
  return {
    title: 'solobill',
    options: {
      ...(text ? { body: text } : {}),
      // One notification per kind and business: a newer one replaces an older one.
      tag: [kind, business].filter(Boolean).join(':') || 'solobill',
      lang: locale,
      icon: base + 'icons/icon-192.png',
      data: { url: base + locale + page },
    },
  }
}

/** A window that already shows the target. A window on something else is never taken over. */
function findWindow(windows, address) {
  const path = new URL(address).pathname
  return windows.find((client) => new URL(client.url).pathname === path) || null
}

if (
  typeof self !== 'undefined' &&
  typeof self.addEventListener === 'function' &&
  typeof window === 'undefined'
) {
  // The worker sits at the root of the app, so its scope is the base path, with a final slash.
  const base = new URL(self.registration.scope).pathname
  const loadTexts = () =>
    fetch(base + 'push-texts.json', { cache: 'no-cache' }).then((response) =>
      response.ok ? response.json() : null,
    )

  self.addEventListener('install', () => self.skipWaiting())
  self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()))

  self.addEventListener('push', (event) => {
    let payload = null
    try {
      payload = event.data ? event.data.json() : null
    } catch {
      // A payload that is no JSON still shows the name of the app.
    }
    event.waitUntil(
      loadTexts()
        .catch(() => null)
        .then((texts) => {
          const note = buildNotification(payload, texts, base)
          return self.registration.showNotification(note.title, note.options)
        }),
    )
  })

  self.addEventListener('notificationclick', (event) => {
    event.notification.close()
    const url = new URL(event.notification.data.url, self.location.origin).href
    event.waitUntil(
      self.clients
        .matchAll({ type: 'window', includeUncontrolled: true })
        .then((windows) => {
          const open = findWindow(windows, url)
          return open ? open.focus() : self.clients.openWindow(url)
        })
        .catch(() => self.clients.openWindow(url)),
    )
  })
}

if (typeof module !== 'undefined' && module.exports) {
  module.exports = { pickLocale, buildNotification, findWindow }
}
