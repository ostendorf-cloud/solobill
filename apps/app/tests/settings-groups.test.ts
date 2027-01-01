// SPDX-License-Identifier: Elastic-2.0
import { describe, expect, it } from 'vitest'
import { oldSettingsAddress, settingsGroups } from '../app/utils/settings-groups'

describe('settings', () => {
  for (const role of ['owner', 'member', 'reader'])
    for (const push of [false, true]) {
      it(`${role} with push ${push}`, () => {
        expect(settingsGroups(role, push).map((group) => [group.id, ...group.cards])).toEqual([
          ...(push && role === 'owner' ? [['general', 'notifications']] : []),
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
          ['data', 'business-export'],
        ])
      })
    }
  const path = '/de-DE/businesses/demo/settings'
  const account = '/de-DE/account'
  for (const name of ['appearance', 'export'])
    for (const link of [{ query: { tab: name } }, { query: {}, hash: '#' + name }])
      it('moves ' + JSON.stringify(link), () => {
        expect(
          oldSettingsAddress({ path, query: link.hash ? {} : { tab: name }, hash: link.hash }, account),
        ).toEqual(
          name === 'appearance'
            ? { path: account, query: {}, hash: '#appearance' }
            : { path, query: { tab: 'data' }, hash: '#business-export' },
        )
      })
  it.each([
    ['vat', 'business'],
    ['numbers', 'business'],

    ['notifications', 'general'],
  ])('redirects %s', (tab, group) => {
    expect(oldSettingsAddress({ path, query: { tab, extra: ['a', 'b'] } }, account)).toEqual({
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
      expect(oldSettingsAddress({ path, query: { tab } }, account)).toBeUndefined()
      expect(oldSettingsAddress({ path, query: {} }, account)).toBeUndefined()
    })
})
