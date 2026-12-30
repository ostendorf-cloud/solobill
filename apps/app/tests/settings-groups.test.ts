// SPDX-License-Identifier: Elastic-2.0
import { describe, expect, it } from 'vitest'
import { oldSettingsAddress, settingsGroups } from '../app/utils/settings-groups'

describe('settings', () => {
  for (const role of ['owner', 'member', 'reader'])
    for (const push of [false, true]) {
      it(`${role} with push ${push}`, () => {
        expect(settingsGroups(role, push).map((group) => [group.id, ...group.cards])).toEqual([
          ['general', 'appearance', ...(push && role === 'owner' ? ['notifications'] : [])],
          ['business', 'business', 'vat', 'numbers'],
          ['accounts', 'accounts'],
          ['members', 'members'],
          ...(role === 'owner'
            ? [
                ['handover', 'handover'],
                ['mail', 'mail'],
              ]
            : []),
          ['import', 'import'],
          ['data', 'export'],
        ])
      })
    }
  const path = '/de-DE/businesses/demo/settings'
  it.each([
    ['vat', 'business'],
    ['numbers', 'business'],
    ['appearance', 'general'],
    ['notifications', 'general'],
    ['export', 'data'],
  ])('redirects %s', (tab, group) => {
    expect(oldSettingsAddress({ path, query: { tab, extra: ['a', 'b'] } })).toEqual({
      path,
      query: { tab: group, extra: ['a', 'b'] },
      hash: '#' + tab,
    })
  })
  for (const tab of [
    'import',
    'general',
    'data',
    'business',
    'accounts',
    'members',
    'mail',
    'unknown',
    null,
    ['vat', 'numbers'],
  ])
    it('keeps ' + String(tab), () => {
      expect(oldSettingsAddress({ path, query: { tab } })).toBeUndefined()
      expect(oldSettingsAddress({ path, query: {} })).toBeUndefined()
    })
})
