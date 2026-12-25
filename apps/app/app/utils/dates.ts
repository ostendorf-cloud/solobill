// SPDX-License-Identifier: Elastic-2.0

/** A day such as `2026-03-04` in the format of the locale. The day never shifts with the time zone. */
export function formatDay(value: string, locale: string): string {
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeZone: 'UTC' }).format(
    new Date(`${value}T00:00:00Z`),
  )
}

/** The first day of the year of `now`, in local time, as an input field takes it. */
export function firstOfYear(now = new Date()): string {
  return `${now.getFullYear()}-01-01`
}
