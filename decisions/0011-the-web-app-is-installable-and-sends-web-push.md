---
status: accepted
date: 2026-12-26
---

# The web app is installable and sends web push

## Context

An owner has to hear about the bank connection without opening solobill. Every operator runs an installation at an address of their own.

## Options

- A native app. It would be a second codebase, and each installation has its own address.
- A shell around the web app. It has to be built and published in the stores.
- An installable web app with web push. The browser brings both.

## Decision

The web app is installable and receives web push. Each installation signs with a VAPID key pair of its own. The service worker only shows notifications: it has no `fetch` handler and no cache.

## Consequences

- There is one codebase.
- The worker keeps no data of a business on the device.
- An iPhone or iPad gets messages only from the Home Screen.
- The app does not work offline.
- Messages pass the push service of the browser vendor, encrypted.
