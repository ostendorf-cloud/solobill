// SPDX-License-Identifier: Elastic-2.0

import { createPinia, setActivePinia } from 'pinia'
import { expect, it, vi } from 'vitest'
import { useDocumentMail } from '../app/composables/useDocumentMail'
import { mailAttemptId } from '../app/utils/mail'

it('creates independent version seven attempt IDs with a millisecond timestamp', () => {
  const before = Date.now()
  const id = mailAttemptId()
  expect(id).toMatch(/^[a-f0-9]{8}-[a-f0-9]{4}-7[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/)
  expect(Number.parseInt(id.replaceAll('-', '').slice(0, 12), 16)).toBeGreaterThanOrEqual(before)
  expect(mailAttemptId()).not.toBe(id)
})

it.each(['invoice', 'quote'] as const)('keeps %s mail scoped to the document on replay', async (kind) => {
  const GET = vi.fn().mockResolvedValue({ data: { items: [] } })
  const POST = vi
    .fn()
    .mockRejectedValueOnce(new Error('offline'))
    .mockResolvedValue({ data: { state: 'accepted' } })
  vi.stubGlobal('useNuxtApp', () => ({ $api: { GET, POST } }))
  vi.stubGlobal('body', (response: { data: unknown }) => response.data)
  try {
    setActivePinia(createPinia())
    const mail = useDocumentMail('business', kind, 'document')
    const path = { business_id: 'business', [kind + '_id']: 'document' }
    const base = '/v1/businesses/{business_id}/' + kind + 's/{' + kind + '_id}/mail-'
    await mail.preview()
    expect(GET).toHaveBeenCalledWith(base + 'preview', { params: { path } })
    await mail.history('cursor')
    expect(GET).toHaveBeenCalledWith(base + 'attempts', { params: { path, query: { cursor: 'cursor' } } })
    const body = {
      id: mailAttemptId(),
      expected_latest_id: null,
      confirm_copy: false,
      recipient: 'test@example.org',
      subject: 'Edited',
      body: 'Hello',
    }
    await expect(mail.submit(body)).rejects.toThrow('offline')
    expect(POST).toHaveBeenCalledTimes(1)
    await expect(mail.submit(body)).resolves.toEqual({ state: 'accepted' })
    expect(POST.mock.calls).toEqual(Array(2).fill([base + 'attempts', { params: { path }, body }]))
  } finally {
    vi.unstubAllGlobals()
  }
})
