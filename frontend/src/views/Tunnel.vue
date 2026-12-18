<script setup>
import { usePolling } from '../usePolling.js'
import StatusPill from '../components/StatusPill.vue'
import { ask } from '../feedback.js'
import { serverMessage } from '../i18n/messages.js'
import { useRoute } from 'vue-router'
import CopySnippet from '../components/CopySnippet.vue'
import TunnelDiagnostics from '../components/TunnelDiagnostics.vue'
import TunnelGuide from '../components/TunnelGuide.vue'
import { ref, computed } from 'vue'
import { api } from '../api.js'
import PageHeader from '../components/PageHeader.vue'
import { tunnelRoutes, downloadRoutes } from '../clientConfig.js'
import { modes } from '../tunnels.js'
import { useI18n } from 'vue-i18n'

const { t, locale } = useI18n()

const route = useRoute()
const labels = { online: 'connected', connecting: 'connecting', stopped: 'stopped', error: 'failed', rate_limited: 'rateLimited', retrying: 'reconnecting' }
const fleet = ref(null)
const exportable = computed(() => tunnelRoutes(fleet.value?.instances || {}, modes))
const selected = ref(modes[0])
const host = ref('')
const token = ref('')
const edit = ref(false)
const busy = ref(false)
const error = ref('')
const offline = ref(false)
const mode = computed(() => selected.value.id)
const current = computed(() => fleet.value?.instances[mode.value])
const source = computed(() => fleet.value?.tokens[mode.value])
const cards = computed(() => modes.map(item => ({ ...item, status: fleet.value.instances[item.id] })))
const active = computed(() => current.value?.running || current.value?.state === 'retrying')
const guideURL = computed(() => current.value?.state === 'online' ? current.value.url : '')
const named = computed(() => mode.value === 'cloudflare-named')
const needsToken = computed(() => !!selected.value.link && !source.value)
const installed = computed(() => fleet.value?.installed[mode.value])
let seq = 0
function choose(item) {
  selected.value = modes.find(m => m.id === item.id)
  token.value = ''
  edit.value = false
  error.value = ''
}
async function refresh() {
  if (busy.value) return
  const id = ++seq
  try {
    const data = await api.getTunnelStatus()
    if (id !== seq) return
    if (!fleet.value) {
      choose(modes.find(m => m.id === route.query.mode) || modes.find(m => m.id === data.mode) || modes[0])
      host.value = data.instances['cloudflare-named'].hostname || ''
    }
    fleet.value = data
    offline.value = false
  } catch { if (id === seq) offline.value = true }
}
async function run(action) {
  if (busy.value) return
  busy.value = true
  ++seq
  error.value = ''
  try {
    await action()
    token.value = ''
    edit.value = false
  } catch (e) { error.value = serverMessage(e.message) }
  finally { busy.value = false; await refresh() }
}
function start() { run(() => api.enableTunnel(mode.value, host.value.trim())) }
async function remove() {
  if (await ask(t('deleteTheSavedTokenForName', { name: selected.value.name }))) run(() => api.deleteTunnelToken(mode.value))
}
usePolling(refresh, 3000)
function badge(status) {
  if (status.state === 'online') {
    if (status.failures || (status.checked_at && !status.local_ok)) return ['warning', 'healthDegraded']
    if (status.unverified) return ['info', 'unchecked']
    if (!status.checked_at) return ['info', 'healthPending']
    return status.public_ok ? ['active', 'verifiedPublic'] : ['warning', 'healthDegraded']
  }
  const tone = status.state === 'stopped' ? '' : status.state === 'connecting' ? 'info' : 'warning'
  return [tone, labels[status.state] || 'failed']
}
const verified = computed(() => cards.value.filter(c => badge(c.status)[0] === 'active').length)
</script>

<template>
  <div class="tunnels space-y-6">
    <PageHeader :title="t('tunnels')" :description="t('connectRemoteClientsToYourLocal')">
      <button class="btn" v-if="exportable.length" @click="downloadRoutes(exportable)">{{ t('clExport') }}</button>
    </PageHeader>
    <p v-if="offline" role="alert" class="warn">{{ t('cannotReachCodeProxyCheckingAgain') }}</p>
    <p v-else-if="!current" class="muted">{{ t('loadingTunnelSettings') }}</p>
    <template v-if="current && !offline">
      <section class="dashboard-card p-5 space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h3 class="font-semibold text-base">{{ t('tunnelProvider') }}</h3>
          <span class="muted mr-auto">{{ t('routeHealth', { count: verified + ' / ' + cards.length }) }}</span>
          <div class="flex gap-3"><router-link to="/client" class="text-[var(--accent)]">{{ t('client') }} ↗</router-link>
          <router-link to="/logs?tab=tunnel" class="text-[var(--accent)]">{{ t('tunnelLogs') }} ↗</router-link></div>
        </div>
        <p class="muted">{{ t('parallelTunnels') }}</p>
        <div class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-3">
          <button v-for="item in cards" :key="item.id" class="choice" :aria-pressed="mode === item.id" :disabled="busy" @click="choose(item)">
            <span class="flex gap-2 items-center font-semibold">{{ item.name }}</span>
            <span class="muted block mt-1 mb-2">{{ t(item.note) }}</span>
            <StatusPill :tone="badge(item.status)[0]">{{ t(badge(item.status)[1]) }}</StatusPill>
          </button>
        </div>
      </section>
      <section class="dashboard-card p-5 space-y-4">
        <div class="flex items-center gap-3 flex-wrap">
          <h3 class="font-semibold text-base">{{ selected.name }}</h3>
          <StatusPill :tone="badge(current)[0]">{{ t(badge(current)[1]) }}</StatusPill>
          <router-link class="ml-auto text-[var(--accent)]" :to="{path:'/logs',query:{tab:'tunnel',mode}}">{{ t('viewLogs') }}</router-link>
          <button v-if="active" class="btn" :disabled="busy" @click="run(() => api.disableTunnel(mode))">{{ current.state === 'retrying' ? t('cancelRetry') : t('stopTunnel') }}</button>
        </div>
        <p v-if="current.message" role="alert" class="warn">{{ serverMessage(current.message) }}</p>
        <p v-if="current.state === 'retrying'" class="muted">{{ t('connectionLostNextAttemptAt') }} {{ new Date(current.retry_at).toLocaleTimeString(locale) }}.</p>
        <p v-if="current.state === 'connecting'" class="muted">{{ t('waitingForTheConnectorToEstablish') }}</p>
        <div v-if="current.url && current.state === 'online'">
          <div class="flex flex-wrap items-center gap-3 text-xs mb-4">
            <template v-if="current.checked_at">
              <span :class="current.local_ok ? 'text-[var(--ok)]' : 'text-[var(--warning)]'">{{ t('localGateway') }} · {{ t(current.local_ok ? 'healthOK' : 'failed') }}</span>
              <span :class="current.public_ok ? 'text-[var(--ok)]' : 'text-[var(--warning)]'">{{ t('publicRoute') }} · {{ t(!current.local_ok || current.unverified ? 'unchecked' : current.public_ok ? 'healthOK' : 'failed') }}</span>
              <span class="muted">{{ t('checkedAt') }} {{ new Date(current.checked_at).toLocaleTimeString(locale) }}</span>
            </template>
            <span v-else class="muted">{{ t('healthPending') }}</span>
          </div>
          <div class="muted mb-2">OpenAI Base URL</div>
          <CopySnippet :key="current.url" :text="current.url + '/v1'" :label="t('copyURL')" />
          <p class="muted mt-2">{{ t('useACodeProxyAPIKey') }}</p>
        </div>
        <TunnelDiagnostics v-if="current.state === 'online' && current.url" :key="current.mode + current.url"
          :mode="current.mode" :url="current.url" :snapshot="current.diagnostics" :summary="current.health_24h" />
        <p v-if="!installed" class="warn">{{ t('installTheConnectorUsingTheInstructions') }}</p>
        <p v-if="mode === 'cloudflare-quick'" class="muted">{{ t('theURLChangesOnEachStart') }}</p>
        <div v-if="named" class="space-y-2">
          <label class="block" for="hostname">{{ t('publicHostname') }}</label>
          <input id="hostname" v-model="host" class="field w-full" placeholder="api.example.com" :disabled="busy || active" />
          <p class="muted">{{ t('inCloudflareRouteThisHostnameTo') }} <code>{{ current.origin }}</code>{{ t('useADedicatedConnectorTheStatus') }}</p>
        </div>
        <div v-if="selected.link" class="space-y-3">
          <div class="flex flex-wrap gap-2 items-center">
            <span class="font-medium">{{ named ? t('tunnelToken') : 'ngrok Authtoken' }}</span>
            <span class="muted">{{ source ? t('configuredSource', { source }) : t('required') }}</span>
            <a :href="selected.link" target="_blank" rel="noreferrer" class="ml-auto text-blue-500 hover:underline">{{ t('getToken') }}</a>
          </div>
          <p v-if="source === 'environment'" class="muted">{{ t('changeTheEnvironmentVariableAndRestart') }}</p>
          <p v-else-if="active" class="muted">{{ t('stopThisTunnelToChangeIts') }}</p>
          <form v-else-if="!source || edit" class="flex gap-2 flex-wrap" @submit.prevent="run(() => api.setTunnelToken(mode, token.trim()))">
            <input type="password" v-model="token" class="field flex-1 min-w-0" autocomplete="new-password" :aria-label="t('providerToken')" :placeholder="t('pasteToken')" />
            <button class="btn" :disabled="busy || !token.trim()">{{ t('saveToken') }}</button>
            <button v-if="edit" type="button" class="btn" @click="edit = false; token = ''">{{ t('cancel') }}</button>
          </form>
          <div v-else class="flex gap-2">
            <button class="btn" :disabled="busy" @click="edit = true">{{ t('replaceToken') }}</button>
            <button class="btn" :disabled="busy" @click="remove">{{ t('removeToken') }}</button>
          </div>
        </div>
        <p v-if="error" role="alert" class="warn">{{ error }}</p>
        <div class="flex items-center gap-3 flex-wrap pt-1" v-if="!active">
          <button class="btn primary" :disabled="busy || !installed || edit || needsToken || (named && !host.trim())" @click="start">{{ t('startTunnel') }}</button>
        </div>
      </section>
      <TunnelGuide class="dashboard-card p-5" :key="mode + guideURL" :provider="selected" :url="guideURL"
        :origin="current.origin" :installed="installed" :active="active" />
      <p class="muted">{{ t('publicAccessRequiresAnAPIKey') }}</p>
    </template>
  </div>
</template>

<style scoped>
.tunnels{font-size:14px}
.choice{background:var(--surface);border:1px solid var(--line);border-radius:10px}
.choice{padding:14px;text-align:left;align-content:start}
.choice[aria-pressed=true]{border-color:var(--accent);background:color-mix(in srgb,var(--accent) 8%,var(--surface))}
.choice:hover:enabled{border-color:var(--accent)}
.warn{background:#f59e0b16;color:var(--warning)}
.warn{border-radius:8px;padding:12px;font-size:14px}
</style>
