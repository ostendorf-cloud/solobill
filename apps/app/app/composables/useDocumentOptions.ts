// SPDX-License-Identifier: Elastic-2.0

import { languages as apiLanguages, type Customer, type Language } from '@solobill/api-client'

interface Values {
  customerId: string
  language: Language
}

/**
 * The choices of customer and language in the form of a draft. A new draft takes the language of
 * its customer.
 */
export function useDocumentOptions(options: {
  customers: () => Customer[]
  values: () => Values
  saved: () => { customer_id: string } | undefined
}) {
  const { t } = useI18n()
  const { languages } = useAppearance()

  watch(
    () => options.values().customerId,
    (id) => {
      const customer = options.customers().find((item) => item.id === id)
      if (customer && !options.saved()) options.values().language = customer.language
    },
  )

  const customerOptions = computed(() => [
    { value: '', label: t('invoices.chooseCustomer') },
    ...options
      .customers()
      .filter((item) => !item.archived || item.id === options.saved()?.customer_id)
      .map((item) => ({ value: item.id, label: item.name })),
  ])
  const languageOptions = computed(() =>
    apiLanguages.map((code) => ({
      value: code,
      label: languages.value.find((item) => item.code === code)?.name ?? code,
    })),
  )
  return { customerOptions, languageOptions }
}
