<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@solobill/api-client'

const props = defineProps<{ businesses: Schemas['DeletionBusiness'][] }>()
const confirmed = defineModel<string[]>()
const { t } = useI18n()
const remove = computed(() => props.businesses.filter((b) => b.effect === 'delete'))
const leave = computed(() => props.businesses.filter((b) => b.effect === 'leave'))
function tick(event: Event) {
  confirmed.value = (event.target as HTMLInputElement).checked ? remove.value.map((b) => b.id) : undefined
}
</script>

<template>
  <template v-for="group in ['delete', 'leave'] as const" :key="group">
    <section v-if="(group === 'delete' ? remove : leave).length" class="space-y-3">
      <h3 class="font-semibold">
        {{ group === 'delete' ? t('account.deletion.title') : t('account.deletion.leave') }}
      </h3>
      <p v-if="group === 'delete'">{{ t('account.deletion.warning') }}</p>
      <ul>
        <li v-for="b in group === 'delete' ? remove : leave" :key="b.id" class="break-words">
          {{ b.name }}
          <a :href="`/v1/businesses/${b.id}/export`" class="underline">{{ t('account.deletion.export') }}</a>
        </li>
      </ul>
      <label v-if="group === 'delete'" class="flex gap-2">
        <input type="checkbox" :checked="!!confirmed" @change="tick" />
        {{ t('account.deletion.confirm') }}
      </label>
    </section>
  </template>
</template>
