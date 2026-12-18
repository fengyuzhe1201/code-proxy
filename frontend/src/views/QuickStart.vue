<script setup>
import { usePolling } from '../usePolling.js'
import { useRoute } from 'vue-router'
import KeySecret from '../components/KeySecret.vue'
import { serverMessage } from '../i18n/messages.js'
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { api } from '../api.js'
import { providerModels } from '../models.js'
import { modes } from '../tunnels.js'
import AppSelect from '../components/AppSelect.vue'
import CopySnippet from '../components/CopySnippet.vue'
import ClientGuide from '../components/ClientGuide.vue'
import PageHeader from '../components/PageHeader.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

defineProps({ theme: String })
const providers = ref([]), keys = ref([]), tunnel = ref(null)
const provider = ref(''), model = ref(''), keyId = ref(''), access = ref('')
const loading = ref(true), error = ref(''), creating = ref(false), name = ref('')
const pending = ref(''), results = ref({})
const local = { id: 'local', note: 'thisComputerOnly' }
const route = useRoute()
const client = ref(null)
const relay = { id: 'client', note: 'autoRoute' }
const methods = [local, relay, ...modes]
const viaClient = computed(() => access.value === relay.id)
const selectedRoute = computed(() => client.value?.running ? client.value.selected : '')
const matched = computed(() => modes.find(m => {
  const instance = tunnel.value?.instances[m.id]
  return instance?.state === 'online' && instance.url + '/v1' === selectedRoute.value
}))
const external = computed(() => viaClient.value && !!selectedRoute.value && !matched.value)
const quick = computed(() => (viaClient.value ? matched.value?.id : access.value) === 'cloudflare-quick')
const method = computed(() => methods.find(m => m.id === access.value) || local)
const selected = computed(() => providers.value.find(p => p.type === provider.value))
const icons = { 'codex-cli': 'codex', 'claude-cli': 'claude', 'gemini-cli': 'gemini-cli',
  'openai-api': 'openai', 'anthropic-api': 'anthropic', 'gemini-api': 'gemini' }
const providerOptions = computed(() => providers.value.map(p => ({
  value: p.type, label: p.type === 'combo' ? t('combos') : p.label, icon: icons[p.type] && '/providers/' + icons[p.type] + '.png'
})))
const keyOptions = computed(() => keys.value.map(k => ({ value: k.id, label: k.name, note: '· ' + k.id.slice(-6) })))
const accessOptions = computed(() => methods.map(m => ({
  value: m.id, label: m === local ? t('local') : m === relay ? t('localClient') : m.name, note: t(m.note),
  online: m === relay ? !!selectedRoute.value : tunnel.value?.instances[m.id]?.state === 'online'
})))
const key = computed(() => keys.value.find(k => k.id === keyId.value))
const remote = computed(() => access.value !== 'local' && !viaClient.value)
const setup = computed(() => viaClient.value ? '/client' : '/tunnel?mode=' + access.value)
const url = computed(() => {
  if (viaClient.value) return selectedRoute.value ? client.value.base_url.replace(/\/v1$/, '') : ''
  if (!remote.value) return window.location.origin
  const current = tunnel.value?.instances[access.value]
  return current?.state === 'online' ? current.url : ''
})
const ready = computed(() => !!(url.value && model.value && key.value && !external.value))
const failed = computed(() => Object.values(results.value).some(r => !r.ok))
const passed = computed(() => !failed.value && (results.value.chat?.ok || results.value.sse?.ok))
const verdict = computed(() => pending.value ? 'testing' : failed.value ? 'testFailed' : passed.value ? 'verifiedModel' : ready.value ? 'pendingTest' : 'setupPending')
const steps = computed(() => [
  { id: 'provider', title: t('chooseAModel'), done: !!model.value },
  { id: 'key', title: t('chooseAnAPIKey'), done: !!key.value && !external.value },
  { id: 'access', title: t('chooseAccess'), done: !!url.value },
  { id: 'client', title: t('connectYourClient'), done: !!passed.value }
])
const progress = computed(() => steps.value.filter(step => step.done).length)
const checks = { models: 'testConnection', chat: 'testChat', sse: 'testSSE' }
let controller
function selectModel() {
  if (!provider.value) return
  const ids = selected.value?.ids || []
  if (!ids.includes(model.value)) model.value = ids[0] || ''
}
watch(provider, selectModel)
watch([provider, model, keyId, access, url, () => viaClient.value && selectedRoute.value, external], () => {
  controller?.abort()
  results.value = {}
  try { sessionStorage.setItem('quick-start', JSON.stringify([provider.value, model.value, keyId.value, access.value])) } catch {}
})
let refreshId = 0
async function refreshTunnel() {
  const id = ++refreshId
  const [fleet, status] = await Promise.all([api.getTunnelStatus().catch(() => null), api.clientStatus().catch(() => null)])
  if (id === refreshId) {
    tunnel.value = fleet
    client.value = status
  }
}
async function load(target = {}) {
  error.value = ''
  results.value = {}
  loading.value = true
  try {
    const [statuses, accounts, summaries, combos] = await Promise.all([
      api.getProviderStatuses(), api.listAccounts(), api.keySummaries(), api.listCombos().catch(() => null), refreshTunnel()
    ])
    const active = (accounts || []).filter(a => a.is_active && !(Date.parse(a.cooldown_until) > Date.now()))
    const available = (statuses || []).filter(p => p.available &&
      (p.category === 'cli' || active.some(a => a.provider_type === p.type)))
    providers.value = await providerModels(available)
    const ids = (combos?.combos || []).filter(c => c.models?.length).map(c => c.name)
    if (ids.length) providers.value.push({ type: 'combo', ids, label: t('combos') })
    keys.value = summaries.filter(k => k.is_active)
    let saved = []
    try { saved = JSON.parse(sessionStorage.getItem('quick-start') || '[]') } catch {}
    const [prev, id, savedKey, savedAccess] = Array.isArray(saved) ? saved : []
    const requested = providers.value.find(p => p.ids.includes(target.model))
    provider.value = target.model && !requested ? '' : requested?.type || providers.value.find(p => p.type === prev)?.type || providers.value.find(p => p.ids.length)?.type || ''
    model.value = requested ? target.model : id || ''
    selectModel()
    if ((target.model && !requested) || (target.key && !keys.value.some(k => k.id === target.key))) {
      error.value = t('missingTarget')
      if (target.model) model.value = ''
    }
    keyId.value = keys.value.find(k => k.id === (target.key || savedKey))?.id || (!target.key && keys.value[0]?.id) || ''
    access.value = methods.find(m => m.id === savedAccess)?.id || (tunnel.value?.state === 'online' ? tunnel.value.mode : 'local')
  } catch (e) { error.value = serverMessage(e.message) }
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
  } catch (e) { error.value = serverMessage(e.message) }
  finally { creating.value = false }
}
async function test(kind) {
  if (!ready.value || pending.value) return
  const run = new AbortController()
  controller = run
  pending.value = kind
  delete results.value[kind]
  const started = performance.now()
  try {
    const result = await api.testTunnel({ kind, model: model.value, keyId: keyId.value,
      mode: access.value, url: viaClient.value ? selectedRoute.value.slice(0, -3) : remote.value ? url.value : '' }, run.signal)
    if (!run.signal.aborted) results.value[kind] = { ok: true, message: result.message, first: result.first_text_ms, ms: Math.round(performance.now() - started) }
  } catch (e) {
    if (!run.signal.aborted) results.value[kind] = { ok: false, message: e.message }
  } finally { pending.value = '' }
}
onMounted(() => load(route.query))
usePolling(() => { if (!loading.value) return refreshTunnel() }, 5000)
onUnmounted(() => { ++refreshId; controller?.abort() })
</script>

<template>
  <div class="start space-y-6">
    <PageHeader :title="t('quickStart')" :description="t('setUpYourFirstModelRequest')">
      <button class="btn" :disabled="loading || !!pending || creating" @click="load()">{{ t('refresh') }}</button>
    </PageHeader>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="loading">{{ t('checkingYourSetup') }}</p>
    <template v-else>
      <div class="dashboard-card flow flex flex-wrap items-center gap-3">
        <nav :aria-label="t('setupSteps')">
          <ol class="flex flex-wrap items-center gap-3">
            <li v-for="(step, index) in steps" :key="step.id">
              <span v-if="index" aria-hidden="true" class="mr-3">→</span>
              <a :href="'#' + step.id" :class="{ done: step.done && passed }">{{ index + 1 }}. {{ step.title }}<span v-if="step.done" class="sr-only"> {{ t(passed ? 'completed' : 'configured') }}</span></a>
            </li>
          </ol>
        </nav>
        <strong class="ml-auto">{{ progress }} / {{ steps.length }} {{ t('steps') }} · {{ t(verdict) }}</strong>
        <router-link to="/logs">{{ t('viewLogs') }}</router-link>
      </div>
      <div class="grid gap-6 lg:grid-cols-2 items-start">
        <div class="dashboard-card">
          <section id="provider">
            <h3><i>1<span v-if="steps[0].done" class="sr-only"> {{ t(passed ? 'completed' : 'configured') }}</span></i> {{ steps[0].title }} <router-link to="/providers">{{ t('providersLabel') }}</router-link></h3>
            <p v-if="!providers.length">{{ t('openProvidersToConnectAnAccount') }}</p>
            <template v-else>
              <p>{{ selected?.category === 'cli' ? t('localCLIDetectedSignInOn') : t('selectAModelSupportedByYour') }}</p>
              <AppSelect v-model="provider" :label="t('provider')" :options="providerOptions" />
              <AppSelect v-model="model" v-if="selected?.ids.length" :label="t('modelLabelTitle')" :options="selected.ids" searchable />
              <p v-else>{{ t('noModelsListedCheckTheProvider') }}</p>
            </template>
          </section>
          <section id="key">
            <h3><i>2<span v-if="steps[1].done" class="sr-only"> {{ t(passed ? 'completed' : 'configured') }}</span></i> {{ steps[1].title }} <router-link to="/keys">{{ t('apiKeysLabel') }}</router-link></h3>
            <p v-if="external">{{ t('externalKey') }}</p>
            <template v-else>
            <p>{{ t('thisKeyLetsYourClientAccess') }}</p>
            <AppSelect v-model="keyId" v-if="keys.length" label="API Key" :options="keyOptions" />
            <details :open="!keys.length">
              <summary>{{ t('createANewKey') }}</summary>
              <form class="flex gap-2 mt-3" @submit.prevent="create">
                <input class="field min-w-0 flex-1" v-model="name" :placeholder="t('keyNameEGLaptop')" :aria-label="t('newKeyName')" />
                <button class="btn" :disabled="!name.trim() || creating">{{ t('createKey') }}</button>
              </form>
            </details>
            </template>
          </section>
          <section id="access">
            <h3><i>3<span v-if="steps[2].done" class="sr-only"> {{ t(passed ? 'completed' : 'configured') }}</span></i> {{ steps[2].title }} <router-link :to="remote || viaClient ? setup : '/tunnel'">{{ t(viaClient ? 'client' : 'tunnel') }}</router-link></h3>
            <p>{{ t(viaClient ? 'clientHint' : 'useLocalOnThisComputerFor') }}</p>
            <AppSelect v-model="access" :label="t('accessMethod')" :options="accessOptions" />
            <p v-if="!url"><router-link :to="setup">{{ t('setUp') }} {{ viaClient ? t('client') : method.name }} →</router-link> {{ t('returnHereOnceConnected') }}</p>
            <p v-if="viaClient && selectedRoute" class="break-all">{{ t('clSelected') }} · {{ selectedRoute }}</p>
            <p v-if="quick">{{ t('temporaryURLSSEStreamingIsUnavailable') }}</p>
          </section>
        </div>
        <div class="dashboard-card min-w-0" id="client">
          <section>
            <h3><i :class="{ done: steps[3].done }">4<span v-if="steps[3].done" class="sr-only"> {{ t(passed ? 'completed' : 'configured') }}</span></i> {{ steps[3].title }} </h3>
            <p>Base URL</p>
            <CopySnippet v-if="url" :text="url + '/v1'" />
            <p v-else>{{ t(viaClient ? 'startRelay' : 'connectTheSelectedTunnelFirst') }}</p>
            <p v-if="external">{{ t('externalKey') }}</p>
            <KeySecret v-else-if="key" :key="key.id" :item="key" compact />
            <p v-else>{{ t('createOrChooseAKeyIn') }}</p>
            <p>{{ t('modelID') }}</p>
            <CopySnippet v-if="model" :text="model" />
            <p v-else>{{ t('chooseAModelInStep1') }}</p>
          </section>
          <section>
            <h3>{{ t('verifyYourSetup') }}</h3>
            <p>{{ t('connectionChecksListModelsChatAnd') }}</p>
            <div class="flex gap-2 flex-wrap">
              <template v-for="(label,kind) in checks" :key="kind">
                <button class="btn" v-if="kind !== 'sse' || !quick" :class="{ primary: kind === 'models' }" :disabled="!ready || !!pending" @click="test(kind)">{{ pending === kind ? t('testing') : t(label) }}</button>
              </template>
            </div>
            <div aria-live="polite">
              <p v-for="(result, kind) in results" :key="kind" :class="result.ok ? 'done' : 'failure'">{{ result.ok ? '✓' : '×' }} {{ t(checks[kind]) }} · {{ serverMessage(result.message) }}
                <span v-if="result.ok" class="tabular-nums"> · {{ t('duration') }} {{ result.ms }} ms<span v-if="result.first"> · {{ t('firstText') }} {{ result.first }} ms</span></span></p>
            </div>
            <p v-if="ready && !passed">{{ t('runTestChatOrTestSSE') }}</p>
          </section>
        </div>
      </div>
      <ClientGuide :key="keyId" :key-mode="key?.mode" :base="url ? url + '/v1' : ''" :model="model" :remote="remote" :ready="ready" />
    </template>
  </div>
</template>

<style scoped>
.start{font-size:14px}
.flow li{white-space:nowrap}
.flow,section{padding:18px 20px}
section+section{border-top:1px solid var(--line)}
section>*+*{margin-top:11px}
h3{display:flex;align-items:center;gap:10px;font-weight:600;font-size:16px;flex-wrap:wrap}
h3 a{margin-left:auto;font-weight:400;font-size:13px}
i{position:relative;display:grid;place-items:center;width:28px;height:28px;background:var(--inset);color:var(--accent);font-style:normal;border-radius:50%;font-size:13px}
.flow,p{color:var(--muted);font-size:13px;line-height:1.6}
a,summary{color:var(--accent);cursor:pointer}
a:hover,summary:hover{text-decoration:underline}
.done{color:var(--ok)}
i.done::after{content:"✓";position:absolute;right:-4px;bottom:-3px;display:grid;place-items:center;width:15px;height:15px;border:2px solid var(--surface);border-radius:50%;background:var(--ok);color:var(--surface);font: bold 10px/1 sans-serif}
.failure,[role=alert]{color:inherit;border-left:3px solid #f59e0b;padding-left:10px}
</style>
