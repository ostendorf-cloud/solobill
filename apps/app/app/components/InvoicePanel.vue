<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronDown, ChevronRight, Download, FileCode, Maximize2 } from '@lucide/vue'
import type { InvoiceSummary } from '@solobill/api-client'

// One invoice at the side of the list: what it is, what is left to do, and behind a click the rest.
const props = defineProps<{ businessId: string; invoiceId: string; summary?: InvoiceSummary }>()
const { t, locale } = useI18n()
const localePath = useLocalePath()
const { money, quantity, rate } = useFormat()
const { sentence } = useInvoiceState()

const business = useBusinessQuery(props.businessId)
const query = useInvoiceQuery(props.businessId, props.invoiceId)
const accounts = useMoneyAccountsQuery(props.businessId)
const { status, error, retry } = useCombinedState(business, query)
const invoice = computed(() => query.data.value)
const writes = computed(() => canWrite(business.data.value?.role))
const { busy, failure, path, title, editable, followable, pdf, xrechnung, follow } = useInvoiceActions(
  props.businessId,
  props.invoiceId,
  () => invoice.value,
  () => writes.value,
)

const document = computed(() => invoice.value ?? props.summary)
const heading = computed(() => document.value?.number || title.value)
const customer = computed(() => document.value?.customer_name ?? '')
const description = computed(() => [customer.value, document.value?.subject].filter(Boolean).join(' · '))
const suggested = computed(() => props.summary?.suggested_transaction_id)
const state = computed(() => {
  const item = invoice.value
  if (!item) return undefined
  return sentence({ ...item, superseded: !!item.superseded_by, suggested_transaction_id: suggested.value })
})
const open = computed(() => invoice.value?.settlement?.open_cents ?? 0)

const lines = computed(() =>
  (invoice.value?.lines ?? []).map((line) => {
    const amount = line.quantity_thousandths
    const unit = t(`unitShort.${line.unit}`, amount === 1000 ? 1 : 2)
    const flat = line.unit === 'flat_rate' && amount === 1000
    return {
      key: line.position,
      text: line.description,
      detail: flat
        ? unit
        : t('invoicePanel.times', {
            quantity: `${quantity(amount)} ${unit}`,
            price: money(line.unit_price_cents),
          }),
      amount: money(line.net_cents),
    }
  }),
)
const service = computed(() => {
  const { service_date_from: from, service_date_to: to } = invoice.value ?? {}
  return from ? formatPeriod(from, to || from, locale.value) : ''
})
const facts = computed(() => {
  const item = invoice.value
  if (!item) return []
  const long = (value?: string) => (value ? formatPeriod(value, value, locale.value) : '')
  const formats = item.e_invoice
  const format = formats?.xrechnung.available ? 'both' : formats?.zugferd.available ? 'zugferd' : 'none'
  const said = state.value?.key === 'overdue' || state.value?.key === 'due'
  const partly = open.value !== 0 && open.value !== item.totals.gross_cents
  return [
    item.state === 'draft'
      ? {
          label: t('invoicePanel.edited'),
          value: props.summary ? long(todayInBerlin(new Date(props.summary.updated_at))) : '',
        }
      : { label: t('invoicePanel.issued'), value: long(item.issue_date) },
    { label: t('invoicePanel.service'), value: service.value },
    { label: t('invoicePanel.due'), value: said || item.cancellation ? '' : long(item.due_date) },
    {
      label: open.value < 0 ? t('payments.toRefund') : t('invoicePanel.remaining'),
      value: partly && !item.superseded_by ? money(Math.abs(open.value)) : '',
    },
    {
      label: t('invoicePanel.fromQuote'),
      value: item.source_quote?.number ?? '',
      to: localePath(`/businesses/${props.businessId}/quotes/${item.source_quote?.id}`),
    },
    { label: t('invoicePanel.corrects'), value: item.corrects?.number ?? '', invoice: item.corrects?.id },
    {
      label: t('invoicePanel.supersededBy'),
      value: item.superseded_by?.number ?? '',
      invoice: item.superseded_by?.id,
    },
    {
      label: t('invoicePanel.eInvoice'),
      value: item.state === 'issued' && !item.imported ? t(`invoicePanel.formats.${format}`) : '',
    },
  ].filter((fact) => fact.value)
})

const route = useRoute()
const beside = (id: string) => ({ path: route.path, query: { ...route.query, invoice: id } })

const payable = computed(
  () => writes.value && !!invoice.value?.settlement && open.value !== 0 && !invoice.value.superseded_by,
)
const paying = ref(false)
// The message stays while the person looks at something else, and closing the panel asks first.
const mailing = ref(false)
const mailed = ref(0)
const wrote = ref(false)
function write() {
  mailing.value = !mailing.value
  wrote.value = true
}
</script>

<template>
  <CustomDetailPanel
    :title="heading"
    :description="description || undefined"
    :close-label="t('dialog.close')"
    :address="{ key: 'invoice', value: invoiceId }"
  >
    <template v-if="document" #mark>
      <CustomerMark :customer-id="document.customer_id" :name="customer" />
    </template>
    <SectionState v-if="status !== 'content'" :status="status" :error="error" @retry="retry" />
    <div v-else-if="invoice && business.data.value" class="flex flex-col">
      <p class="text-3xl font-bold tabular-nums wrap-anywhere">{{ money(invoice.totals.gross_cents) }}</p>
      <p v-if="state" class="mt-1 text-sm" :class="state.tone">{{ state.text }}</p>

      <div class="mt-4 flex flex-wrap gap-2.5">
        <UiButton
          v-if="editable"
          as-child
          class="h-auto min-h-9 max-w-full whitespace-normal max-md:min-h-11"
        >
          <NuxtLink :to="path(invoiceId)">{{ t('invoicePanel.edit') }}</NuxtLink>
        </UiButton>
        <UiButton
          v-if="payable && suggested && open > 0"
          as-child
          class="h-auto min-h-9 max-w-full whitespace-normal max-md:min-h-11"
        >
          <NuxtLink :to="localePath(`/businesses/${businessId}/bank/${suggested}`)">{{
            t('invoicePanel.match')
          }}</NuxtLink>
        </UiButton>
        <UiButton
          v-if="payable"
          :variant="suggested && open > 0 ? 'outline' : 'default'"
          class="h-auto min-h-9 max-w-full whitespace-normal max-md:min-h-11"
          :disabled="busy || accounts.status.value === 'pending'"
          @click="paying = true"
        >
          {{ open < 0 ? t('payments.refund') : t('payments.record') }}
        </UiButton>
        <UiDropdownMenu>
          <UiDropdownMenuTrigger as-child>
            <UiButton
              variant="outline"
              class="h-auto min-h-9 max-w-full whitespace-normal max-md:min-h-11"
              :disabled="busy"
            >
              {{ t('invoicePanel.pdf') }}<ChevronDown aria-hidden="true" />
            </UiButton>
          </UiDropdownMenuTrigger>
          <UiDropdownMenuContent align="start">
            <UiDropdownMenuItem class="max-md:min-h-11" @select="pdf">
              <Download aria-hidden="true" />
              {{
                invoice.state === 'draft'
                  ? t('invoices.preview')
                  : invoice.imported
                    ? t('invoicePanel.original')
                    : t('invoices.download')
              }}
            </UiDropdownMenuItem>
            <UiDropdownMenuItem
              v-if="invoice.state === 'issued' && invoice.e_invoice?.xrechnung.available"
              class="max-md:min-h-11"
              @select="xrechnung"
            >
              <FileCode aria-hidden="true" />
              {{ t('eInvoice.download') }}
            </UiDropdownMenuItem>
            <UiDropdownMenuSeparator />
            <UiDropdownMenuItem as-child class="max-md:min-h-11">
              <NuxtLink :to="path(invoiceId)">
                <Maximize2 aria-hidden="true" />
                {{ t('invoicePanel.fullPage') }}
              </NuxtLink>
            </UiDropdownMenuItem>
          </UiDropdownMenuContent>
        </UiDropdownMenu>
        <UiButton
          v-if="writes && invoice.state === 'issued'"
          variant="outline"
          class="h-auto min-h-9 max-w-full whitespace-normal max-md:min-h-11"
          :aria-expanded="mailing"
          @click="write"
        >
          {{ t('invoicePanel.send') }}
        </UiButton>
      </div>
      <ProblemAlert class="mt-4" :error="failure" />
      <DocumentMail
        v-if="wrote"
        v-show="mailing"
        class="mt-4"
        part="message"
        kind="invoice"
        :business-id="businessId"
        :document-id="invoiceId"
        @sent="mailed++"
      />

      <section class="mt-5 border-t pt-3" aria-labelledby="panel-lines">
        <h3 id="panel-lines" class="text-[0.9375rem] font-semibold">
          {{ lines.length ? t('fields.lines') : t('totals.title') }}
        </h3>
        <p v-if="invoice.imported" class="mt-2 text-sm text-muted-foreground">{{ t('invoices.imported') }}</p>
        <dl
          class="mt-2 text-sm [&>div]:flex [&>div]:justify-between [&>div]:gap-4 [&>div]:border-t [&>div]:py-2.5 [&_dt]:min-w-0 [&_dt]:wrap-anywhere"
        >
          <div v-for="line in lines" :key="line.key">
            <dt>
              {{ line.text }} <span class="text-muted-foreground">{{ line.detail }}</span>
            </dt>
            <dd class="shrink-0 tabular-nums">{{ line.amount }}</dd>
          </div>
          <div v-if="invoice.totals.discount_cents" class="text-muted-foreground">
            <dt>{{ t('totals.discount') }}</dt>
            <dd class="tabular-nums">{{ money(-invoice.totals.discount_cents) }}</dd>
          </div>
          <template v-if="invoice.vat_regime === 'standard' && invoice.tax_case === 'domestic'">
            <div
              v-for="entry in invoice.totals.vat"
              :key="entry.rate_permyriad"
              class="text-muted-foreground"
            >
              <dt>{{ t('invoicePanel.vat', { rate: rate(entry.rate_permyriad) }) }}</dt>
              <dd class="tabular-nums">{{ money(entry.vat_cents) }}</dd>
            </div>
          </template>
          <div class="font-semibold">
            <dt>{{ t('invoicePanel.total') }}</dt>
            <dd class="tabular-nums">{{ money(invoice.totals.gross_cents) }}</dd>
          </div>
        </dl>
      </section>

      <dl
        class="mt-4 grid grid-cols-[minmax(0,9.375rem)_minmax(0,1fr)] gap-x-3 gap-y-2 border-t py-4 text-sm"
      >
        <template v-for="fact in facts" :key="fact.label">
          <dt class="text-muted-foreground">{{ fact.label }}</dt>
          <dd class="wrap-anywhere">
            <NuxtLink
              v-if="fact.to || fact.invoice"
              :to="fact.to ?? beside(fact.invoice!)"
              class="text-primary underline-offset-4 hover:underline max-md:-my-3 max-md:inline-block max-md:py-3"
              >{{ fact.value
              }}<ChevronRight class="ml-0.5 inline size-3.5 align-[-0.125em]" aria-hidden="true"
            /></NuxtLink>
            <template v-else>{{ fact.value }}</template>
          </dd>
        </template>
      </dl>

      <UiCollapsible v-if="invoice.settlement || (writes && invoice.state === 'issued')" class="border-t">
        <UiCollapsibleTrigger as-child>
          <UiButton
            variant="ghost"
            class="my-1.5 -ml-2 h-auto min-h-9 max-w-full whitespace-normal px-2 font-semibold text-muted-foreground has-[>svg]:px-2 max-md:min-h-11 [&[data-state=open]>svg]:rotate-90"
          >
            <ChevronRight aria-hidden="true" />
            {{ t('invoicePanel.history') }}
          </UiButton>
        </UiCollapsibleTrigger>
        <UiCollapsibleContent class="flex flex-col gap-6 pb-5">
          <InvoicePayments
            v-if="invoice.settlement"
            :business="business.data.value"
            :invoice="invoice"
            :hide-record="payable"
          />
          <DocumentMail
            v-if="writes && invoice.state === 'issued'"
            :key="mailed"
            part="history"
            kind="invoice"
            :business-id="businessId"
            :document-id="invoiceId"
          />
        </UiCollapsibleContent>
      </UiCollapsible>

      <p v-if="followable" class="flex flex-wrap items-center border-t pt-1.5 text-sm text-muted-foreground">
        <UiButton
          variant="ghost"
          class="-ml-2 px-2 font-semibold max-md:h-11"
          :disabled="busy"
          @click="follow('correct')"
          >{{ t('invoicePanel.correct') }}</UiButton
        >
        <span aria-hidden="true">·</span>
        <UiButton
          variant="ghost"
          class="px-2 font-semibold text-destructive hover:text-destructive max-md:h-11"
          :disabled="busy"
          @click="follow('cancel')"
          >{{ t('invoicePanel.cancel') }}</UiButton
        >
      </p>

      <PaymentDialog
        v-if="payable"
        v-model:open="paying"
        :business="business.data.value"
        :invoice-id="invoiceId"
        :accounts="accounts.data.value ?? []"
        :refund="open < 0"
        :open-cents="open"
      />
    </div>
  </CustomDetailPanel>
</template>
