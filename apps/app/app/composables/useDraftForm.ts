// SPDX-License-Identifier: Elastic-2.0

import {
  ApiError,
  type Business,
  type FieldError,
  type InvoiceInput,
  type QuoteInput,
  type Totals,
  type VatRegime,
} from '@solobill/api-client'

/** What the frame around the fields of a draft uses. */
export interface DraftControls {
  live: LivePreview
  /** The amounts the API computed, and whether the form has changed since. */
  amounts: { nets: Map<number, number>; totals?: Totals; stale: boolean }
  missing: FieldProblem[]
  fix: (path: string) => Promise<void>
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
  download: () => Promise<void>
  issue: () => Promise<void>
  remove: () => Promise<void>
}

interface Draft {
  id: string
  lines: { net_cents: number }[]
  totals: Totals
  revision: number
  vat_regime: VatRegime
  save_vat_regime?: VatRegime
}

export interface DraftFormOptions<
  Values extends { lines: LineValues[] },
  Input extends InvoiceInput | QuoteInput,
  Document extends Draft,
> {
  business: () => Business
  /** The saved draft, none for a new one. */
  draft: () => Document | undefined
  /** Where the page of a document is, below the business. */
  path: 'invoices' | 'quotes'
  kind: 'invoice' | 'cancellation' | 'quote'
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
 * The form of a new or saved draft: what is typed, its live preview, and saving, issuing and deleting.
 * The amounts are those the API computed for the preview. Only saving and issuing store something.
 */
export function useDraftForm<
  Values extends { lines: LineValues[] },
  Input extends InvoiceInput | QuoteInput,
  Document extends Draft,
>(options: DraftFormOptions<Values, Input, Document>) {
  const { locale } = useI18n()
  const localePath = useLocalePath()
  const route = useRoute()
  const notify = useNotify()
  const pdf = usePdfDownload(options.path)
  const request = usePreviewRequest(options.path)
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
  const { open: leaving, leave } = useUnsavedGuard(dirty, { allowSamePath: true })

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

  const live = useLivePreview(({ input }, signal) => request(businessId(), input, saved.value?.id, signal))
  // Sent again only when what the API would get has changed, not with every key.
  const printable = computed(() => {
    if (!regime.value) return { missing: {} }
    const result = options.toInput(values.value, regime.value, inputLocale)
    const missing = { ...result.errors, ...missingToPrint(values.value, options.kind) }
    return !result.input || Object.keys(missing).length > 0
      ? { missing }
      : { input: JSON.stringify([regime.value, result.input]) }
  })
  watch(
    () => JSON.stringify(printable.value),
    (_, before) => {
      const { input } = printable.value
      if (!input) return live.incomplete()
      const [, sent] = JSON.parse(input) as [VatRegime, Input]
      const keys = values.value.lines.map((line) => line.key)
      // The first page needs no pause: nobody has typed yet.
      live.update({ input: sent, keys }, before === undefined ? 0 : undefined)
    },
    { immediate: true },
  )
  /** What keeps the preview from showing the form: found here, or named by the API. */
  const missing = computed<FieldProblem[]>(() => {
    const here = Object.entries(printable.value.missing ?? {})
      // The customer stands at the top of the form.
      .sort(([a], [b]) => Number(b === 'customer_id') - Number(a === 'customer_id'))
      .map(([field, key]): FieldError => ({
        field,
        code: key === messageKey('fieldError.required') ? 'required' : 'invalid',
        detail: '',
      }))
    const named = live.status === 'failed' && live.error instanceof ApiError ? live.error.fields : []
    return [...here, ...named].map((field) => describeField(field, options.path))
  })

  const amounts = computed((): { nets: Map<number, number>; totals?: Totals; stale: boolean } => {
    const { shown, status } = live
    if (shown && status === 'live') return { nets: shown.nets, totals: shown.totals, stale: false }
    // A saved draft has its amounts even when it lacks what a page needs.
    const document: Draft | undefined = saved.value
    if (document && !dirty.value) {
      const keys = values.value.lines.map((line) => line.key)
      const nets = new Map(document.lines.map((line, index) => [keys[index]!, line.net_cents]))
      return { nets, totals: document.totals, stale: false }
    }
    return {
      nets: shown?.nets ?? new Map<number, number>(),
      totals: shown?.totals,
      stale: true,
    }
  })

  const errors = ref<Record<string, string>>({})
  const element = useTemplateRef<HTMLFormElement>('formElement')
  const stale = computed(() => failure.value instanceof ApiError && failure.value.code === 'draft_changed')

  function formPath(path: string) {
    return path === 'service_period'
      ? 'service_date_from'
      : path.replace(/discount\.(amount_cents|percent_permyriad)$/, 'discount')
  }

  // The fields the API named when it refused.
  const apiErrors = computed(() => {
    const result: Record<string, string> = {}
    if (!(failure.value instanceof ApiError)) return result
    for (const field of failure.value.fields) {
      const { path, codeKey } = describeField(field)
      result[formPath(path)] = codeKey
    }
    return result
  })
  const errorOf = (path: string) => errors.value[path] ?? apiErrors.value[path]
  const clearErrors = () => {
    errors.value = {}
  }

  // The field a person asked to fix. A closed section that holds it opens.
  const wanted = ref('')
  async function fix(path: string) {
    wanted.value = ''
    await nextTick()
    wanted.value = formPath(path)
    await opened()
    const field = element.value?.querySelector(`[data-field="${CSS.escape(wanted.value)}"]`)
    field?.querySelector<HTMLElement>('input, select, textarea, button')?.focus()
  }

  /** Waits until a closed section that was told to open shows its fields. */
  async function opened() {
    await nextTick()
    await new Promise((resolve) => requestAnimationFrame(resolve))
    await nextTick()
  }

  async function focusProblem() {
    await opened()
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
    const keys = values.value.lines.map((line) => line.key)
    saved.value = document
    values.value = options.toValues(document, inputLocale)
    // The same rows stay on the page, with their focus and their amounts.
    values.value.lines.forEach((line, index) => (line.key = keys[index] ?? line.key))
    baseline.value = snapshot()
    return document
  }

  /** The saved draft as it stands on the page: unsaved changes are saved first. */
  async function current(): Promise<Document | null> {
    return !saved.value || dirty.value || regimeChanged.value ? store() : saved.value
  }

  /** Goes from the page of a new draft to its own. `issue` asks there whether to issue it. */
  function open(document: Document, issue = false) {
    return navigateTo(
      { path: localePath(`${list()}/${document.id}`), query: route.query, state: { issue } },
      { replace: true },
    )
  }

  async function save() {
    const isNew = !saved.value
    let document: Document | null = null
    const done = await run(async () => (document = await store()))
    const result = document as Document | null
    if (done && result) {
      notify.success(options.texts().saved)
      if (isNew) await open(result)
    } else await focusProblem()
  }

  /** Saves the PDF of the draft as a file, which needs a saved draft. */
  async function download() {
    const done = await run(async () => {
      const document = await current()
      if (document) await pdf(businessId(), document.id, options.texts().draftFileName)
    })
    if (!done || Object.keys(errors.value).length > 0) await focusProblem()
  }

  async function prepare() {
    const isNew = !saved.value
    let ready: Document | null = null
    const done = await run(async () => (ready = await current()))
    const document = ready as Document | null
    if (!done || !document) {
      await focusProblem()
      return false
    }
    if (isNew) await open(document, true)
    return !isNew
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
    live,
    amounts,
    missing,
    wanted,
    fix,
    save,
    prepare,
    download,
    issue,
    remove,
  })
}
