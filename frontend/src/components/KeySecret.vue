<script setup>
import { ref, onMounted, onBeforeUnmount } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api.js'
import { copyText, notify } from '../feedback.js'

const props = defineProps({ item: { type: Object, required: true }, compact: Boolean })
const { t } = useI18n()
const visible = ref('')
const busy = ref(false)
let timer, generation = 0

function hide() {
  generation++
  clearTimeout(timer)
  visible.value = ''
}
async function read(reveal) {
  if (reveal && visible.value) return hide()
  const id = ++generation
  busy.value = true
  try {
    const value = visible.value || (await api.readKey(props.item.id)).key
    if (id !== generation) return
    if (!value) throw new Error()
    if (!reveal) return await copyText(value, 'couldNotCopyThisKeyRefresh')
    visible.value = value
    timer = setTimeout(hide, 15000)
  } catch {
    if (id === generation) notify(t('couldNotCopyThisKeyRefresh'), true)
  } finally { busy.value = false }
}
onMounted(() => document.addEventListener('visibilitychange', hide))
onBeforeUnmount(() => {
  hide()
  document.removeEventListener('visibilitychange', hide)
})
</script>

<template>
  <div class="flex flex-wrap items-center gap-2 text-xs">
    <span v-if="compact" class="grow">API Key · {{ item.name }} · ••••••••</span>
    <code v-else class="rounded-lg bg-[var(--inset)] p-2 grow basis-36 min-w-0 break-all select-all">{{ visible || '••••••••' }}</code>
    <button v-if="!compact" class="btn" :disabled="busy" @click="read(true)">{{ t(visible ? 'hideValue' : 'showValue') }}</button>
    <button class="btn" :disabled="busy" @click="read(false)">{{ t(compact ? 'copyKey' : 'copy') }}</button>
  </div>
</template>
