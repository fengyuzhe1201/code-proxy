<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AppSelect from './AppSelect.vue'

const { t } = useI18n()
const mode = defineModel({ type: String, required: true })
const options = computed(() => [
  { value: 'stateless', label: t('modeStateless'), note: t('modeRecommended') },
  { value: 'session', label: t('modeSession') }
])
</script>

<template>
  <AppSelect v-model="mode" :label="t('codexMode')" :options="options" />
</template>
