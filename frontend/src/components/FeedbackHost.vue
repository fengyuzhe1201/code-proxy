<script setup>
import { ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { confirmation, answer, toast } from '../feedback.js'
import AppDialog from './AppDialog.vue'

const { t } = useI18n()
const route = useRoute()
const notice = ref()
watch(() => route.fullPath, () => answer(false))
watch(toast, value => {
  if (value) notice.value.showPopover?.()
  else notice.value.hidePopover?.()
}, { flush: 'post' })
</script>

<template>
  <AppDialog v-if="confirmation" :title="t('confirmAction')" @close="answer(false)">
    <p class="text-sm leading-6">{{ confirmation.message }}</p>
    <div class="mt-5 flex justify-end gap-2">
      <button class="btn" autofocus @click="answer(false)">{{ t('cancel') }}</button>
      <button class="btn danger" @click="answer(true)">{{ t(confirmation.action) }}</button>
    </div>
  </AppDialog>
  <div ref="notice" popover="manual" class="toast" :class="{ error: toast?.error }" role="status">
    <template v-if="toast"><strong aria-hidden="true">{{ toast.error ? '!' : '✓' }}</strong> {{ toast.key ? t(toast.key) : toast.message }}</template>
  </div>
</template>

<style scoped>
.toast{position:fixed;inset:auto 0 max(24px,env(safe-area-inset-bottom));margin:auto;z-index:100;max-width:90vw;border-radius:10px;box-shadow:0 6px 25px #0003;color:var(--cp-text);background:var(--surface);border:1px solid var(--line);padding:11px 18px;font-size:14px;pointer-events:none;overflow-wrap:anywhere}
.toast:empty{display:none}
strong{color:var(--ok);margin-right:6px}
.error strong{color:var(--danger)}
</style>
