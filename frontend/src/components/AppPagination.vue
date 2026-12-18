<script setup>
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { fmtNum } from '../i18n/format.js'
import AppSelect from './AppSelect.vue'

const { t } = useI18n()
const props = defineProps({ total: { type: Number, required: true }, loading: Boolean })
const page = defineModel('page', { type: Number, required: true })
const limit = defineModel('limit', { type: Number, required: true })
const pages = computed(() => Math.max(1, Math.ceil(props.total / limit.value)))
const sizes = computed(() => [10, 20, 50].map(count => ({
  value: String(count), label: t('pageSizeOption', { count })
})))
</script>

<template>
  <nav v-if="total" :aria-label="t('requestPages')" class="flex flex-wrap items-center justify-between gap-2 text-xs tabular-nums">
    <div class="flex flex-wrap items-center gap-2">
      <AppSelect class="w-28" :model-value="String(limit)" :options="sizes" :label="t('pageSize')"
                 :disabled="loading" @update:model-value="limit = Number($event)" />
      <span class="text-[var(--muted)]">{{ t('recordCount', { count: fmtNum(total) }) }}</span>
    </div>
    <div class="flex items-center gap-2 ml-auto">
      <button class="btn" :aria-label="t('previous')" :title="t('previous')" :disabled="loading || page === 0" @click="page--">
        <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m10 3-5 5 5 5"/></svg>
      </button>
      <span aria-live="polite" class="whitespace-nowrap">{{ fmtNum(page + 1) }} / {{ fmtNum(pages) }}</span>
      <button class="btn" :aria-label="t('next')" :title="t('next')" :disabled="loading || page + 1 >= pages" @click="page++">
        <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m6 3 5 5-5 5"/></svg>
      </button>
    </div>
  </nav>
</template>

<style scoped>
.btn{padding:0;width:36px;height:36px;display:grid;place-items:center}
svg{width:16px;fill:none;stroke:currentColor;stroke-width:1.6;stroke-linecap:round;stroke-linejoin:round}
</style>
