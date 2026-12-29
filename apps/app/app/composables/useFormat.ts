// SPDX-License-Identifier: Elastic-2.0

/** Amounts, numbers days and people in the active locale. */
export function useFormat() {
  const { t, locale } = useI18n()
  return {
    money: (cents: number) => formatMoney(cents, locale.value),
    quantity: (thousandths: number) => formatQuantity(thousandths, locale.value),
    rate: (permyriad: number) => formatRate(permyriad, locale.value),
    day: (value: string) => formatDay(value, locale.value),
    /** A record keeps the ID of a person whose account was deleted, but no name. */
    person: (name: string) => name || t('account.deletedPerson'),
    time: (value: string) =>
      new Intl.DateTimeFormat(locale.value, {
        dateStyle: 'medium',
        timeStyle: 'short',
        timeZone: 'Europe/Berlin',
      }).format(new Date(value)),
  }
}
