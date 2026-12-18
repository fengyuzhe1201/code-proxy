<script setup>
import { ref, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { ask, notify } from '../feedback.js'
import { serverMessage } from '../i18n/messages.js'
import { api, setDashboardToken } from '../api.js'
import PageHeader from '../components/PageHeader.vue'
import StatusPill from '../components/StatusPill.vue'
import BackupPanel from '../components/BackupPanel.vue'

const { t } = useI18n()
const protectedMode = ref(null), saving = ref(false), failed = ref(false)
const current = ref(''), password = ref(''), confirm = ref(''), error = ref('')

function clear() {
  current.value = password.value = confirm.value = error.value = ''
}
async function loadStatus() {
  clear()
  failed.value = false
  try {
    const status = await api.authStatus()
    if (typeof status.has_password !== 'boolean') throw Error()
    protectedMode.value = status.has_password
  } catch { protectedMode.value = null; failed.value = true }
}
async function save(remove = false) {
  if (saving.value) return
  error.value = ''
  if (remove) {
    if (!current.value) return error.value = t('enterYourCurrentPasswordToRemove')
    if (!await ask(t('removePasswordConfirm'), 'removePassword')) return
  } else {
    if (password.value.length < 4) return error.value = t('passwordMustBeAtLeast4')
    if (password.value !== confirm.value) return error.value = t('passwordsDoNotMatch')
  }
  saving.value = true
  try {
    if (remove) {
      await api.removePassword(current.value)
      setDashboardToken('')
    } else {
      const result = await api.setPassword(current.value, password.value)
      if (result.token) setDashboardToken(result.token)
    }
    notify(t(remove ? 'passwordRemovedDashboardIsNowOpen' : protectedMode.value ? 'passwordUpdated' : 'passwordSetSuccessfully'))
    protectedMode.value = !remove
    clear()
  } catch (e) {
    error.value = serverMessage(e.message) || t(remove ? 'failedToRemovePassword' : 'failedToSetPassword')
  } finally { saving.value = false }
}
onMounted(loadStatus)
</script>

<template>
  <div>
    <PageHeader :title="t('settings')" :description="t('dashboardSecurityAndPreferences')" />
    <div class="grid gap-5 xl:grid-cols-2 items-start text-sm">
      <section class="dashboard-card p-4 sm:p-5 space-y-4">
        <div class="flex gap-2 flex-wrap items-center justify-between">
          <h3 class="font-semibold">{{ t('dashboardPasswordLabel') }}</h3>
          <StatusPill v-if="protectedMode !== null" :tone="protectedMode ? 'active' : 'warning'">{{ t(protectedMode ? 'protectedStatus' : 'openStatus') }}</StatusPill>
        </div>
        <div v-if="failed" role="alert" class="space-y-3">
          <p>{{ t('authReadFailed') }}</p>
          <button class="btn" @click="loadStatus">{{ t('refresh') }}</button>
        </div>
        <p v-else-if="protectedMode === null" class="muted">{{ t('loading') }}</p>
        <form v-else @submit.prevent="save()" @input="error = ''">
          <fieldset class="space-y-4" :disabled="saving">
            <p class="muted">{{ t(protectedMode ? 'passwordProtectionIsEnabledYouCan' : 'noPasswordSetTheDashboardIs') }}</p>
            <label v-if="protectedMode">{{ t('currentPassword') }}
              <input v-model="current" required type="password" autocomplete="current-password" class="field" />
            </label>
            <label>{{ t(protectedMode ? 'newPassword' : 'password') }}
              <input v-model="password" required type="password" autocomplete="new-password" class="field" :placeholder="t('passwordMustBeAtLeast4')" />
            </label>
            <label>{{ t('confirmPassword') }}
              <input v-model="confirm" required type="password" autocomplete="new-password" class="field" />
            </label>
            <p v-if="error" role="alert" class="text-[var(--danger)]">{{ error }}</p>
            <div class="flex gap-2 flex-wrap">
              <button class="btn primary">{{ t(saving ? 'saving' : protectedMode ? 'updatePassword' : 'setPassword') }}</button>
              <button v-if="protectedMode" type="button" @click="save(true)" class="btn text-[var(--danger)]">{{ t('removePassword') }}</button>
            </div>
          </fieldset>
        </form>
      </section>
      <BackupPanel v-if="protectedMode !== null" @restored="loadStatus" />
    </div>
  </div>
</template>

<style scoped>
label{display:grid;gap:6px;color:var(--muted);font-size:13px}
input{width:100%;min-width:0;color:var(--cp-text)}
</style>
