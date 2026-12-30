// SPDX-License-Identifier: Elastic-2.0
import type { LocationQuery } from 'vue-router'

export function settingsGroups(role: string | undefined, push: boolean) {
  const owner = role === 'owner'
  return [
    { id: 'general', cards: owner && push ? ['appearance', 'notifications'] : ['appearance'] },
    { id: 'business', cards: ['business', 'vat', 'numbers'] },
    { id: 'accounts', cards: ['accounts'] },
    { id: 'members', cards: ['members'] },
    ...(owner
      ? [
          { id: 'handover' as const, cards: ['handover'] },
          { id: 'mail' as const, cards: ['mail'] },
        ]
      : []),
    // The shared data group always puts export first.
    { id: 'import', cards: ['import'] },
    { id: 'data', cards: ['export'] },
  ] as const
}

export function oldSettingsAddress({ path, query }: { path: string; query: LocationQuery }) {
  const tab = query.tab
  if (typeof tab !== 'string') return
  const group = settingsGroups('owner', true).find((item) => item.cards.some((card) => card === tab))
  if (group && group.id !== tab) return { path, query: { ...query, tab: group.id }, hash: '#' + tab }
}
