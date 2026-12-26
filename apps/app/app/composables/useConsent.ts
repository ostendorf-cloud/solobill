// SPDX-License-Identifier: Elastic-2.0

/** Starts the consent of a connection and leaves for the page of the bank. */
export function useConsent(businessId: string) {
  const { locale } = useI18n()
  const { authorizeBankConnection } = useMutations()
  const { busy, failure, run } = useAction()

  async function start(connectionId: string) {
    await run(async () => {
      const url = await authorizeBankConnection(
        businessId,
        connectionId,
        locale.value === 'de-DE' ? 'de-DE' : 'en-US',
      )
      const target = bankAddress(url)
      if (!target) throw new Error('The API named no address of a bank')
      window.location.assign(target)
    })
  }

  return { busy, failure, start }
}
