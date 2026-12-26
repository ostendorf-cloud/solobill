// SPDX-License-Identifier: Elastic-2.0

/** Amounts, numbers and days through `Intl` with the active locale. */
export function useFormat() {
  const { locale } = useI18n()
  return {
    money: (cents: number) => formatMoney(cents, locale.value),
    quantity: (thousandths: number) => formatQuantity(thousandths, locale.value),
    rate: (permyriad: number) => formatRate(permyriad, locale.value),
    day: (value: string) => formatDay(value, locale.value),
    time: (value: string) =>
      new Intl.DateTimeFormat(locale.value, {
        dateStyle: 'medium',
        timeStyle: 'short',
        timeZone: 'Europe/Berlin',
      }).format(new Date(value)),
  }
}
