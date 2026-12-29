// SPDX-License-Identifier: Elastic-2.0

/** Downloads what the account holds about the signed-in person. */
export function useAccountDownload() {
  const { $api } = useNuxtApp()
  return async function download() {
    const { data } = await $api.GET('/v1/accounts/current/export', { parseAs: 'blob' })
    saveFile(data as unknown as Blob, 'solobill-account.zip')
  }
}
