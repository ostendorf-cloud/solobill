// SPDX-License-Identifier: Elastic-2.0
import { afterAll, expect, it, vi } from 'vitest'
import { tokenRights } from '../app/utils/tokens'

// Nuxt imports these names by itself.
vi.stubGlobal('shallowRef', (value?: unknown) => ({ value }))
vi.stubGlobal('tokenRights', tokenRights)
const { saveTokenResume, takeTokenResume } = await import('../app/composables/useTokenResume')
afterAll(() => vi.unstubAllGlobals())

const business = '0199f3a2-7c10-7b3e-9d52-3f6a1c2b4d5e'
type Resume = Parameters<typeof saveTokenResume>[0]
function resume(input: Record<string, string> = {}, operation = 'create_api_key') {
  return {
    operation,
    input: { business, right: 'draft', expiry: '', name: 'Monthly', ...input },
  } as unknown as Resume
}

it('hands the values out once and only to their business', () => {
  const values = resume({ expiry: '2027-03-31T21:59:59.000Z' })
  expect(saveTokenResume(values)).toBe(business)
  expect(takeTokenResume(business)).toBe(values)
  expect(takeTokenResume(business)).toBeUndefined()

  saveTokenResume(values)
  expect(takeTokenResume(crypto.randomUUID())).toBeUndefined()
  expect(takeTokenResume(business)).toBeUndefined()
})

it.each([
  ['another operation', resume({}, 'set_password')],
  ['a path as business', resume({ business: '../../account' })],
  ['an unknown right', resume({ right: 'owner' })],
  ['an empty name', resume({ name: ' ' })],
  ['a broken expiry', resume({ expiry: 'tomorrow' })],
  ['an expiry in another form', resume({ expiry: '2027-03-31' })],
])('refuses %s and forgets earlier values', (_, invalid) => {
  saveTokenResume(resume())
  expect(saveTokenResume(invalid)).toBeUndefined()
  expect(takeTokenResume(business)).toBeUndefined()
})
