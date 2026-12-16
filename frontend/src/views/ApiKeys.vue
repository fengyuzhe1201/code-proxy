<script setup>
import { ref, onMounted } from 'vue'
import { api } from '../api.js'
import KeyMode from '../components/KeyMode.vue'
import PageHeader from '../components/PageHeader.vue'
import { useI18n } from 'vue-i18n'

const { t, locale } = useI18n()

const props = defineProps({ theme: String })

const keys = ref([])
const newKeyName = ref('')
const defaults = () => ({ mode: 'stateless', idle_minutes: 30 })
const newSettings = ref(defaults())
const editing = ref(null)
const draft = ref(defaults())
const busy = ref(false)
const notice = ref('')
const error = ref('')
const loading = ref(true)
const copiedId = ref(null)
const requireApiKey = ref(true)
const loadingSettings = ref(true)

async function load() {
  keys.value = await api.listKeys()
  loading.value = false
}

async function loadSettings() {
  try {
    const s = await api.getSettings()
    requireApiKey.value = s.require_api_key !== false
  } catch {}
  loadingSettings.value = false
}

async function toggleRequireKey() {
  requireApiKey.value = !requireApiKey.value
  try {
    await api.updateSettings({ require_api_key: requireApiKey.value ? 'true' : 'false' })
  } catch {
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
  notice.value = error.value = ''
  try {
    await action()
    await load()
    notice.value = message
  } catch (e) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}

function edit(key) {
  editing.value = key.id
  draft.value = { mode: key.mode, idle_minutes: key.idle_minutes }
  notice.value = error.value = ''
}

function save(key) {
  if (key.mode === 'session' && draft.value.mode === 'stateless' && !confirm(t('confirmReset', { name: key.name }))) return
  return apply(async () => {
    await api.updateKey(key.id, draft.value)
    editing.value = null
  }, t('modeSaved'))
}

function reset(key) {
  if (confirm(t('confirmReset', { name: key.name }))) {
    return apply(() => api.resetSession(key.id), t('resetDone', { name: key.name }))
  }
}

async function toggleKey(key) {
  await apply(() => api.toggleKey(key.id, !key.is_active))
}

async function deleteKey(key) {
  if (!confirm(t('deleteKeyName', { name: key.name }))) return
  await apply(() => api.deleteKey(key.id))
}

function copyKey(key) {
  navigator.clipboard.writeText(key.key)
  copiedId.value = key.id
  setTimeout(() => { copiedId.value = null }, 2000)
}

onMounted(() => {
  load()
  loadSettings()
})
</script>

<template>
  <div>
    <PageHeader :title="t('apiKeys')" :description="t('manageAccessKeysForTheV1')" />

    <!-- Require API Key toggle -->
    <div v-if="!loadingSettings" class="dashboard-card p-4 mb-6 flex items-center justify-between">
      <div>
        <p class="text-sm font-medium" :class="props.theme === 'light' ? 'text-gray-900' : 'text-white'">{{ t('requireAPIKey') }}</p>
        <p class="text-xs mt-0.5" :class="props.theme === 'light' ? 'text-gray-400' : 'text-gray-500'">
          {{ t('whenDisabledV1EndpointsAcceptRequests') }}
        </p>
      </div>
      <button @click="toggleRequireKey"
              class="relative inline-flex h-6 w-11 items-center rounded-full transition-colors"
              :class="requireApiKey ? 'bg-blue-600' : props.theme === 'light' ? 'bg-gray-300' : 'bg-gray-600'">
        <span class="inline-block h-4 w-4 transform rounded-full bg-white transition-transform"
              :class="requireApiKey ? 'translate-x-6' : 'translate-x-1'" />
      </button>
    </div>

    <!-- Create Key -->
    <div class="dashboard-card p-5 mb-6">
      <h3 class="text-sm font-semibold mb-3 uppercase tracking-wider"
          :class="props.theme === 'light' ? 'text-gray-700' : 'text-white'">{{ t('createNewKey') }}</h3>
      <form class="flex flex-wrap items-end gap-3" @submit.prevent="createKey">
        <input v-model="newKeyName" :placeholder="t('keyNameEGCursorProduction')"
               class="flex-1 min-w-40 h-10 border rounded-lg px-4 py-2 text-sm focus:outline-none focus:border-blue-500"
               :class="props.theme === 'light'
                 ? 'bg-gray-50 border-gray-200 text-gray-900'
                 : 'bg-zinc-950 border-zinc-800 text-white'"
               required />
        <KeyMode v-model="newSettings" />
        <button type="submit" :disabled="busy || !newKeyName.trim()"
                class="bg-blue-600 hover:bg-blue-700 text-white px-5 py-2 rounded-lg text-sm font-medium transition-colors">
          {{ t('create') }}
        </button>
      </form>
      <p class="mt-3 text-xs leading-5 opacity-75">{{ t('keyModeHint') }}</p>
    </div>
    <p v-if="error" role="alert" class="mb-3 text-sm text-red-500">{{ error }}</p>
    <p v-if="notice" role="status" class="mb-3 text-sm text-emerald-600">{{ notice }}</p>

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
            <span class="text-sm font-medium" :class="props.theme === 'light' ? 'text-gray-900' : 'text-white'">{{ key.name }}</span>
            <span :class="key.is_active
                    ? (props.theme === 'light' ? 'bg-green-100 text-green-700' : 'bg-green-400/10 text-green-400')
                    : (props.theme === 'light' ? 'bg-gray-100 text-gray-500' : 'bg-gray-500/10 text-gray-500')"
                  class="text-xs px-2 py-0.5 rounded-full font-medium">
              {{ key.is_active ? t('active') : t('paused') }}
            </span>
          </div>
          <div class="flex items-center gap-2">
            <span class="text-xs" :class="props.theme === 'light' ? 'text-gray-400' : 'text-gray-500'">
              {{ new Date(key.created_at).toLocaleDateString(locale) }}
            </span>
            <button @click="toggleKey(key)"
                    class="text-xs px-2 py-1 rounded transition-colors"
                    :class="props.theme === 'light'
                      ? 'text-gray-400 hover:text-gray-700 hover:bg-gray-100'
                      : 'text-gray-400 hover:text-white hover:bg-zinc-900'">
              {{ key.is_active ? t('pause') : t('activate') }}
            </button>
            <button @click="deleteKey(key)"
                    class="text-xs px-2 py-1 rounded transition-colors"
                    :class="props.theme === 'light'
                      ? 'text-gray-400 hover:text-red-500 hover:bg-gray-100'
                      : 'text-gray-400 hover:text-red-400 hover:bg-zinc-900'">
              {{ t('delete') }}
            </button>
          </div>
        </div>
        <div v-if="key.key" class="flex items-center gap-2">
          <code class="flex-1 px-3 py-1.5 rounded text-xs font-mono truncate select-all"
                :class="props.theme === 'light' ? 'bg-gray-50 text-gray-600' : 'bg-zinc-950 text-gray-400'">{{ key.key }}</code>
          <button @click="copyKey(key)"
                  class="px-3 py-1.5 rounded text-xs transition-colors shrink-0"
                  :class="props.theme === 'light'
                    ? 'bg-gray-100 hover:bg-gray-200 text-gray-700'
                    : 'bg-zinc-900 hover:bg-zinc-800 text-white'">
            {{ copiedId === key.id ? t('copiedLabel') : t('copy') }}
          </button>
        </div>
        <form v-if="editing === key.id" class="mt-4 flex items-end gap-3 flex-wrap" @submit.prevent="save(key)">
          <KeyMode v-model="draft" />
          <button type="submit" :disabled="busy" class="bg-blue-600 text-white text-sm rounded-lg px-4 h-10">{{ t('save') }}</button>
          <button type="button" :disabled="busy" class="text-sm h-10 px-2" @click="editing = null">{{ t('cancel') }}</button>
        </form>
        <div v-else class="mt-3 flex items-center flex-wrap gap-3 text-xs">
          <span>{{ t('codexMode') }} · {{ key.mode === 'session' ? 'Session' : 'Stateless' }}</span>
          <span v-if="key.mode === 'session'" class="opacity-75">{{ t('idleSummary', { count: key.idle_minutes }) }}</span>
          <button :disabled="busy" @click="edit(key)" class="text-blue-500 hover:underline">{{ t('editMode') }}</button>
          <button v-if="key.mode === 'session'" :disabled="busy" @click="reset(key)" class="text-red-500 hover:underline">{{ t('resetSession') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>
