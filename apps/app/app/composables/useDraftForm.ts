// SPDX-License-Identifier: Elastic-2.0

import { ApiError, type Business, type VatRegime } from '@solobill/api-client'

/** What the buttons under a form of a draft use. */
export interface DraftControls {
  saved: unknown
  dirty: boolean
  busy: boolean
  failure: unknown
  stale: boolean
  leaving: boolean
  leave: () => Promise<void>
  save: () => Promise<void>
  /** Saves unsaved changes and says whether the draft can now be issued. */
  prepare: () => Promise<boolean>
  preview: () => Promise<void>
  issue: () => Promise<void>
  remove: () => Promise<void>
}

interface Draft {
  id: string
  revision: number
  vat_regime: VatRegime
  save_vat_regime?: VatRegime
}

export interface DraftFormOptions<Values, Input, Document extends Draft> {
  business: () => Business
  /** The saved draft, none for a new one. */
  draft: () => Document | undefined
  /** Where the page of a document is, below the business. */
  path: 'invoices' | 'quotes'
  empty: () => Values
  toValues: (document: Document, locale: string) => Values
  toInput: (values: Values, regime: VatRegime, locale: string) => FormResult<Input>
  create: (businessId: string, input: Input) => Promise<Document>
  update: (businessId: string, id: string, input: Input, revision: number) => Promise<Document>
  issue: (businessId: string, id: string, revision: number) => Promise<unknown>
  remove: (businessId: string, id: string) => Promise<unknown>
  /** The texts that differ between the documents. */
  texts: () => { saved: string; issued: string; deleted: string; draftFileName: string }
}

/**
 * The form of a new or saved draft: what is typed, and saving, previewing, issuing and deleting.
 * The totals are those the API computed for the saved draft.
 */
export function useDraftForm<Values, Input, Document extends Draft>(
  options: DraftFormOptions<Values, Input, Document>,
) {
  const { locale } = useI18n()
  const localePath = useLocalePath()
  const notify = useNotify()
  const download = usePdfDownload(options.path)
  const { busy, failure, run } = useAction()
  const businessId = () => options.business().id!
  const list = () => `/businesses/${businessId()}/${options.path}`

  // The text in the fields is read in the language it was written in.
  const inputLocale = locale.value
  const initial = options.draft()
  const saved = shallowRef(initial)
  const values = ref(initial ? options.toValues(initial, inputLocale) : options.empty()) as Ref<Values>
  const snapshot = () => JSON.stringify(values.value)
  const baseline = ref(snapshot())
  const dirty = computed(() => snapshot() !== baseline.value)
  const { open: leaving, leave } = useUnsavedGuard(dirty)

  // A saved draft says which regime its next save applies: a correction keeps the one of its
  // original. A new draft takes the one of today.
  const regime = computed<VatRegime | null>(() => {
    const own = saved.value
    if (!own) return options.business().current_vat_regime || null
    const read = options.draft()
    return (read?.revision === own.revision ? read : own).save_vat_regime ?? null
  })
  const regimeChanged = computed(
    () => !!saved.value && !!regime.value && saved.value.vat_regime !== regime.value,
  )

  const errors = ref<Record<string, string>>({})
  const element = useTemplateRef<HTMLFormElement>('formElement')
  const stale = computed(() => failure.value instanceof ApiError && failure.value.code === 'draft_changed')

  // The fields the API named when it refused.
  const apiErrors = computed(() => {
    const result: Record<string, string> = {}
    if (!(failure.value instanceof ApiError)) return result
    for (const field of failure.value.fields) {
      const { path, codeKey } = describeField(field)
      const key = path.replace(/discount\.(amount_cents|percent_permyriad)$/, 'discount')
      result[key === 'service_period' ? 'service_date_from' : key] = codeKey
    }
    return result
  })
  const errorOf = (path: string) => errors.value[path] ?? apiErrors.value[path]
  const clearErrors = () => {
    errors.value = {}
  }

  async function focusProblem() {
    await nextTick()
    const target =
      element.value?.querySelector<HTMLElement>('[role="alert"][tabindex]') ??
      element.value?.querySelector<HTMLElement>('[aria-invalid="true"]')
    target?.focus()
  }

  /** Saves the draft and returns it. Returns null when the form is wrong. */
  async function store(): Promise<Document | null> {
    errors.value = {}
    if (!regime.value)
      throw new ApiError(409, 'vat_regime_missing', { title: '', status: 409, code: 'vat_regime_missing' })
    const result = options.toInput(values.value, regime.value, inputLocale)
    if (result.errors) {
      errors.value = result.errors
      return null
    }
    const document = saved.value
      ? await options.update(businessId(), saved.value.id, result.input, saved.value.revision)
      : await options.create(businessId(), result.input)
    saved.value = document
    values.value = options.toValues(document, inputLocale)
    baseline.value = snapshot()
    return document
  }

  /** The saved draft as it stands on the page: unsaved changes are saved first. */
  async function current(): Promise<Document | null> {
    return !saved.value || dirty.value || regimeChanged.value ? store() : saved.value
  }

  async function save() {
    const isNew = !saved.value
    let document: Document | null = null
    const done = await run(async () => (document = await store()))
    const result = document as Document | null
    if (done && result) {
      notify.success(options.texts().saved)
      if (isNew) await navigateTo(localePath(`${list()}/${result.id}`))
    } else await focusProblem()
  }

  async function preview() {
    const done = await run(async () => {
      const document = await current()
      if (document) await download(businessId(), document.id, options.texts().draftFileName)
    })
    if (!done || Object.keys(errors.value).length > 0) await focusProblem()
  }

  async function prepare() {
    let ready = false
    const done = await run(async () => {
      ready = !!(await current())
    })
    if (!done || !ready) await focusProblem()
    return done && ready
  }

  async function issue() {
    let issued = false
    const done = await run(async () => {
      const document = await current()
      if (!document) return
      await options.issue(businessId(), document.id, document.revision)
      baseline.value = snapshot()
      issued = true
    })
    if (done && issued) notify.success(options.texts().issued)
    else await focusProblem()
  }

  async function remove() {
    const document = saved.value
    if (!document) return
    const done = await run(() => options.remove(businessId(), document.id))
    if (!done) return focusProblem()
    baseline.value = snapshot()
    notify.success(options.texts().deleted)
    await navigateTo(localePath(list()))
  }

  return reactive({
    values,
    saved,
    dirty,
    regime,
    regimeChanged,
    busy,
    failure,
    stale,
    leaving,
    leave,
    errorOf,
    clearErrors,
    save,
    prepare,
    preview,
    issue,
    remove,
  })
}
