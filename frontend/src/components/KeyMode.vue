<script setup>
import { watch } from 'vue'
import { useI18n } from 'vue-i18n'
import ModeSelect from './ModeSelect.vue'

const { t } = useI18n()
const settings = defineModel({ required: true })
watch(() => settings.value.mode, mode => {
  if (mode === 'stateless') settings.value.idle_minutes = 30
})
</script>

<template>
  <div class="flex flex-wrap items-end gap-3">
    <div class="w-44">
      <p class="text-xs mb-1.5">{{ t('codexMode') }}</p>
      <ModeSelect v-model="settings.mode" />
    </div>
    <label v-if="settings.mode === 'session'" class="text-xs">
      {{ t('idleMinutes') }}
      <input v-model.number="settings.idle_minutes" type="number" required min="1" max="1440" step="1"
             class="mt-1.5 block w-40 h-10 bg-transparent border border-gray-500/30 rounded-lg px-3 text-sm focus:border-blue-500" />
    </label>
  </div>
</template>
