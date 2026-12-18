<script setup>
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const period = defineModel({ type: String, required: true })
const emit = defineEmits(['change'])
const periods = [
  { value: '24h', label: 'period24h' },
  { value: '7d', label: 'period7Days' },
  { value: '30d', label: 'period30Days' },
  { value: '60d', label: 'period60Days' },
  { value: '', label: 'allTime' },
]

function select(value) {
  if (value === period.value) return
  period.value = value
  emit('change')
}
</script>

<template>
  <div class="flex flex-wrap gap-1 p-1 rounded-lg" role="group" :aria-label="t('usagePeriod')">
    <button v-for="p in periods" :key="p.value" :aria-pressed="period === p.value" @click="select(p.value)"
      class="px-1.5 sm:px-3 py-1.5 rounded-md text-xs font-medium transition-colors">{{ t(p.label) }}</button>
  </div>
</template>

<style scoped>
div{background:var(--cp-card-alt)}
button{cursor:pointer;color:var(--muted)}
button:hover{color:var(--cp-text)}
button[aria-pressed=true]{background:#2563eb;color:white}
</style>
