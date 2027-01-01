// SPDX-License-Identifier: Elastic-2.0

import { CircleAlert, FileText, Landmark } from '@lucide/vue'
import type { OverviewTask } from '@solobill/api-client'
import type { Component } from 'vue'

export interface TaskRow {
  key: string
  icon: Component
  tone: string
  title: string
  text: string
  action: string
  to: string
}

/** The words and the link of a task. A link only opens the place where the person decides. */
export function useOverviewTasks(businessId: string, writes: () => boolean) {
  const { t } = useI18n()
  const localePath = useLocalePath()
  const { money } = useFormat()
  const to = (path: string, query: Record<string, string> = {}) =>
    localePath({ path: `/businesses/${businessId}/${path}`, query })

  return (task: OverviewTask): TaskRow | null => {
    const { transaction, invoice, drafts } = task
    if (transaction) {
      const name = transaction.counterparty_name
      const amount = money(Math.abs(transaction.rest_cents))
      const spent = task.kind === 'record_expense'
      const review = to(`bank/${transaction.id}`)
      const named = spent ? t('overview.spent', { amount, name }) : t('overview.received', { amount, name })
      const unnamed = spent
        ? t('overview.spentUnnamed', { amount })
        : t('overview.receivedUnnamed', { amount })
      const row = { key: `${task.kind}-${transaction.id}`, icon: Landmark, title: name ? named : unnamed }
      if (!spent)
        return {
          ...row,
          tone: 'bg-success/15 text-success',
          text: t('overview.fits', { number: invoice?.number ?? '' }),
          action: writes() ? t('overview.match') : t('overview.viewTransaction'),
          to: review,
        }
      return {
        ...row,
        tone: 'bg-muted text-muted-foreground',
        text: t('overview.noExpense'),
        action: writes() ? t('overview.recordExpense') : t('overview.viewTransaction'),
        to: writes() ? to('expenses/new', { transaction: transaction.id }) : review,
      }
    }
    if (invoice) {
      const days = invoice.overdue_days
      return {
        key: `${task.kind}-${invoice.id}`,
        icon: CircleAlert,
        tone: 'bg-destructive/15 text-destructive',
        title: t('overview.overdueInvoice', { number: invoice.number, count: days }, days),
        text: t('overview.customerAmount', {
          customer: invoice.customer_name,
          amount: money(invoice.open_cents),
        }),
        action: t('overview.viewInvoice'),
        to: to('invoices', { invoice: invoice.id }),
      }
    }
    if (!drafts) return null
    const names = drafts.customer_names.join(', ')
    const more = drafts.customer_count - drafts.customer_names.length
    return {
      key: task.kind,
      icon: FileText,
      tone: 'bg-severity-high/15 text-severity-high',
      title: t('overview.drafts', { count: drafts.count }, drafts.count),
      text: more > 0 ? t('overview.moreCustomers', { names, count: more }, more) : names,
      action: t('overview.viewDrafts'),
      to: to('invoices', { state: 'draft' }),
    }
  }
}
