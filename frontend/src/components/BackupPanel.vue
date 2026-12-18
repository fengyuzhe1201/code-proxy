<script setup>
import { computed, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api.js'
import { ask, notify } from '../feedback.js'
import { downloadJSON } from '../clientConfig.js'
import { sections, parseBackup } from '../backup.js'
import { fmtNum } from '../i18n/format.js'
import { serverMessage } from '../i18n/messages.js'

const { t } = useI18n()
const emit = defineEmits(['restored'])
const input = ref(), backup = shallowRef(null), result = ref(null)
const filename = ref(''), mode = ref('merge'), includeLogs = ref(false)
const busy = ref(''), error = ref('')
const replace = computed(() => mode.value === 'replace')

async function download() {
  busy.value = 'export'
  error.value = ''
  try {
    const data = await api.exportData(includeLogs.value)
    downloadJSON('code-proxy-backup-' + new Date().toISOString().slice(0,10) + '.json', JSON.stringify(data, null, 2))
  } catch (e) { error.value = serverMessage(e.message) || t('exportFailed') }
  finally { busy.value = '' }
}

function clear() {
  backup.value = null
  mode.value = 'merge'
  filename.value = error.value = ''
}
async function preview(event) {
  const file = event.target.files[0]
  if (!file) return
  event.target.value = ''
  clear()
  result.value = null
  busy.value = 'reading'
  try {
    backup.value = parseBackup(await file.text())
    filename.value = file.name
  } catch { error.value = t('invalidBackup') }
  finally { busy.value = '' }
}
async function restore() {
  if (!backup.value || busy.value) return
  if (replace.value && !await ask(t('replaceWarn'), 'replaceData')) return
  busy.value = 'import'
  error.value = ''
  try {
    result.value = await api.importData(backup.value, mode.value)
    clear()
    notify(t('importComplete'))
    emit('restored')
  } catch { error.value = t('importFailed') }
  finally { busy.value = '' }
}
</script>

<template>
  <fieldset :disabled="!!busy" class="dashboard-card p-4 sm:p-5 min-w-0 space-y-4">
    <h3 class="font-semibold">{{ t('backupRestore') }}</h3>
    <p class="muted">{{ t('exportAllDataAccountsAPIKeys') }}</p>
    <p class="text-[var(--warning)]">{{ t('backupSecret') }}</p>
    <div class="flex flex-wrap gap-3 items-center">
      <button class="btn" @click="download">{{ t(busy === 'export' ? 'exporting' : 'exportData') }}</button>
      <label class="muted flex items-center gap-2"><input type="checkbox" v-model="includeLogs" />{{ t('includeLogs') }}</label>
    </div>
    <div class="pt-4 border-t border-[var(--line)] space-y-3">
      <input ref="input" type="file" accept=".json,application/json" hidden @change="preview" />
      <button class="btn" @click="input.click()">{{ t(busy === 'reading' ? 'loading' : 'importFromFile') }}</button>
      <p class="break-all" v-if="filename">{{ filename }}</p>
      <div v-if="backup || result" class="bg-[var(--inset)] p-3 space-y-2 rounded-lg text-xs" aria-live="polite">
        <strong>{{ t(backup ? 'backupPreview' : 'importComplete') }}</strong>
        <div v-for="(label, field) in sections" :key="field" class="flex flex-wrap justify-between gap-2">
          <span>{{ t(label) }}</span>
          <span v-if="backup">{{ fmtNum(field === 'settings' ? Object.keys(backup.settings).length : backup[field]?.length) }}</span>
          <span v-else>{{ fmtNum(result[field + '_imported']) }} {{ t('imported') }} {{ fmtNum(result[field + '_skipped']) }} {{ t('skipped') }}</span>
        </div>
      </div>
      <template v-if="backup">
        <label v-for="option in ['merge','replace']" :key="option" class="flex items-center gap-2">
          <input type="radio" v-model="mode" :value="option" />{{ t(option === 'merge' ? 'mergeSkipExisting' : 'replaceWipeImport') }}
        </label>
        <p v-if="replace" class="text-[var(--danger)]">{{ t('replaceScope') }}</p>
        <div class="flex gap-2 flex-wrap">
          <button class="btn" :class="replace ? 'danger' : 'primary'" @click="restore">{{ t(busy === 'import' ? 'importing' : 'import') }}</button>
          <button class="btn" @click="clear">{{ t('cancel') }}</button>
        </div>
      </template>
      <p v-if="error" role="alert" class="text-[var(--danger)]">{{ error }}</p>
    </div>
  </fieldset>
</template>
