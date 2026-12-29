<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { encode } from 'uqr'

// What an authenticator app needs: the QR code, the key to type and a link for an app on this
// device. `uri` is the otpauth address of the server. The page draws the squares itself, so no
// markup is injected, and they stay black on white in every theme because a scanner needs that.
const props = defineProps<{ uri: string }>()
const { t } = useI18n()

const border = 2
const matrix = computed(() => encode(props.uri, { ecc: 'M', border: 0 }).data)
const side = computed(() => matrix.value.length + border * 2)
const path = computed(() =>
  matrix.value.flatMap((row, y) => row.map((dark, x) => (dark ? `M${x} ${y}h1v1h-1z` : ''))).join(''),
)
// The key in blocks of four, so it is easy to type.
const key = computed(
  () =>
    new URL(props.uri).searchParams
      .get('secret')
      ?.match(/.{1,4}/g)
      ?.join(' ') ?? '',
)
// The form below takes the focus, which scrolls a small dialog past the code.
const root = useTemplateRef('root')
onMounted(async () => {
  await nextTick()
  root.value?.scrollIntoView({ block: 'center' })
})
</script>

<template>
  <div ref="root" class="grid min-w-0 gap-3">
    <p class="pe-8">{{ t('account.totp.scan') }}</p>
    <svg
      role="img"
      :aria-label="t('account.totp.qrLabel')"
      :viewBox="`${-border} ${-border} ${side} ${side}`"
      class="size-48 max-w-full rounded-md border bg-white fill-black"
      shape-rendering="crispEdges"
    >
      <path :d="path" />
    </svg>
    <div>
      <p class="text-sm text-muted-foreground">{{ t('account.totp.key') }}</p>
      <p class="font-mono text-sm break-words">{{ key }}</p>
    </div>
    <a :href="uri" class="self-start underline">{{ t('account.totp.open') }}</a>
  </div>
</template>
