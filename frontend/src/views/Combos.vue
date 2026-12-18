<script setup>
import { ask, copyText, notify } from '../feedback.js'
import ModelLink from '../components/ModelLink.vue'
import AppDialog from '../components/AppDialog.vue'
import { serverMessage } from '../i18n/messages.js'
import { ref, computed, onMounted } from 'vue'
import AppSelect from '../components/AppSelect.vue'
import { providerModels } from '../models.js'
import { api } from '../api.js'
import PageHeader from '../components/PageHeader.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = defineProps({ theme: String })

const combos = ref([])
const loading = ref(true)

// Form state
const showForm = ref(false)
const editingCombo = ref(null)
const formName = ref('')
const formModels = ref([])
const formNameError = ref('')
const saving = ref(false)

const groups = ref([])
const modelError = ref('')
const loadingModels = ref(false)

const VALID_NAME = /^[a-zA-Z0-9_-]+$/

async function load() {
  try {
    const data = await api.listCombos()
    combos.value = data.combos || []
  } catch (e) {
    console.error('Error loading combos:', e)
  } finally {
    loading.value = false
  }
}

async function loadModels() {
  loadingModels.value = true
  modelError.value = ''
  try {
    const statuses = await api.getProviderStatuses()
    groups.value = await providerModels((statuses || []).filter(p => p.available))
  } catch {
    modelError.value = t('couldNotLoadProviderModels')
  } finally {
    loadingModels.value = false
  }
}

const options = computed(() => {
  const choices = []
  for (const group of groups.value) {
    for (const id of group.ids) {
      choices.push({ value: id, label: id, group: group.label, keywords: group.names.get(id) })
    }
  }
  const used = new Set(formModels.value)
  return choices.filter(o => !used.has(o.value))
})

function openForm(combo = null) {
  editingCombo.value = combo
  formName.value = combo?.name || ''
  formModels.value = [...(combo?.models || [])]
  formNameError.value = ''
  showForm.value = true
  loadModels()
}

function closeForm() {
  showForm.value = false
  editingCombo.value = null
}

function validateName(v) {
  if (!v.trim()) { formNameError.value = t('nameIsRequired'); return false }
  if (!VALID_NAME.test(v)) { formNameError.value = t('onlyLettersNumbersAndAllowed'); return false }
  formNameError.value = ''
  return true
}

function onNameInput(e) {
  formName.value = e.target.value
  if (formName.value) validateName(formName.value)
  else formNameError.value = ''
}

async function saveCombo() {
  if (!formModels.value.length || !validateName(formName.value)) return
  saving.value = true
  try {
    if (editingCombo.value) {
      await api.updateCombo(editingCombo.value.id, { name: formName.value.trim(), models: formModels.value })
    } else {
      await api.createCombo({ name: formName.value.trim(), models: formModels.value })
    }
    closeForm()
    await load()
  } catch (e) {
    notify(serverMessage(e.message) || t('failedToSaveCombo'), true)
  } finally {
    saving.value = false
  }
}

async function deleteCombo(combo) {
  if (!await ask(t('deleteComboName', { name: combo.name }))) return
  try {
    await api.deleteCombo(combo.id)
    await load()
  } catch (e) {
    notify(serverMessage(e.message) || t('failedToDeleteCombo'), true)
  }
}


const dragging = ref(null)
function move(from, to) {
  const list = formModels.value
  if (from == null || from === to || to < 0 || to >= list.length) return
  list.splice(to, 0, list.splice(from, 1)[0])
}

onMounted(load)
</script>

<template>
  <div>
    <PageHeader :title="t('combos')" :description="t('modelCombosWithFallbackSupport')">
      <button v-if="combos.length" @click="openForm()"
              class="btn primary flex items-center gap-1.5">
        <svg class="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
          <path stroke-linecap="round" stroke-linejoin="round" d="M12 4v16m8-8H4" />
        </svg>
        {{ t('createCombo') }}
      </button>
    </PageHeader>

    <!-- Loading -->
    <div v-if="loading" class="text-center py-12 text-[var(--muted)]">
      {{ t('loading') }}
    </div>

    <!-- Empty State -->
    <div v-else-if="combos.length === 0"
         class="text-center py-16 dashboard-card">
      <div class="inline-flex items-center justify-center w-16 h-16 rounded-full mb-4"
           :class="props.theme === 'light' ? 'bg-blue-50' : 'bg-blue-500/10'">
        <svg class="w-8 h-8 text-blue-500" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="1.5">
          <path stroke-linecap="round" stroke-linejoin="round" d="M6.429 9.75L2.25 12l4.179 2.25m0-4.5l5.571 3 5.571-3m-11.142 0L2.25 7.5 12 2.25l9.75 5.25-4.179 2.25m0 0L12 12.75 6.429 9.75m11.142 0l4.179 2.25L12 17.25 2.25 12l4.179-2.25m11.142 0l4.179 2.25L12 22.5l-9.75-5.25 4.179-2.25" />
        </svg>
      </div>
      <p class="font-medium mb-1 text-[var(--cp-text)]">{{ t('noCombosYet') }}</p>
      <p class="text-sm mb-4 text-[var(--muted)]">
        {{ t('comboGuide') }}
        <code class="block my-4 text-[var(--accent)]">OpenAI Codex → Claude Code → Gemini CLI</code>
      </p>
      <button @click="openForm()"
              class="btn primary">
        {{ t('createCombo') }}
      </button>
    </div>

    <!-- Combos List -->
    <div v-else class="space-y-3">
      <div v-for="combo in combos" :key="combo.id"
           class="border rounded-xl p-4 transition-colors"
           :class="props.theme === 'light' ? 'bg-white border-gray-200 hover:border-gray-300' : 'bg-zinc-900 border-zinc-800/40 hover:border-zinc-700'">
        <div class="flex items-center justify-between">
          <div class="flex items-center gap-3 min-w-0 flex-1">
            <div class="min-w-0 grow">
              <div class="flex flex-wrap items-center gap-2 text-sm">
                <code>{{ combo.name }}</code>
                <button class="btn" @click="copyText(combo.name)">{{ t('copyComboName') }}</button>
                <ModelLink :model="combo.name" />
              </div>
              <p class="muted mt-2">{{ combo.models.join(' → ') }}</p>
            </div>
          </div>
          <!-- Actions -->
          <div class="flex items-center gap-1 transition-opacity shrink-0">
            <button @click="openForm(combo)"
                    class="p-1.5 rounded-lg transition-colors"
                    :class="props.theme === 'light' ? 'text-gray-400 hover:bg-gray-100 hover:text-gray-700' : 'text-gray-500 hover:bg-zinc-800 hover:text-gray-300'"
                    :title="t('edit')">
              <svg class="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
                <path stroke-linecap="round" stroke-linejoin="round" d="M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z" />
              </svg>
            </button>
            <button @click="deleteCombo(combo)"
                    class="p-1.5 rounded-lg transition-colors text-red-500 hover:bg-red-500/10"
                    :title="t('delete')">
              <svg class="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
                <path stroke-linecap="round" stroke-linejoin="round" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" />
              </svg>
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- Create/Edit Modal -->
    <AppDialog v-if="showForm" :title="editingCombo ? t('editCombo') : t('createCombo')" @close="closeForm">
      <!-- Name -->
      <div class="mb-4">
        <label class="block text-sm font-medium mb-1.5 text-[var(--muted)]">{{ t('comboName') }}</label>
        <input :value="formName" @input="onNameInput"
               placeholder="my-combo"
               class="field w-full" :class="{ 'border-red-500': formNameError }" />
        <p class="text-[11px] mt-1" :class="formNameError ? 'text-red-500' : 'text-[var(--muted)]'">
          {{ formNameError || t('onlyLettersNumbersAndAllowed') }}
        </p>
      </div>

      <!-- Models -->
      <div class="mb-5">
        <label class="block text-sm font-medium mb-1.5 text-[var(--muted)]">{{ t('models') }}</label>

        <p class="muted mb-3">{{ t('comboOrder') }}</p>
        <!-- Empty state -->
        <div v-if="formModels.length === 0"
             class="text-center py-4 border border-dashed rounded-lg"
             :class="props.theme === 'light' ? 'border-gray-200 bg-gray-50/50' : 'border-zinc-800 bg-zinc-950/30'">
          <svg class="w-6 h-6 mx-auto mb-1 text-[var(--muted)]" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="1.5">
            <path stroke-linecap="round" stroke-linejoin="round" d="M6.429 9.75L2.25 12l4.179 2.25m0-4.5l5.571 3 5.571-3m-11.142 0L2.25 7.5 12 2.25l9.75 5.25-4.179 2.25m0 0L12 12.75 6.429 9.75" />
          </svg>
          <p class="text-xs text-[var(--muted)]">{{ t('noModelsAddedYet') }}</p>
        </div>

        <!-- Model list -->
        <div v-else class="space-y-1 max-h-48 overflow-y-auto">
          <div v-for="(model, index) in formModels" :key="model" draggable="true"
               @dragstart="dragging = index" @dragend="dragging = null" @dragover.prevent @drop.prevent="move(dragging, index)"
               class="flex items-center gap-1 rounded-lg p-1.5 bg-[var(--inset)] cursor-grab text-xs">
            <span class="badge">{{ index + 1 }}</span>
            <code class="flex-1 min-w-0 break-all">{{ model }}</code>
            <button class="size-8" :aria-label="t('clUp')" :disabled="!index" @click="move(index, index-1)">↑</button>
            <button class="size-8" :aria-label="t('clDown')" :disabled="index === formModels.length-1" @click="move(index, index+1)">↓</button>
            <button class="size-8 text-[var(--danger)]" :aria-label="t('removeModel')" @click="formModels.splice(index, 1)">×</button>
          </div>
        </div>

        <AppSelect class="mt-2" :label="loadingModels ? t('loadingModels') : t('addModel')"
          :disabled="loadingModels" :options="options" searchable
          @update:model-value="formModels.push($event)" />
        <p v-if="modelError" role="alert" class="mt-2 text-sm text-red-500">
          {{ modelError }} <button class="underline" @click="loadModels">{{ t('retry') }}</button>
        </p>
      </div>

      <!-- Actions -->
      <div class="flex gap-3">
        <button @click="closeForm"
                class="flex-1 py-2 rounded-lg text-sm font-medium transition-colors"
                :class="props.theme === 'light' ? 'bg-gray-100 text-gray-700 hover:bg-gray-200' : 'bg-zinc-800 text-gray-300 hover:bg-zinc-700'">
          {{ t('cancel') }}
        </button>
        <button @click="saveCombo"
                :disabled="!formModels.length || !formName.trim() || !!formNameError || saving"
                class="flex-1 btn primary">
          {{ saving ? t('saving') : (editingCombo ? t('save') : t('create')) }}
        </button>
      </div>
    </AppDialog>
  </div>
</template>
