<script setup>
import { ask, notify } from '../feedback.js'
import { ref, onMounted } from 'vue'
import { api } from '../api.js'
import KeySecret from '../components/KeySecret.vue'
import KeyMode from '../components/KeyMode.vue'
import PageHeader from '../components/PageHeader.vue'
import { useI18n } from 'vue-i18n'

const { t, locale } = useI18n()

const props = defineProps({ theme: String })

const keys = ref([])
const more = ref(null)
const newKeyName = ref('')
const defaults = () => ({ mode: 'stateless', idle_minutes: 30 })
const newSettings = ref(defaults())
const editing = ref(null)
const draft = ref(defaults())
const busy = ref(false)
const error = ref('')
const loading = ref(true)
const requireApiKey = ref(true)
const loadingSettings = ref(true)

async function load() {
  try { keys.value = await api.keySummaries() }
  catch (e) { error.value = e.message }
  finally { loading.value = false }
}

async function loadSettings() {
  try {
    const s = await api.getSettings()
    requireApiKey.value = s.require_api_key !== false
  } catch {}
  loadingSettings.value = false
}

async function toggleRequireKey() {
  if (requireApiKey.value && !await ask(t('disableKeyWarn'), 'disableVerification')) return
  requireApiKey.value = !requireApiKey.value
  try {
    await api.updateSettings({ require_api_key: requireApiKey.value ? 'true' : 'false' })
  } catch {
    notify(t('settingsFailed'), true)
    requireApiKey.value = !requireApiKey.value
  }
}

async function createKey() {
  if (!newKeyName.value.trim()) return
  await apply(async () => {
    await api.createKey(newKeyName.value.trim(), newSettings.value)
    newKeyName.value = ''
    newSettings.value = defaults()
  })
}

async function apply(action, message = '') {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    await action()
    await load()
    if (message) notify(message)
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

function edit(key) {
  editing.value = key.id
  draft.value = { mode: key.mode, idle_minutes: key.idle_minutes }
  error.value = ''
}

async function save(key) {
  if (key.mode === 'session' && draft.value.mode === 'stateless' && !await ask(t('confirmReset', { name: key.name }), 'resetSession')) return
  return apply(async () => {
    await api.updateKey(key.id, draft.value)
    editing.value = null
  }, t('modeSaved'))
}

async function reset(key) {
  if (await ask(t('confirmReset', { name: key.name }), 'resetSession')) {
    return apply(() => api.resetSession(key.id), t('resetDone', { name: key.name }))
  }
}

async function toggleKey(key) {
  await apply(() => api.toggleKey(key.id, !key.is_active))
}

async function deleteKey(key) {
  if (!await ask(t('deleteKeyName', { name: key.name }))) return
  await apply(() => api.deleteKey(key.id))
}

onMounted(() => {
  load()
  loadSettings()
})
</script>

<template>
  <div class="text-[var(--cp-text)]">
    <PageHeader :title="t('apiKeys')" :description="t('manageAccessKeysForTheV1')" />

    <!-- Require API Key toggle -->
    <div v-if="!loadingSettings" class="dashboard-card p-4 mb-6 flex gap-3 items-center justify-between">
      <div>
        <p class="text-sm font-medium text-[var(--cp-text)]">{{ t('requireAPIKey') }}</p>
        <p class="text-xs mt-0.5 text-[var(--muted)]">
          {{ t('whenDisabledV1EndpointsAcceptRequests') }}
        </p>
      </div>
      <button @click="toggleRequireKey"
              role="switch" :aria-checked="requireApiKey" :aria-label="t('requireAPIKey')" class="shrink-0 relative inline-flex h-6 w-11 items-center rounded-full transition-colors"
              :class="requireApiKey ? 'bg-blue-600' : props.theme === 'light' ? 'bg-gray-300' : 'bg-gray-600'">
        <span class="inline-block h-4 w-4 transform rounded-full bg-white transition-transform"
              :class="requireApiKey ? 'translate-x-6' : 'translate-x-1'" />
      </button>
    </div>

    <!-- Create Key -->
    <div class="dashboard-card p-5 mb-6">
      <h3 class="text-sm font-semibold mb-3 uppercase tracking-wider text-[var(--cp-text)]">{{ t('createNewKey') }}</h3>
      <form class="flex flex-wrap items-end gap-3" @submit.prevent="createKey">
        <input v-model="newKeyName" :placeholder="t('keyNameEGCursorProduction')"
               class="field flex-1 min-w-40"
               required />
        <KeyMode v-model="newSettings" />
        <button type="submit" :disabled="busy || !newKeyName.trim()"
                class="btn primary">
          {{ t('create') }}
        </button>
      </form>
    </div>
    <p v-if="error" role="alert" class="mb-3 text-sm text-red-500">{{ error }}</p>

    <!-- Keys List -->
    <div class="space-y-3">
      <div v-if="loading" class="text-gray-500 text-center py-8">{{ t('loading') }}</div>
      <div v-else-if="keys.length === 0"
           class="text-center py-8 border rounded-xl"
           :class="props.theme === 'light' ? 'text-gray-400 bg-white border-gray-200' : 'text-gray-500 bg-gray-900 border-zinc-800/50'">
        {{ t('noKeysCreated') }}
      </div>

      <div v-for="key in keys" :key="key.id"
           class="dashboard-card p-4">
        <div class="flex flex-wrap gap-2 items-center justify-between mb-2">
          <div class="flex items-center gap-2">
            <span class="text-sm font-medium text-[var(--cp-text)]">{{ key.name }}</span>
            <span :class="key.is_active
                    ? (props.theme === 'light' ? 'bg-green-100 text-green-700' : 'bg-green-400/10 text-green-400')
                    : (props.theme === 'light' ? 'bg-gray-100 text-gray-500' : 'bg-gray-500/10 text-gray-500')"
                  class="text-xs px-2 py-0.5 rounded-full font-medium">
              {{ key.is_active ? t('active') : t('paused') }}
            </span>
          </div>
          <div class="flex items-center gap-2">
            <span class="text-xs text-[var(--muted)]">
              {{ new Date(key.created_at).toLocaleDateString(locale) }}
            </span>
            <button @click="toggleKey(key)"
                    class="text-xs px-2 py-1 rounded transition-colors"
                    :class="props.theme === 'light'
                      ? 'text-gray-400 hover:text-gray-700 hover:bg-gray-100'
                      : 'text-gray-400 hover:text-white hover:bg-zinc-900'">
              {{ key.is_active ? t('pause') : t('activate') }}
            </button>
            <button class="btn" :aria-expanded="more === key.id" :aria-label="t('keyActions')" @click="more = more === key.id ? null : key.id">•••</button>
          </div>
        </div>
        <div v-if="more === key.id" class="flex justify-end gap-4 mb-3 text-sm">
          <router-link v-if="key.is_active" class="text-[var(--accent)]" :to="{path:'/', query:{key:key.id}}">{{ t('quickStart') }}</router-link>
          <button class="text-[var(--danger)]" @click="deleteKey(key)">{{ t('delete') }}</button>
        </div>
        <KeySecret v-if="key.is_active" :item="key" :key="key.id" />
        <div class="muted mt-3 flex flex-wrap gap-x-5 gap-y-1">
          <span>ID · {{ key.id.slice(-6) }}</span>
          <span>{{ t('requests') }} · {{ key.requests ?? '—' }}</span>
          <span>{{ t('lastUsed') }} · {{ key.last_used ? new Date(key.last_used).toLocaleString(locale) : '—' }}</span>
        </div>
        <form v-if="editing === key.id" class="mt-4 flex items-end gap-3 flex-wrap" @submit.prevent="save(key)">
          <KeyMode v-model="draft" />
          <button type="submit" :disabled="busy" class="btn primary">{{ t('save') }}</button>
          <button type="button" :disabled="busy" class="text-sm h-10 px-2" @click="editing = null">{{ t('cancel') }}</button>
        </form>
        <div v-else class="mt-3 flex items-center flex-wrap gap-3 text-xs">
          <span>{{ t('codexMode') }} · {{ key.mode === 'session' ? t('modeSession') : t('modeStateless') }}</span>
          <span v-if="key.mode === 'session'" class="opacity-75">{{ t('idleSummary', { count: key.idle_minutes }) }}</span>
          <button :disabled="busy" @click="edit(key)" class="text-blue-500 hover:underline">{{ t('editMode') }}</button>
          <button v-if="key.mode === 'session'" :disabled="busy" @click="reset(key)" class="text-red-500 hover:underline">{{ t('resetSession') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>
