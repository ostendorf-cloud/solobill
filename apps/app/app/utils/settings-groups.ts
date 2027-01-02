// SPDX-License-Identifier: Elastic-2.0
import type { LocationQuery } from 'vue-router'

export function settingsGroups(role: string | undefined, push: boolean) {
  const owner = role === 'owner'
  return [
    ...(owner && push ? [{ id: 'general' as const, cards: ['notifications'] }] : []),
    { id: 'business', cards: ['business', 'vat', 'numbers'] },
    { id: 'accounts', cards: ['accounts'] },
    { id: 'members', cards: ['members'] },
    ...(owner
      ? [
          { id: 'tokens' as const, cards: ['tokens'] },
          { id: 'mail' as const, cards: ['mail'] },
        ]
      : []),
    { id: 'import', cards: ['import'] },
    { id: 'data', cards: ['business-export'] },
  ] as const
}

export function oldSettingsAddress(
  { path, query, hash }: { path: string; query: LocationQuery; hash?: string },
  accountPath: string,
) {
  if (hash === '#appearance' || query.tab === 'appearance')
    return { path: accountPath, query: { ...query, tab: undefined }, hash: '#appearance' }
  if (hash === '#export' || query.tab === 'export')
    return { path, query: { ...query, tab: 'data' }, hash: '#business-export' }
  const tab = query.tab
  if (tab === 'handover') return { path, query: { ...query, tab: 'tokens' } }
  if (typeof tab !== 'string') return
  const group = settingsGroups('owner', true).find((item) => item.cards.some((card) => card === tab))
  if (group && group.id !== tab) return { path, query: { ...query, tab: group.id }, hash: '#' + tab }
}
