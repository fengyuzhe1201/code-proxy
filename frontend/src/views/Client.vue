<script setup>
import { usePolling } from '../usePolling.js'
import StatusPill from '../components/StatusPill.vue'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api.js'
import { modes } from '../tunnels.js'
import PageHeader from '../components/PageHeader.vue'
import CopySnippet from '../components/CopySnippet.vue'
import { readRoutes, validateRoutes, downloadRoutes, tunnelRoutes } from '../clientConfig.js'

const { t, te, locale } = useI18n()
const state = ref(null)
const draft = ref(null)
const busy = ref(false)
const offline = ref(false)
const error = ref('')
const input = ref()
const now = ref(Date.now())
const dragging = ref(null)
const endpoints = computed(() => state.value?.config.endpoints || [])
const live = computed(() => state.value?.running)
const selected = computed(() => endpoints.value.find(e => e.url === state.value.selected))
const last = computed(() => endpoints.value.find(e => e.url === state.value.last))
const checking = computed(() => Object.values(state.value?.health || {}).some(h => h.checking))
const auto = computed(() => state.value?.config.auto_start)
const reasons = { 'gateway unavailable':'clGateway', 'transport failure':'clTransport', 'response interrupted':'clInterrupted', 'redirect refused':'clRedirect', 'health check failed':'clProbeFailed' }
let seq = 0
async function refresh() {
  if (busy.value) return
  const id = ++seq
  try {
    const result = await api.clientStatus()
    if (id === seq) { state.value = result; if (offline.value) error.value = ""; offline.value = false }
  } catch (e) {
    if (id === seq) { offline.value = true; error.value = te(e.message) ? e.message : 'clOffline' }
  }
}
async function run(action) {
  if (busy.value) return
  ++seq
  busy.value = true
  error.value = ''
  try {
    state.value = await action()
    offline.value = false
    draft.value = null
  } catch (e) { error.value = te(e.message) ? e.message : 'clFailed' }
  finally { busy.value = false }
}
function edit() {
  error.value = ''
  draft.value = endpoints.value.map(e => ({ ...e }))
}
function add() {
  if (!draft.value) edit()
  draft.value.push({ name:'', url:'' })
}
function move(from, to) {
  if (from == null || from === to) return
  draft.value.splice(to, 0, draft.value.splice(from, 1)[0])
  dragging.value = null
}
const invalid = computed(() => {
  if (!draft.value?.length) return false
  try { validateRoutes(draft.value); return false }
  catch { return true }
})
function save(items, enabled) {
  if (invalid.value) return
  run(() => api.saveClient({ version:1, endpoints:items, auto_start:enabled }))
}
async function loadFile(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  try {
    if (file.size > 16384) throw Error()
    draft.value = readRoutes(await file.text())
    error.value = ''
  } catch { error.value = 'clientInvalid' }
}
async function fromLocal() {
  busy.value = true
  try {
    const { instances } = await api.getTunnelStatus()
    const list = tunnelRoutes(instances, modes)
    if (!list.length) { error.value='clNoTunnel'; return }
    draft.value = list
    error.value = ''
  } catch { error.value = 'clFailed' }
  finally { busy.value = false }
}
const routes = computed(() => endpoints.value.map(e => {
  const health = state.value.health[e.url]
  return { ...e, health, status: status(e, health) }
}))
function status(e, h) {
  if (!h) return 'stopped'
  if (h.open) return h.recovering ? 'clRecovery' : 'clOpen'
  if (!h.checked && e.url !== state.value.last) return 'clChecking'
  return state.value.selected === e.url ? 'clSelected' : 'clStandby'
}
function seconds(date) { return Math.max(0, Math.ceil((Date.parse(date) - now.value) / 1000)) }
usePolling(() => {
  now.value = Date.now()
  return refresh()
}, 2000)
</script>

<template>
  <div class="client">
    <PageHeader :title="t('client')" :description="t('clIntro')">
      <div class="actions">
        <input ref="input" type="file" accept=".json,application/json" hidden @change="loadFile">
        <button class="btn" :disabled="!state || busy || !!draft" @click="input.click()">{{ t('import') }}</button>
        <button class="btn" :disabled="!endpoints.length || !!draft" @click="downloadRoutes(endpoints)">{{ t('export') }}</button>
      </div>
    </PageHeader>
    <p v-if="error || state?.issue" role="alert" class="note">{{ t(error || state.issue) }}</p>
    <p v-if="!state && !offline" class="muted">{{ t('loading') }}</p>
    <template v-if="state && !offline">
      <section class="dashboard-card p-5 mb-5">
        <div class="row">
          <div class="actions">
            <h3>{{ t('clListener') }}</h3>
            <StatusPill :tone="live ? selected ? 'active' : 'warning' : ''" role="status">
              {{ t(live ? selected ? 'clRunning' : 'clAllOpen' : 'stopped') }}
            </StatusPill>
          </div>
          <button class="btn" :class="{primary:!live}" :disabled="busy || !!draft || !endpoints.length" @click="run(() => api.clientAction(live ? 'stop' : 'start'))">
            {{ t(live ? 'clStop' : 'clStart') }}
          </button>
        </div>
        <div v-if="live" class="mt-4 rounded-lg bg-[var(--inset)] p-3 grid sm:grid-cols-3 gap-3">
          <div v-for="[label, endpoint] in [['primaryRoute', endpoints[0]], ['clSelected', selected], ['clLast', last]]" :key="label">
            <p class="muted">{{ t(label) }}</p>
            <strong class="break-all">{{ endpoint?.name || '—' }}</strong>
          </div>
        </div>
        <p v-if="live && selected && selected !== endpoints[0]" class="mt-2 text-[var(--warning)]">{{ t('onBackup') }}</p>
        <div class="grid lg:grid-cols-2 gap-5 mt-4">
          <div>
            <div class="muted mb-1">OpenAI Base URL</div>
            <CopySnippet :text="state.base_url" :label="t('copyURL')" />
            <p class="muted mt-2">{{ t('clKey') }}</p>
          </div>
          <div class="min-w-0 lg:border-l lg:border-[var(--line)] lg:pl-6">
            <div class="row">
              <strong>{{ t('clAuto') }}</strong>
              <button class="toggle" role="switch" :aria-label="t('clAuto')" :aria-checked="auto" :disabled="busy || !!draft || !endpoints.length" @click="save(endpoints, !auto)"><span /></button>
            </div>
            <p class="muted mt-2">{{ t('clAutoHint') }}</p>

          </div>
        </div>
      </section>
      <section class="dashboard-card">
        <div class="row p-5">
          <div><h3>{{ t('clRoutes') }} <span class="muted">{{ (draft || endpoints).length }} / 4</span></h3>
            <p class="muted mt-1">{{ t(draft ? 'clEditHint' : 'clPriority') }}</p>
          </div>
          <div class="actions" v-if="!draft">
            <button class="btn" v-if="live" :disabled="busy || checking" @click="run(() => api.clientAction('check'))">{{ t(checking ? 'clChecking' : 'clTest') }}</button>
            <button class="btn" :disabled="busy" @click="fromLocal">{{ t('clLocal') }}</button>
            <button class="btn" v-if="endpoints.length" :disabled="busy" @click="edit">{{ t('edit') }}</button>
            <button class="btn primary" v-if="endpoints.length < 4" :disabled="busy" @click="add">{{ t('clAdd') }}</button>
          </div>
        </div>
        <form v-if="draft" @submit.prevent="save(draft, auto && draft.length > 0)">
          <fieldset :disabled="busy">
            <div v-for="(e,i) in draft" :key="i" class="route flex flex-wrap items-center gap-3" draggable="true"
              @dragstart="dragging=i" @dragend="dragging=null" @dragover.prevent @drop.prevent="move(dragging,i)">
              <span class="num cursor-grab">{{ i+1 }}</span>
              <input v-model.trim="e.name" required maxlength="64" class="field w-40" :placeholder="t('name')" :aria-label="t('name')">
              <input v-model.trim="e.url" required type="url" class="field flex-1 min-w-44" placeholder="https://example.com/v1" aria-label="URL">
              <div class="actions">
                <button class="btn" type="button" :disabled="!i" :aria-label="t('clUp')" @click="move(i,i-1)">↑</button>
                <button class="btn" type="button" :disabled="i===draft.length-1" :aria-label="t('clDown')" @click="move(i,i+1)">↓</button>
                <button class="btn" type="button" :aria-label="t('clDelete')" @click="draft.splice(i,1)">×</button>
              </div>
            </div>
            <div class="p-5 space-y-4">
              <p v-if="invalid && draft.every(e => e.url && e.name)" role="alert" class="text-[var(--warning)]">{{ t('routeInvalid') }}</p>
              <p class="muted">{{ t('clTrust') }}</p>
              <div class="row">
                <button class="btn" type="button" :disabled="draft.length===4" @click="add">{{ t('clAdd') }}</button>
                <div class="actions"><button class="btn" type="button" @click="draft=null; error=''">{{ t('cancel') }}</button>
                <button class="btn primary" type="submit" :disabled="invalid">{{ t('save') }}</button></div>
              </div>
            </div>
          </fieldset>
        </form>
        <template v-else>
          <p v-if="!endpoints.length" class="route muted">{{ t('clEmpty') }} <router-link class="text-[var(--accent)]" to="/tunnel">{{ t('tunnels') }} ↗</router-link></p>
          <div v-for="(e,i) in routes" :key="e.url" class="route flex gap-3">
            <span class="num">{{ i+1 }}</span>
            <div class="flex-1 min-w-0">
              <div class="row">
                <div class="actions"><strong class="break-all">{{ e.name }}</strong>
                  <StatusPill :tone="e.health?.open ? 'warning' : e.status === 'clSelected' ? 'active' : live ? 'info' : ''">{{ t(e.status) }}</StatusPill>
                </div>
                <div v-if="live" class="actions muted tabular-nums">
                  <span v-if="e.health?.checked" :title="new Date(e.health.checked).toLocaleString(locale)">{{ t('clLatency') }} · {{ e.health.ms }} ms</span>
                  <span v-if="e.health?.checking">{{ t('clChecking') }}</span>
                  <span v-else-if="e.health?.next">{{ t('clNext', { count:seconds(e.health.next) }) }}</span>
                </div>
              </div>
              <code class="block break-all mt-1 muted">{{ e.url }}</code>
              <p class="mt-1 text-[var(--warning)]" v-if="e.health?.reason">{{ t(reasons[e.health.reason] || 'clFailed') }}</p>
            </div>
          </div>
        </template>
      </section>
      <p class="muted mt-4">{{ t('clRules') }}</p>
    </template>
  </div>
</template>

<style scoped>
.client{color:var(--cp-text);font-size:14px}
.row,.actions{display:flex;flex-wrap:wrap;align-items:center;gap:10px}
.row{justify-content:space-between}
h3,strong{font-weight:600}h3{font-size:16px}
button.toggle{padding:3px;width:38px;border-radius:20px;background:var(--muted)}
.toggle span{display:block;border-radius:50%;background:white;width:15px;height:15px}
.toggle[aria-checked=true]{background:#2563eb}
.toggle[aria-checked=true] span{margin-left:auto}
.route{padding:18px 20px;border-top:1px solid var(--line)}
.num{display:grid;place-items:center;border-radius:9px;width:29px;height:29px;background:var(--inset);color:var(--accent);font-weight:600}
.note{color:var(--warning);background:#f59e0b14}
.note{padding:12px;border-radius:10px;margin-bottom:14px}
</style>