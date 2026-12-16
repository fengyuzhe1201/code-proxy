<script setup>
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
const copied = ref(false), pending = ref(''), results = ref({})
const local = { id: 'local', note: 'thisComputerOnly' }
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
  value: m.id, label: m === local ? t('local') : m.name, note: t(m.note), online: tunnel.value?.mode === m.id && tunnel.value.state === 'online'
})))
const key = computed(() => keys.value.find(k => k.id === keyId.value))
const remote = computed(() => access.value !== 'local')
const setup = computed(() => '/tunnel?mode=' + access.value)
const url = computed(() => {
  if (!remote.value) return window.location.origin
  const current = tunnel.value
  return current?.mode === access.value && current.state === 'online' ? current.url : ''
})
const ready = computed(() => !!(url.value && model.value && key.value))
const passed = computed(() => results.value.chat?.ok || results.value.sse?.ok)
const steps = computed(() => [
  { id: 'provider', title: t('chooseAModel'), done: !!model.value },
  { id: 'key', title: t('chooseAnAPIKey'), done: !!key.value },
  { id: 'access', title: t('chooseAccess'), done: !!url.value },
  { id: 'client', title: t('connectYourClient'), done: !!passed.value }
])
const progress = computed(() => steps.value.filter(step => step.done).length)
const checks = { models: 'testConnection', chat: 'testChat', sse: 'testSSE' }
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
async function copyKey() {
  const id = keyId.value
  try {
    const data = await api.readKey(id)
    if (id !== keyId.value || !data.key) return
    await navigator.clipboard.writeText(data.key)
    copied.value = true
    clearTimeout(copyTimer)
    copyTimer = setTimeout(() => copied.value = false, 1800)
  } catch { error.value = t('couldNotCopyThisKeyRefresh') }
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
  <div class="start space-y-6" :class="{ light: theme === 'light' }">
    <PageHeader :title="t('quickStart')" :description="t('setUpYourFirstModelRequest')">
      <button :disabled="loading || !!pending || creating" @click="load">{{ t('refresh') }}</button>
    </PageHeader>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="loading">{{ t('checkingYourSetup') }}</p>
    <template v-else>
      <div class="flow flex flex-wrap items-center gap-3">
        <nav :aria-label="t('setupSteps')">
          <ol class="flex flex-wrap items-center gap-3">
            <li v-for="(step, index) in steps" :key="step.id">
              <span v-if="index" aria-hidden="true" class="mr-3">→</span>
              <a :href="'#' + step.id" :class="{ done: step.done }">{{ index + 1 }}. {{ step.title }}<span v-if="step.done" class="sr-only"> {{ t('completed') }}</span></a>
            </li>
          </ol>
        </nav>
        <strong class="ml-auto">{{ progress }} / {{ steps.length }} {{ t('steps') }}</strong>
        <router-link to="/logs">{{ t('viewLogs') }}</router-link>
      </div>
      <div class="grid gap-6 lg:grid-cols-2 items-start">
        <div class="panel">
          <section id="provider">
            <h3><i :class="{ done: steps[0].done }">1<span v-if="steps[0].done" class="sr-only"> {{ t('completed') }}</span></i> {{ steps[0].title }} <router-link to="/providers">{{ t('providersLabel') }}</router-link></h3>
            <p v-if="!providers.length">{{ t('openProvidersToConnectAnAccount') }}</p>
            <template v-else>
              <p>{{ selected?.category === 'cli' ? t('localCLIDetectedSignInOn') : t('selectAModelSupportedByYour') }}</p>
              <AppSelect v-model="provider" :label="t('provider')" :options="providerOptions" />
              <AppSelect v-model="model" v-if="selected?.ids.length" :label="t('modelLabelTitle')" :options="selected.ids" searchable />
              <p v-else>{{ t('noModelsListedCheckTheProvider') }}</p>
            </template>
          </section>
          <section id="key">
            <h3><i :class="{ done: steps[1].done }">2<span v-if="steps[1].done" class="sr-only"> {{ t('completed') }}</span></i> {{ steps[1].title }} <router-link to="/keys">{{ t('apiKeysLabel') }}</router-link></h3>
            <p>{{ t('thisKeyLetsYourClientAccess') }}</p>
            <AppSelect v-model="keyId" v-if="keys.length" label="API Key" :options="keyOptions" />
            <details :open="!keys.length">
              <summary>{{ t('createANewKey') }}</summary>
              <form class="flex gap-2 mt-3" @submit.prevent="create">
                <input class="min-w-0 flex-1" v-model="name" :placeholder="t('keyNameEGLaptop')" :aria-label="t('newKeyName')" />
                <button :disabled="!name.trim() || creating">{{ t('createKey') }}</button>
              </form>
            </details>
          </section>
          <section id="access">
            <h3><i :class="{ done: steps[2].done }">3<span v-if="steps[2].done" class="sr-only"> {{ t('completed') }}</span></i> {{ steps[2].title }} <router-link :to="remote ? setup : '/tunnel'">{{ t('tunnel') }}</router-link></h3>
            <p>{{ t('useLocalOnThisComputerFor') }}</p>
            <AppSelect v-model="access" :label="t('accessMethod')" :options="accessOptions" />
            <p v-if="!url"><router-link :to="setup">{{ t('setUp') }} {{ method.name }} →</router-link> {{ t('returnHereOnceConnected') }}</p>
            <p v-if="access === 'cloudflare-quick'">{{ t('temporaryURLSSEStreamingIsUnavailable') }}</p>
          </section>
        </div>
        <div class="panel min-w-0" id="client">
          <section>
            <h3><i :class="{ done: steps[3].done }">4<span v-if="steps[3].done" class="sr-only"> {{ t('completed') }}</span></i> {{ steps[3].title }} </h3>
            <p>Base URL</p>
            <CopySnippet v-if="url" :text="url + '/v1'" />
            <p v-else>{{ t('connectTheSelectedTunnelFirst') }}</p>
            <div v-if="key" class="flex items-center justify-between gap-2 flex-wrap"><p>API Key · {{ key.name }} · ••••••••</p>
              <button @click="copyKey">{{ copied ? t('copied') : t('copyKey') }}</button></div>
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
                <button v-if="kind !== 'sse' || access !== 'cloudflare-quick'" :class="{ primary: kind === 'models' }" :disabled="!ready || !!pending" @click="test(kind)">{{ pending === kind ? t('testing') : t(label) }}</button>
              </template>
            </div>
            <div aria-live="polite">
              <p v-for="(result, kind) in results" :key="kind" :class="result.ok ? 'done' : 'failure'">{{ result.ok ? '✓' : '×' }} {{ t(checks[kind]) }} · {{ serverMessage(result.message) }}</p>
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
