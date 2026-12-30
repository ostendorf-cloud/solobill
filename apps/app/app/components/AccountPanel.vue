<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Download } from '@lucide/vue'
import type { ProviderReturn } from '#ui/accounts'

// The shared account controls on one page: the ways to sign in, the account of the person, or what
// is left to do after the provider.
const props = defineProps<{ mode: AccountMode; handoff?: ProviderReturn }>()
const { t, locale } = useI18n()
const {
  labels,
  state,
  signIn,
  signInWithoutName,
  fallback,
  security,
  deleting,
  codes,
  choose,
  submit,
  blocked,
  businesses,
  confirmed,
  needsEmail,
  ready,
  impact,
  refreshImpact,
  sendMail,
} = useAccountPanel(props.mode, props.handoff)
const download = useAccountDownload()
const { busy, failure, run } = useAction()
const account = computed(() => state.snapshot?.account)
const methods = computed(() => state.snapshot?.methods)

// The control that opened the dialog gets the focus back.
const trigger = shallowRef<HTMLElement>()
function rememberTrigger(event: MouseEvent) {
  if (event.target instanceof Element) trigger.value = event.target.closest('button') ?? undefined
}
// The recovery codes are shown once, so a click next to the dialog does not close it.
function keepCodes(event: Event) {
  if (codes.value && !state.selected) event.preventDefault()
}
const dialogOpen = computed(() =>
  Boolean(
    (state.selected &&
      !deleting.value &&
      state.selected.action !== 'logout' &&
      !(state.pending && state.selected.action === 'link_oidc' && !state.verified)) ||
    codes.value,
  ),
)
</script>

<template>
  <div v-if="mode === 'sign-in' || state.loginReturn" class="grid gap-4">
    <CustomSignIn primary :state="state" :labels="labels" :heading="t('signIn.title')" />
    <div
      v-if="mode === 'sign-in' && !state.pending && !account && !signIn.some((c) => c.action === 'provider')"
      class="mx-auto grid w-full max-w-sm gap-2"
    >
      <UiButton :disabled="fallback.busy.value" @click="signInWithoutName">{{ t('signIn.title') }}</UiButton>
      <ProblemAlert :error="fallback.failure.value" />
    </div>
  </div>
  <div v-else class="flex min-w-0 flex-col gap-8" @click.capture="rememberTrigger">
    <p role="status" class="empty:hidden">{{ dialogOpen ? '' : state.message }}</p>
    <UiButton v-if="!state.snapshot && !state.pending" class="self-start max-md:h-11" @click="state.reload">{{
      labels.retry
    }}</UiButton>

    <div
      v-if="mode === 'account' && account && methods"
      class="grid min-w-0 items-start gap-8 lg:grid-cols-2 2xl:grid-cols-3"
    >
      <section class="flex min-w-0 flex-col gap-4" aria-labelledby="profile">
        <h2 id="profile" class="font-semibold">{{ t('account.profile.title') }}</h2>
        <p class="text-sm text-muted-foreground">{{ t('account.profile.text') }}</p>
        <CustomProfileEditor
          v-if="labels.editor"
          :key="account.id"
          :account="account"
          :state="state"
          :labels="labels.editor"
          :cancel="labels.cancel"
        />
      </section>

      <section class="flex min-w-0 flex-col gap-4" aria-labelledby="security">
        <h2 id="security" class="font-semibold">{{ t('account.security.title') }}</h2>
        <ul v-if="methods.identities.items.length" class="divide-y rounded-lg border bg-card">
          <li
            v-for="identity in methods.identities.items"
            :key="`${identity.provider?.id}/${identity.subject}`"
            class="p-4"
          >
            <p class="font-medium">{{ identity.provider?.display_name ?? labels.unknownProvider }}</p>
            <p class="text-sm break-all text-muted-foreground">{{ identity.email }}</p>
          </li>
        </ul>
        <p v-if="methods.totp_enabled" class="text-sm">
          {{ t('account.state.remaining', { count: methods.recovery_codes_remaining }) }}
        </p>
        <p v-if="state.snapshot?.offered.passkey && !state.snapshot.passkeys.length" class="text-sm">
          {{ labels.emptyPasskeys }}
        </p>
        <CustomAccountActions
          :commands="security"
          :labels="labels"
          :pending="state.pending"
          @choose="choose"
        />
      </section>

      <section class="flex min-w-0 flex-col gap-3" aria-labelledby="download">
        <h2 id="download" class="font-semibold">{{ t('account.download.title') }}</h2>
        <p class="text-sm">{{ t('account.download.text') }}</p>
        <ProblemAlert :error="failure" />
        <UiButton variant="outline" class="self-start max-md:h-11" :disabled="busy" @click="run(download)">
          <Download aria-hidden="true" />
          {{ t('account.download.button') }}
        </UiButton>
      </section>
    </div>

    <template v-if="account && (mode === 'account' || deleting)">
      <ProblemAlert :error="impact.failure.value" />
      <UiButton v-if="impact.failure.value" @click="refreshImpact">{{ labels.retry }}</UiButton>
      <CustomAccountDeletion
        v-if="ready"
        :state="state"
        :labels="labels"
        :locale="locale"
        :blocked="blocked"
        :consequences="t('account.deletion.consequences')"
      >
        <template #export>
          <AccountDeletionBusinesses v-model="confirmed" :businesses="businesses" />
          <UiButton variant="outline" :disabled="busy" @click="run(download)">{{
            t('account.download.button')
          }}</UiButton>
          <ProblemAlert :error="failure" />
        </template>
      </CustomAccountDeletion>
      <UiButton
        v-if="ready && needsEmail && blocked === t('account.deletion.email')"
        :disabled="busy"
        @click="run(sendMail)"
        >{{ labels.sendMail }}</UiButton
      >
    </template>

    <UiButton
      v-if="
        state.returning && (!deleting || blocked || impact.failure.value) && !dialogOpen && !state.pending
      "
      class="self-start max-md:h-11"
      @click="state.dismiss"
      >{{ labels.dismiss }}</UiButton
    >

    <UiDialog :open="dialogOpen" @update:open="!$event && state.dismiss()">
      <CustomDialogContent
        class="max-h-[90dvh] overflow-y-auto"
        :close-label="labels.dismiss"
        @close-auto-focus.prevent="trigger?.focus()"
        @interact-outside="keepCodes"
      >
        <TotpSetup v-if="state.selected && state.result.setup" :uri="state.result.setup" />
        <CustomAccountForm
          v-if="state.selected"
          :key="state.selected.action"
          :command="state.selected"
          :state="state"
          :labels="labels"
          @submit="submit"
        />
        <template v-else-if="codes">
          <UiDialogTitle class="pe-8">{{ t('account.fields.recovery') }}</UiDialogTitle>
          <UiDialogDescription>{{ labels.codes }}</UiDialogDescription>
          <p class="font-mono break-all whitespace-pre-wrap">{{ codes }}</p>
          <RecoveryCodes :codes="codes" />
          <UiDialogClose as-child>
            <UiButton variant="outline" class="max-md:h-11">{{ labels.dismiss }}</UiButton>
          </UiDialogClose>
        </template>
      </CustomDialogContent>
    </UiDialog>
  </div>
</template>
