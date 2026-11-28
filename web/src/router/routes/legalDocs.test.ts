import { legalPath } from '@ostendorf-cloud/govue'
import { describe, expect, it } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'

import { withLocale } from '../locale'
import { routes } from '..'

describe('legal document routes', () => {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: withLocale(
      routes,
      () => router,
      () => 'de',
    ),
  })

  // The footer links and the language switch of govue build this path.
  it.each(['de', 'en'] as const)(
    'serves the privacy notice at the path govue fixes in %s',
    (code) => {
      const resolved = router.resolve(legalPath('privacy', code))
      expect(resolved.name).toBe('privacy')
      expect(resolved.params.locale).toBe(code)
    },
  )

  it.each(['de', 'en'] as const)('serves the data processing agreement at /%s/dpa', (code) => {
    const resolved = router.resolve(`/${code}/dpa`)
    expect(resolved.name).toBe('dpa')
    expect(resolved.params.locale).toBe(code)
  })

  it('does not serve the agreement under a language that does not exist', () => {
    expect(router.resolve('/fr/dpa').name).not.toBe('dpa')
  })
})
