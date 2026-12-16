<script setup>
import { useI18n } from 'vue-i18n'
import AppSelect from './AppSelect.vue'

const { t } = useI18n()
const mode = defineModel({ type: String, required: true })
const options = [
  { value: 'stateless', label: 'Stateless' },
  { value: 'session', label: 'Session' }
]
</script>

<template>
  <AppSelect v-model="mode" :label="t('codexMode')" :options="options" />
</template>
