<script setup>
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { api } from '../api.js'
import { providerModels } from '../models.js'
import { modes } from '../tunnels.js'
import AppSelect from '../components/AppSelect.vue'
import CopySnippet from '../components/CopySnippet.vue'
import ClientGuide from '../components/ClientGuide.vue'

defineProps({ theme: String })
const providers = ref([]), keys = ref([]), tunnel = ref(null)
const provider = ref(''), model = ref(''), keyId = ref(''), access = ref('')
const loading = ref(true), error = ref(''), creating = ref(false), name = ref('')
const copied = ref(false), pending = ref(''), results = ref({})
const local = { id: 'local', name: 'Local', note: 'This computer only' }
const methods = [local, ...modes]
const method = computed(() => methods.find(m => m.id === access.value) || local)
const selected = computed(() => providers.value.find(p => p.type === provider.value))
const icons = { 'codex-cli': 'codex', 'claude-cli': 'claude', 'gemini-cli': 'gemini-cli',
  'openai-api': 'openai', 'anthropic-api': 'anthropic', 'gemini-api': 'gemini' }
const providerOptions = computed(() => providers.value.map(p => ({
  value: p.type, label: p.label, icon: icons[p.type] && '/providers/' + icons[p.type] + '.png'
})))
const keyOptions = computed(() => keys.value.map(k => ({ value: k.id, label: k.name, note: '· ' + k.id.slice(-6) })))
const accessOptions = computed(() => methods.map(m => ({
  value: m.id, label: m.name, note: m.note, online: tunnel.value?.mode === m.id && tunnel.value.state === 'online'
})))
const key = computed(() => keys.value.find(k => k.id === keyId.value))
const remote = computed(() => access.value !== 'local')
const setup = computed(() => '/tunnel?mode=' + access.value)
const url = computed(() => {
  if (!remote.value) return window.location.origin
  const t = tunnel.value
  return t?.mode === access.value && t.state === 'online' ? t.url : ''
})
const ready = computed(() => !!(url.value && model.value && key.value))
const passed = computed(() => results.value.chat?.ok || results.value.sse?.ok)
const steps = computed(() => [
  { id: 'provider', title: 'Choose a model', done: !!model.value },
  { id: 'key', title: 'Choose an API Key', done: !!key.value },
  { id: 'access', title: 'Choose access', done: !!url.value },
  { id: 'client', title: 'Connect your client', done: !!passed.value }
])
const progress = computed(() => steps.value.filter(step => step.done).length)
const checks = { models: 'Test connection', chat: 'Test chat', sse: 'Test SSE' }
let timer, copyTimer, controller
function selectModel() {
  const ids = selected.value?.ids || []
  if (!ids.includes(model.value)) model.value = ids[0] || ''
}
watch(provider, selectModel)
watch([provider, model, keyId, access, url], () => {
  controller?.abort()
  results.value = {}
  copied.value = false
  try { sessionStorage.setItem('quick-start', JSON.stringify([provider.value, model.value, keyId.value, access.value])) } catch {}
})
async function refreshTunnel() {
  try { tunnel.value = await api.getTunnelStatus() }
  catch { tunnel.value = null }
}
async function load() {
  error.value = ''
  loading.value = true
  try {
    const [statuses, accounts, summaries] = await Promise.all([
      api.getProviderStatuses(), api.listAccounts(), api.keySummaries(), refreshTunnel()
    ])
    const active = (accounts || []).filter(a => a.is_active && !(Date.parse(a.cooldown_until) > Date.now()))
    const available = (statuses || []).filter(p => p.available &&
      (p.category === 'cli' || active.some(a => a.provider_type === p.type)))
    providers.value = await providerModels(available)
    keys.value = summaries.filter(k => k.is_active)
    let saved = []
    try { saved = JSON.parse(sessionStorage.getItem('quick-start') || '[]') } catch {}
    const [prev, id, savedKey, route] = Array.isArray(saved) ? saved : []
    provider.value = providers.value.find(p => p.type === prev)?.type || providers.value.find(p => p.ids.length)?.type || ''
    model.value = id || ''
    selectModel()
    keyId.value = keys.value.find(k => k.id === savedKey)?.id || keys.value[0]?.id || ''
    access.value = methods.find(m => m.id === route)?.id || (tunnel.value?.state === 'online' ? tunnel.value.mode : 'local')
  } catch (e) { error.value = e.message }
  finally { loading.value = false }
}
async function create() {
  if (!name.value.trim() || creating.value) return
  error.value = ''
  creating.value = true
  try {
    const created = await api.createKey(name.value.trim())
    keys.value.unshift({ id: created.id, name: created.name })
    keyId.value = created.id
    name.value = ''
  } catch (e) { error.value = e.message }
  finally { creating.value = false }
}
async function copyKey() {
  const id = keyId.value
  try {
    const data = await api.readKey(id)
    if (id !== keyId.value || !data.key) return
    await navigator.clipboard.writeText(data.key)
    copied.value = true
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => copied.value = false, 1800)
  } catch { error.value = 'Could not copy this key. Refresh or open API Keys.' }
}
async function test(kind) {
  if (!ready.value || pending.value) return
  const run = new AbortController()
  controller = run
  pending.value = kind
  delete results.value[kind]
  try {
    const result = await api.testTunnel({ kind, model: model.value, keyId: keyId.value,
      mode: access.value, url: remote.value ? url.value : '' }, run.signal)
    if (!run.signal.aborted) results.value[kind] = { ok: true, message: result.message }
  } catch (e) {
    if (!run.signal.aborted) results.value[kind] = { ok: false, message: e.message }
  } finally { pending.value = '' }
}
onMounted(() => { load(); timer = setInterval(refreshTunnel, 5000) })
onUnmounted(() => { clearInterval(timer); clearTimeout(copyTimer); controller?.abort() })
</script>

<template>
  <div class="start max-w-6xl space-y-5" :class="{ light: theme === 'light' }">
    <header class="flex items-center gap-4 flex-wrap">
      <div class="flex-1"><h2 class="text-2xl font-bold">Quick Start</h2>
        <p>Set up your first model request, then copy the settings into your client.</p>
      </div>
      <button :disabled="loading || !!pending || creating" @click="load">Refresh</button>
    </header>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="loading">Checking your setup…</p>
    <template v-else>
      <div class="flow flex flex-wrap items-center gap-3">
        <nav aria-label="Setup steps">
          <ol class="flex flex-wrap items-center gap-3">
            <li v-for="(step, index) in steps" :key="step.id">
              <span v-if="index" aria-hidden="true" class="mr-3">→</span>
              <a :href="'#' + step.id" :class="{ done: step.done }">{{ index + 1 }}. {{ step.title }}<span v-if="step.done" class="sr-only"> completed</span></a>
            </li>
          </ol>
        </nav>
        <strong class="ml-auto">{{ progress }} / {{ steps.length }} steps</strong>
        <router-link to="/logs">View logs ↗</router-link>
      </div>
      <div class="grid gap-5 lg:grid-cols-2 items-start">
        <div class="panel">
          <section id="provider">
            <h3><i :class="{ done: steps[0].done }">1<span v-if="steps[0].done" class="sr-only"> completed</span></i> {{ steps[0].title }} <router-link to="/providers">Providers ↗</router-link></h3>
            <p v-if="!providers.length">Open Providers to connect an account or sign in to a local CLI. Return here and refresh.</p>
            <template v-else>
              <p>{{ selected?.category === 'cli' ? 'Local CLI detected. Sign in on this computer before testing.' : 'Select a model supported by your connected account.' }}</p>
              <AppSelect v-model="provider" label="Provider" :options="providerOptions" />
              <AppSelect v-model="model" v-if="selected?.ids.length" label="Model" :options="selected.ids" searchable />
              <p v-else>No models listed. Check the provider settings.</p>
            </template>
          </section>
          <section id="key">
            <h3><i :class="{ done: steps[1].done }">2<span v-if="steps[1].done" class="sr-only"> completed</span></i> {{ steps[1].title }} <router-link to="/keys">API Keys ↗</router-link></h3>
            <p>This key lets your client access Code Proxy. Keep your provider credentials and tunnel token separate.</p>
            <AppSelect v-model="keyId" v-if="keys.length" label="API Key" :options="keyOptions" />
            <details :open="!keys.length">
              <summary>Create a new key</summary>
              <form class="flex gap-2 mt-3" @submit.prevent="create">
                <input class="min-w-0 flex-1" v-model="name" placeholder="Key name, e.g. Laptop" aria-label="New key name" />
                <button :disabled="!name.trim() || creating">Create key</button>
              </form>
            </details>
          </section>
          <section id="access">
            <h3><i :class="{ done: steps[2].done }">3<span v-if="steps[2].done" class="sr-only"> completed</span></i> {{ steps[2].title }} <router-link :to="remote ? setup : '/tunnel'">Tunnel ↗</router-link></h3>
            <p>Use Local on this computer. For remote clients, choose a tunnel. Selecting an option here leaves running services unchanged.</p>
            <AppSelect v-model="access" label="Access method" :options="accessOptions" />
            <p v-if="!url"><router-link :to="setup">Set up {{ method.name }} →</router-link> Return here once connected.</p>
            <p v-if="access === 'cloudflare-quick'">Temporary URL. SSE streaming is unavailable.</p>
          </section>
        </div>
        <div class="panel min-w-0" id="client">
          <section>
            <h3><i :class="{ done: steps[3].done }">4<span v-if="steps[3].done" class="sr-only"> completed</span></i> {{ steps[3].title }} </h3>
            <p>Base URL</p>
            <CopySnippet v-if="url" :text="url + '/v1'" />
            <p v-else>Connect the selected tunnel first.</p>
            <div v-if="key" class="flex items-center justify-between gap-2 flex-wrap"><p>API Key · {{ key.name }} · ••••••••</p>
              <button @click="copyKey">{{ copied ? 'Copied' : 'Copy key' }}</button></div>
            <p v-else>Create or choose a key in step 2.</p>
            <p>Model ID</p>
            <CopySnippet v-if="model" :text="model" />
            <p v-else>Choose a model in step 1.</p>
          </section>
          <section>
            <h3>Verify your setup</h3>
            <p>Connection checks list models. Chat and SSE each send one “Reply only with PONG” request and may use quota.</p>
            <div class="flex gap-2 flex-wrap">
              <template v-for="(label,kind) in checks" :key="kind">
                <button v-if="kind !== 'sse' || access !== 'cloudflare-quick'" :class="{ primary: kind === 'models' }" :disabled="!ready || !!pending" @click="test(kind)">{{ pending === kind ? 'Testing…' : label }}</button>
              </template>
            </div>
            <div aria-live="polite">
              <p v-for="(result, kind) in results" :key="kind" :class="result.ok ? 'done' : 'failure'">{{ result.ok ? '✓' : '×' }} {{ checks[kind] }} · {{ result.message }}</p>
            </div>
            <p v-if="ready && !passed">Run Test chat or Test SSE to confirm the model responds.</p>
          </section>
        </div>
      </div>
      <ClientGuide :base="url ? url + '/v1' : ''" :model="model" :remote="remote" :ready="ready" />
    </template>
  </div>
</template>

<style scoped>
.start{color:#fafafa;font-size:14px;overflow-wrap:anywhere}
.light{color:#18181b}
.flow li{white-space:nowrap}
.flow,.panel{background:var(--surface);border:1px solid var(--line);border-radius:14px}
.flow,section{padding:18px 20px}
section+section{border-top:1px solid var(--line)}
section>*+*{margin-top:11px}
h3{display:flex;align-items:center;gap:10px;font-weight:600;font-size:16px;flex-wrap:wrap}
h3 a{margin-left:auto;font-weight:400;font-size:13px}
i{position:relative;display:grid;place-items:center;width:28px;height:28px;background:var(--inset);color:var(--accent);font-style:normal;border-radius:50%;font-size:13px}
.flow,p{color:var(--muted);font-size:13px;line-height:1.6}
a,summary{color:var(--accent);cursor:pointer}
a:hover,summary:hover{text-decoration:underline}
button,input{border:1px solid var(--line);background:var(--inset);padding:8px 12px;border-radius:8px;font-size:13px}
button{cursor:pointer}
button:hover:enabled{border-color:var(--accent)}
button:disabled{opacity:.5;cursor:not-allowed}
.primary{background:#2563eb;color:white}
.done{color:var(--ok)}
i.done::after{content:"✓";position:absolute;right:-4px;bottom:-3px;display:grid;place-items:center;width:15px;height:15px;border:2px solid var(--surface);border-radius:50%;background:var(--ok);color:var(--surface);font: bold 10px/1 sans-serif}
.failure,[role=alert]{color:inherit;border-left:3px solid #f59e0b;padding-left:10px}
</style>
