// SPDX-License-Identifier: Elastic-2.0
export const tokenRights = ['read', 'draft', 'full'] as const
export function tokenRight(scope: string, business: string) {
  if (scope === 'quote-handover:' + business) return 'legacy'
  return tokenRights.find((right) => scope === 'business-' + right + ':' + business)
}

export function localDay(date = new Date()) {
  return new Intl.DateTimeFormat('sv-SE').format(date)
}

export function tokenExpiry(period: string, custom: string, now = new Date()) {
  if (period === 'none') return ''
  const date = new Date(now)
  if (period === 'custom') {
    const [year, month, day] = custom.split('-').map(Number)
    if (!year || !month || !day || custom < localDay(now)) return undefined
    date.setFullYear(year, month - 1, day)
    if (localDay(date) !== custom) return undefined
  } else if (period === 'year') {
    const month = date.getMonth()
    date.setFullYear(date.getFullYear() + 1)
    if (date.getMonth() !== month) date.setDate(0)
  } else date.setDate(date.getDate() + Number(period))
  date.setHours(23, 59, 59, 0)
  return date.toISOString()
}
