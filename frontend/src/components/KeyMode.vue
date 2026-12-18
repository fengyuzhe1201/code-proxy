<script setup>
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import ModeSelect from './ModeSelect.vue'

const { t } = useI18n()
const settings = defineModel({ required: true })
const scopeId = useId()
const showScope = ref(false)
const session = computed(() => settings.value.mode === 'session')
const hint = computed(() => {
  if (!session.value) return t('keyStatelessHint')
  const count = settings.value.idle_minutes
  const timeout = Number.isInteger(count) && count >= 1 && count <= 1440
    ? t('keySessionTimeout', { count })
    : t('keyTimeoutRange')
  return t('keySessionHint') + ' ' + timeout
})

watch(session, enabled => {
  if (!enabled) settings.value.idle_minutes = 30
})
</script>

<template>
  <div class="w-60 max-w-full">
    <div class="relative flex items-center gap-1 text-xs mb-1.5">
      {{ t('codexMode') }}
      <button type="button" class="grid size-5 place-items-center rounded-full text-[var(--muted)] hover:text-[var(--accent)] focus-visible:outline-2"
              :aria-label="t('keyScopeLabel')" :aria-describedby="scopeId"
              @mouseenter="showScope = true" @mouseleave="showScope = false"
              @focus="showScope = true" @blur="showScope = false"
              @click="showScope = true" @keydown.esc="showScope = false">
        <svg viewBox="0 0 20 20" class="size-4" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
          <circle cx="10" cy="10" r="8" />
          <path d="M10 9v5M10 6v1" stroke-linecap="round" />
        </svg>
      </button>
      <span v-show="showScope" :id="scopeId" role="tooltip"
            class="absolute bottom-full left-0 z-30 w-full mb-1 rounded-lg border border-[var(--line)] bg-[var(--surface)] p-3 leading-5 shadow-lg">
        {{ t('keyModeScope') }}
      </span>
    </div>
    <ModeSelect v-model="settings.mode" />
  </div>
  <label v-if="session" class="text-xs">
    {{ t('idleMinutes') }}
    <input v-model.number="settings.idle_minutes" type="number" required min="1" max="1440" step="1"
           class="field mt-1.5 block w-40" />
  </label>
  <p class="order-last basis-full text-xs leading-5 text-[var(--muted)]" role="status">{{ hint }}</p>
</template>
