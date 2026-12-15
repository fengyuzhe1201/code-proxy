<script setup>
import { ref, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const props = defineProps({
  text: { type: String, required: true },
  label: String
})
const feedback = ref('')
let timer
async function copy() {
  try {
    await navigator.clipboard.writeText(props.text)
    feedback.value = t('copied')
  } catch { feedback.value = t('copyManually') }
  clearTimeout(timer)
  timer = setTimeout(() => feedback.value = '', 1800)
}
onUnmounted(() => clearTimeout(timer))
</script>

<template>
  <div class="snippet flex items-center gap-3">
    <code class="flex-1 min-w-0 whitespace-pre-wrap break-all select-all">{{ text }}</code>
    <button type="button" @click="copy" aria-live="polite">{{ feedback || label || t('copy') }}</button>
  </div>
</template>

<style scoped>
.snippet{border:1px solid var(--line);background:var(--inset);padding:6px 12px;border-radius:8px;font-size:13px}
button{color:var(--accent);cursor:pointer;padding:4px}
button:hover{text-decoration:underline}
</style>
