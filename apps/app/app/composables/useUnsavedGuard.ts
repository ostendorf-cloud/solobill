// SPDX-License-Identifier: Elastic-2.0

import type { RouteLocationNormalized } from 'vue-router'

/**
 * Asks before unsaved input is lost: with a dialog of the app for a navigation inside it, and with
 * the warning of the browser for a reload or a closed tab.
 */
export function useUnsavedGuard(dirty: Ref<boolean>, options: { allowSamePath?: boolean } = {}) {
  const router = useRouter()
  const open = ref(false)
  let target: string | null = null
  let allowed = false

  function guard(to: RouteLocationNormalized) {
    if (options.allowSamePath && to.path === router.currentRoute.value.path) return true
    // An ended session leads to the sign-in page. Nothing can be saved then.
    if (allowed || !dirty.value || to.path.endsWith('/sign-in')) return true
    target = to.fullPath
    open.value = true
    return false
  }
  onBeforeRouteLeave(guard)
  onBeforeRouteUpdate(guard)

  function beforeUnload(event: BeforeUnloadEvent) {
    if (dirty.value) event.preventDefault()
  }
  onMounted(() => window.addEventListener('beforeunload', beforeUnload))
  onUnmounted(() => window.removeEventListener('beforeunload', beforeUnload))

  async function leave() {
    if (!target) return
    allowed = true
    await router.push(target)
    allowed = false
  }

  return { open, leave }
}
