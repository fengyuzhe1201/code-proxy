<script setup>
import { copyText } from '../feedback.js'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
defineProps({
  text: { type: String, required: true },
  label: String
})
</script>

<template>
  <div class="snippet flex items-center gap-3">
    <code class="flex-1 min-w-0 whitespace-pre-wrap break-all select-all">{{ text }}</code>
    <button type="button" @click="copyText(text)">{{ label || t('copy') }}</button>
  </div>
</template>

<style scoped>
.snippet{border:1px solid var(--line);background:var(--inset);padding:6px 12px;border-radius:8px;font-size:13px}
button{color:var(--accent);cursor:pointer;padding:4px}
button:hover{text-decoration:underline}
</style>
