<script setup>
import { useI18n } from 'vue-i18n'
import AppSelect from './AppSelect.vue'

const { t, locale } = useI18n()
const languages = [
  { value: 'zh-CN', label: '简体中文' },
  { value: 'en', label: 'English' }
]
</script>

<template>
  <AppSelect v-model="locale" :label="t('language')" :options="languages">
    <template #prefix>
      <svg aria-hidden="true" class="size-4 shrink-0 text-[var(--muted)]" viewBox="0 0 24 24"
           fill="none" stroke="currentColor" stroke-width="1.7">
        <circle cx="12" cy="12" r="10" />
        <ellipse cx="12" cy="12" rx="4" ry="10" />
        <path d="M2 12h20" />
      </svg>
    </template>
  </AppSelect>
</template>
