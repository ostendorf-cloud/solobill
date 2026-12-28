// SPDX-License-Identifier: Elastic-2.0

import source from '../../i18n/locales/en-US.json'
import type { Settings } from '../../shared/settings'
import { languageStartPage } from '../../shared/start'

// Written once at build time: the prerender renders this route into index.html. No server runs.
export default defineEventHandler((event) => {
  setHeader(event, 'Content-Type', 'text/html; charset=utf-8')
  const settings = useRuntimeConfig(event).public as unknown as Settings
  return languageStartPage(settings, source.app.name, '/')
})
