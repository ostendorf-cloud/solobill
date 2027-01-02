// SPDX-License-Identifier: Elastic-2.0
import type { ProviderResume } from '#ui/accounts'

const pending = shallowRef<ProviderResume>()
export function saveTokenResume(resume: ProviderResume) {
  pending.value = undefined
  const { business, right, expiry, name } = resume.input
  if (
    resume.operation !== 'create_api_key' ||
    !business ||
    !name?.trim() ||
    !tokenRights.some((r) => r === right) ||
    !/^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/.test(business) ||
    (expiry !== '' &&
      (!expiry || !Number.isFinite(Date.parse(expiry)) || new Date(expiry).toISOString() !== expiry))
  )
    return
  pending.value = resume
  return business
}

export function takeTokenResume(business: string) {
  const resume = pending.value
  pending.value = undefined
  if (resume?.input.business === business) return resume
}
