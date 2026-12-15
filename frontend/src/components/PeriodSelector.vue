<script setup>
const period = defineModel({ type: String, required: true })
const emit = defineEmits(['change'])
const periods = [
  { value: '24h', label: '24h' },
  { value: '7d', label: '7 days' },
  { value: '30d', label: '30 days' },
  { value: '60d', label: '60 days' },
  { value: '', label: 'All time' },
]

function select(value) {
  if (value === period.value) return
  period.value = value
  emit('change')
}
</script>

<template>
  <div class="flex flex-wrap gap-1 p-1 rounded-lg" role="group" aria-label="Usage period">
    <button v-for="p in periods" :key="p.value" :aria-pressed="period === p.value" @click="select(p.value)"
      class="px-3 py-1.5 rounded-md text-xs font-medium transition-colors">{{ p.label }}</button>
  </div>
</template>

<style scoped>
div{background:var(--cp-card-alt)}
button{cursor:pointer;color:var(--muted)}
button:hover{color:var(--cp-text)}
button[aria-pressed=true]{background:#2563eb;color:white}
</style>
