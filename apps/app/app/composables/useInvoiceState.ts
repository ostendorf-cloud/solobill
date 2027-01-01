// SPDX-License-Identifier: Elastic-2.0

/** The state of an invoice in words, the same in a row and in the panel. */
export function useInvoiceState() {
  const { t, locale } = useI18n()
  const { money } = useFormat()

  function describe(invoice: Displayed) {
    const display = invoiceDisplay(invoice, todayInBerlin())
    const count = 'days' in display ? display.days : 0
    const amount = 'cents' in display ? money(display.cents) : ''
    return {
      key: display.key,
      tone: displayTone[display.key],
      text: t(`invoiceStatus.${display.key}`, { count, amount }, count),
    }
  }

  /** With the day it was or is due, for the panel. */
  function sentence(invoice: Displayed) {
    const state = describe(invoice)
    if (!invoice.due_date || (state.key !== 'overdue' && state.key !== 'due')) return state
    const date = formatLongDay(invoice.due_date, locale.value, todayInBerlin())
    return {
      ...state,
      text:
        state.key === 'overdue'
          ? t('invoicePanel.overdueSince', { state: state.text, date })
          : t('invoicePanel.dueOn', { state: state.text, date }),
    }
  }

  return { describe, sentence }
}
