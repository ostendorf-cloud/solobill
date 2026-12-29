<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { UserPlus } from '@lucide/vue'
import { roles, type Business, type Invitation, type Member, type Role } from '@solobill/api-client'

const props = defineProps<{ business: Business }>()
const { t } = useI18n()
const localePath = useLocalePath()
const notify = useNotify()
const session = useSessionStore()
const businessId = props.business.id!
const manages = computed(() => canManage(props.business.role))

const members = useMembersQuery(businessId)
const invitations = useInvitationsQuery(businessId)
const memberItems = computed(() => members.data.value ?? [])
const invitationItems = computed(() => invitations.data.value ?? [])
const memberStatus = useViewState(members, () => memberItems.value.length)
const invitationStatus = useViewState(invitations, () => invitationItems.value.length)

const { changeRole, removeMember, invite, revokeInvitation } = useMutations()
const { busy, failure, run } = useAction()
const roleOptions = computed(() => roles.map((value) => ({ value, label: t(`role.${value}`) })))

// A change of the own role can take away the right to change it back, so the app asks first.
const ownChange = shallowRef<{ member: Member; role: Role } | null>(null)
// Bumped to draw the selects again with the stored roles.
const revision = ref(0)
async function applyRole(member: Member, role: Role) {
  if (await run(() => changeRole(businessId, member.user_id, role))) notify.success(t('members.roleSaved'))
  revision.value++
}
function chooseRole(member: Member, role: string) {
  if (role === member.role) return
  if (member.user_id === session.me?.id) ownChange.value = { member, role: role as Role }
  else void applyRole(member, role as Role)
}
const ownOpen = computed({
  get: () => ownChange.value !== null,
  set: (value) => {
    if (value) return
    ownChange.value = null
    revision.value++
  },
})
function confirmOwn() {
  const change = ownChange.value
  if (change) void applyRole(change.member, change.role)
}

const removing = shallowRef<Member | null>(null)
const removeOpen = computed({
  get: () => removing.value !== null,
  set: (value) => {
    if (!value) removing.value = null
  },
})
async function remove() {
  const member = removing.value
  if (!member) return
  if (!(await run(() => removeMember(businessId, member.user_id)))) return
  notify.success(t('members.removed'))
  if (member.user_id === session.me?.id) await navigateTo(localePath('/'))
  else await members.refetch()
}

const revoking = shallowRef<Invitation | null>(null)
const revokeOpen = computed({
  get: () => revoking.value !== null,
  set: (value) => {
    if (!value) revoking.value = null
  },
})
async function revoke() {
  const invitation = revoking.value
  if (!invitation) return
  if (await run(() => revokeInvitation(businessId, invitation.id))) notify.success(t('members.revoked'))
}

const inviting = ref(false)
const email = ref('')
const role = ref<string>('member')
const emailError = ref<string>()
const form = useAction()
function startInvite() {
  email.value = ''
  role.value = 'member'
  emailError.value = undefined
  form.failure.value = null
  inviting.value = true
}
async function submitInvite() {
  emailError.value = /^[^\s@]+@[^\s@]+$/.test(email.value.trim()) ? undefined : messageKey('form.email')
  if (emailError.value) return
  if (await form.run(() => invite(businessId, email.value.trim(), role.value as Role))) {
    inviting.value = false
    notify.success(t('members.invited'))
  }
}
</script>

<template>
  <div class="flex flex-col gap-8">
    <ProblemAlert :error="failure" />
    <CustomSettingsCard :title="t('members.title')"
      ><div class="flex flex-col gap-3">
        <SectionState
          :status="memberStatus"
          :error="members.error.value"
          :empty-title="t('members.empty.title')"
          :empty-text="t('members.empty.text')"
          @retry="members.refetch()"
        >
          <ul class="divide-y rounded-lg border bg-card">
            <li
              v-for="member in memberItems"
              :key="member.user_id"
              class="flex flex-wrap items-end justify-between gap-3 p-4"
            >
              <div class="min-w-0">
                <p class="font-medium break-words">{{ member.name || member.email }}</p>
                <p class="text-sm break-all text-muted-foreground">{{ member.email }}</p>
                <p v-if="!manages" class="text-sm">{{ t(`role.${member.role}`) }}</p>
              </div>
              <div v-if="manages" class="flex flex-wrap items-center gap-3">
                <UiNativeSelect
                  :key="revision"
                  class="max-md:h-11"
                  :model-value="member.role"
                  :disabled="busy"
                  :aria-label="t('members.roleOf', { name: member.name || member.email })"
                  @update:model-value="chooseRole(member, String($event))"
                >
                  <UiNativeSelectOption
                    v-for="option in roleOptions"
                    :key="option.value"
                    :value="option.value"
                  >
                    {{ option.label }}
                  </UiNativeSelectOption>
                </UiNativeSelect>
                <UiButton variant="outline" class="max-md:h-11" :disabled="busy" @click="removing = member">
                  {{ t('members.remove') }} <span class="sr-only">{{ member.email }}</span>
                </UiButton>
              </div>
            </li>
          </ul>
        </SectionState>
      </div></CustomSettingsCard
    >

    <CustomSettingsCard :title="t('members.invitations')" :description="t('members.noMail')"
      ><div class="flex flex-col gap-3">
        <div class="flex flex-wrap items-end justify-between gap-3">
          <UiButton v-if="manages" class="max-md:h-11" @click="startInvite">
            <UserPlus aria-hidden="true" />
            {{ t('members.invite') }}
          </UiButton>
        </div>
        <SectionState
          :status="invitationStatus"
          :error="invitations.error.value"
          :empty-title="t('members.noInvitations.title')"
          :empty-text="manages ? t('members.noInvitations.text') : t('states.ownerOnly')"
          @retry="invitations.refetch()"
        >
          <ul class="divide-y rounded-lg border bg-card">
            <li
              v-for="invitation in invitationItems"
              :key="invitation.id"
              class="flex flex-wrap items-center justify-between gap-3 p-4"
            >
              <div class="min-w-0">
                <p class="font-medium break-all">{{ invitation.email }}</p>
                <p class="text-sm text-muted-foreground">{{ t(`role.${invitation.role}`) }}</p>
              </div>
              <UiButton
                v-if="manages"
                variant="outline"
                class="max-md:h-11"
                :disabled="busy"
                @click="revoking = invitation"
              >
                {{ t('members.revoke') }} <span class="sr-only">{{ invitation.email }}</span>
              </UiButton>
            </li>
          </ul>
        </SectionState>
      </div></CustomSettingsCard
    >

    <FormDialog
      v-model:open="inviting"
      :title="t('members.invite')"
      :description="t('members.noMail')"
      :submit-label="t('members.invite')"
      :failure="form.failure.value"
      :busy="form.busy.value"
      @submit="submitInvite"
    >
      <TextField
        v-model="email"
        type="email"
        inputmode="email"
        :label="t('fields.email')"
        :hint="t('members.emailHint')"
        :error="emailError"
        :maxlength="254"
        required
      />
      <SelectField
        v-model="role"
        :label="t('members.role')"
        :hint="t('members.roleHint')"
        :options="roleOptions"
      />
    </FormDialog>
    <ConfirmDialog
      v-model:open="ownOpen"
      :title="t('members.ownRole.title')"
      :description="t('members.ownRole.text')"
      :confirm-label="t('members.ownRole.confirm')"
      @confirm="confirmOwn"
    />
    <ConfirmDialog
      v-model:open="removeOpen"
      :title="t('members.removeTitle', { email: removing?.email ?? '' })"
      :description="t('members.removeText')"
      :confirm-label="t('members.remove')"
      @confirm="remove"
    />
    <ConfirmDialog
      v-model:open="revokeOpen"
      :title="t('members.revokeTitle', { email: revoking?.email ?? '' })"
      :description="t('members.revokeText')"
      :confirm-label="t('members.revoke')"
      @confirm="revoke"
    />
  </div>
</template>
