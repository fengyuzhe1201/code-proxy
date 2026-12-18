<script setup>
import { computed, nextTick, onUnmounted, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = defineProps({
  label: { type: String, required: true },
  options: { type: Array, required: true },
  searchable: Boolean,
  disabled: Boolean
})
const value = defineModel({ type: String })
const id = useId()
const root = ref(null), trigger = ref(null), search = ref(null), list = ref(null)
const open = ref(false), above = ref(false), height = ref(0)
const query = ref(''), index = ref(0)
const options = computed(() => props.options.map(o => typeof o === 'string' ? { value: o, label: o } : o))
const selected = computed(() => options.value.find(o => o.value === value.value))
const items = computed(() => {
  const term = query.value.trim().toLowerCase()
  return term ? options.value.filter(o =>
    [o.label, o.group, o.keywords].some(text => text?.toLowerCase().includes(term))
  ) : options.value
})
const activeId = computed(() => items.value[index.value] ? id + '-' + index.value : undefined)

function position() {
  const box = trigger.value.getBoundingClientRect()
  const dialog = trigger.value.closest('dialog')?.getBoundingClientRect()
  const below = (dialog?.bottom ?? window.innerHeight) - box.bottom
  const availableAbove = box.top - (dialog?.top ?? 0)
  above.value = below < Math.min(310, props.options.length * 42 + 80) && availableAbove > below
  height.value = Math.max(100, Math.min(310, (above.value ? availableAbove : below) - 18))
}
function outside(event) {
  if (!root.value.contains(event.target)) close()
}
function stop() {
  document.removeEventListener('pointerdown', outside, true)
  document.removeEventListener('focusin', outside, true)
  window.removeEventListener('resize', position)
}
onUnmounted(stop)
function close(restore = false) {
  open.value = false
  stop()
  if (restore) trigger.value.focus({ preventScroll: true })
}
function reveal() {
  nextTick(() => list.value?.querySelectorAll('[role=option]')[index.value]?.scrollIntoView({ block: 'nearest' }))
}
watch(() => props.disabled, disabled => { if (disabled) close() })
async function show() {
  if (props.disabled) return
  position()
  query.value = ''
  index.value = Math.max(0, items.value.indexOf(selected.value))
  open.value = true
  document.addEventListener('pointerdown', outside, true)
  document.addEventListener('focusin', outside, true)
  window.addEventListener('resize', position)
  await nextTick()
  search.value?.focus({ preventScroll: true })
  reveal()
}
watch(query, term => {
  if (term) index.value = 0
  else index.value = Math.max(0, items.value.indexOf(selected.value))
  reveal()
})
function choose(option) {
  if (!option || props.disabled) return
  value.value = option.value
  close(true)
}
function keyboard(e) {
  if (e.isComposing) return
  if (e.key === 'Tab') { close(); return }
  if (open.value && e.key === 'Escape') { e.preventDefault(); close(true); return }
  if (open.value && (e.key === 'Enter' || (!props.searchable && e.key === ' '))) {
    e.preventDefault()
    choose(items.value[index.value])
    return
  }
  if (!['ArrowUp', 'ArrowDown', 'Home', 'End'].includes(e.key)) return
  if (props.searchable && ['Home', 'End'].includes(e.key)) return
  e.preventDefault()
  if (!open.value) return show()
  const end = items.value.length - 1
  if (end < 0) return
  if (e.key === 'Home' || e.key === 'End') index.value = e.key === 'Home' ? 0 : end
  else index.value = Math.min(end, Math.max(0, index.value + (e.key === 'ArrowDown' ? 1 : -1)))
  reveal()
}
</script>

<template>
  <div ref="root" class="picker" @keydown="keyboard">
    <button ref="trigger" type="button" :disabled="disabled" class="trigger" role="combobox" :aria-label="label"
      :aria-expanded="open" :aria-controls="open ? id : undefined" :aria-activedescendant="open ? activeId : undefined"
      @click="open ? close() : show()">
      <slot name="prefix" />
      <img v-if="selected?.icon" :src="selected.icon" alt="" />
      <span class="title">{{ selected?.label || label }}</span>
      <small v-if="selected?.note">{{ selected.note }}</small>
      <span v-if="selected?.online" class="online">{{ t('connected') }}</span>
      <svg class="arrow" viewBox="0 0 16 16" aria-hidden="true"><path d="m4 6 4 4 4-4"/></svg>
    </button>
    <div v-if="open" class="menu" :class="{ above }" :style="{ maxHeight: height + 'px' }">
      <label v-if="searchable" class="filter">
        <svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="7" cy="7" r="4.5"/><path d="m10.5 10.5 3 3"/></svg>
        <input ref="search" v-model="query" :placeholder="t('searchModels')" :aria-label="t('searchModelsLabel')"
          role="combobox" aria-expanded="true" :aria-controls="id" :aria-activedescendant="activeId" autocomplete="off" />
      </label>
      <div :id="id" ref="list" role="listbox" :aria-label="label">
        <template v-for="(option, i) in items" :key="option.value">
          <div v-if="option.group && items[i - 1]?.group !== option.group" class="group-heading" role="presentation">{{ option.group }}</div>
          <div :id="id + '-' + i" role="option"
            :aria-selected="value === option.value" :class="{ active: i === index }"
            @pointermove="index = i" @mousedown.prevent @click="choose(option)">
            <img v-if="option.icon" :src="option.icon" alt="" />
            <span class="title">{{ option.label }}</span>
            <small v-if="option.note">{{ option.note }}</small>
            <span v-if="option.online" class="online">{{ t('connected') }}</span>
            <svg v-if="value === option.value" class="check" viewBox="0 0 16 16" aria-hidden="true"><path d="m3 8 3.5 3.5L13 5"/></svg>
          </div>
        </template>
      </div>
      <p v-if="!items.length" role="status">{{ t('noMatchingModels') }}</p>
    </div>
  </div>
</template>

<style scoped>
.picker{color:var(--cp-text);position:relative;font-size:13px;min-width:0}
.trigger,[role=option],.filter{display:flex;align-items:center;gap:9px;min-height:38px;padding:8px 11px;border-radius:8px;cursor:pointer;text-align:left}
.trigger{background:var(--inset);border:1px solid var(--line);width:100%;transition:border-color .15s}
.trigger:enabled:hover,.trigger:focus-visible,.trigger[aria-expanded=true]{border-color:var(--accent);outline:0}
.trigger:focus-visible,.trigger[aria-expanded=true]{box-shadow:0 0 0 3px color-mix(in srgb,var(--accent) 12%,transparent)}
.title,small{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.title{font-weight:500}
small{color:var(--muted);font-size:12px;flex-shrink:3}
img{width:18px;height:18px;border-radius:5px;flex:none}
svg{width:16px;height:16px;flex:none;stroke:currentColor;fill:none;stroke-width:1.6;stroke-linecap:round;stroke-linejoin:round}
.arrow,.check{margin-left:auto}
.arrow{color:var(--muted);transition:transform .15s}
[aria-expanded=true] .arrow{transform:rotate(180deg);color:var(--accent)}
.menu{position:absolute;z-index:20;inset:calc(100% + 6px) 0 auto;display:flex;flex-direction:column;background:var(--surface);border:1px solid var(--line);border-radius:11px;box-shadow:0 12px 32px #0003,0 2px 8px #0001;padding:5px}
.menu.above{top:auto;bottom:calc(100% + 6px)}
[role=listbox]{overflow-y:auto;overscroll-behavior:contain}
.group-heading{padding:8px 11px 4px;color:var(--muted);font-size:12px;font-weight:600}
.trigger:disabled{opacity:.55;cursor:not-allowed}
[role=option]{border-radius:6px;min-height:36px}
[role=option].active{background:color-mix(in srgb,currentColor 7%,transparent)}
[aria-selected=true]{color:var(--accent);background:color-mix(in srgb,var(--accent) 9%,transparent)}
[aria-selected=true].active{background:color-mix(in srgb,var(--accent) 15%,transparent)}
[role=option] .title{white-space:normal;overflow-wrap:anywhere}
.online{font-size:11px;color:var(--ok);flex:none}
.filter{color:var(--muted);border-bottom:1px solid var(--line);border-radius:0;margin-bottom:4px;cursor:text}
input{flex:1;min-width:0;outline:0;color:var(--cp-text)}
p{text-align:center;padding:12px;color:var(--muted)}
</style>
