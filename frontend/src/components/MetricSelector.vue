<script setup>
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const metric = defineModel({ type: String, required: true })
const metrics = ['requests', 'tokens', 'cost']
</script>

<template>
  <div class="flex gap-1 rounded-lg bg-[var(--cp-card-alt)] p-1">
    <button v-for="item in metrics" :key="item" type="button" :aria-pressed="metric === item"
            class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
            :class="metric === item ? 'bg-[var(--surface)] text-[var(--cp-text)] shadow-sm' : 'text-[var(--muted)] hover:text-[var(--cp-text)]'"
            @click="metric = item">
      {{ t(item) }}
    </button>
  </div>
</template>
