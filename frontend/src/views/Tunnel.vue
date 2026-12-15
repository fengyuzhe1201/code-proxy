<script setup>
import CopySnippet from '../components/CopySnippet.vue'
import TunnelGuide from '../components/TunnelGuide.vue'
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { api } from '../api.js'

defineProps({ theme: String })
const modes = [
  { id: 'ngrok', example: 'https://your-domain.ngrok-free.dev', name: 'ngrok', note: 'Fixed dev domain', link: 'https://dashboard.ngrok.com/get-started/your-authtoken' },
  { id: 'cloudflare-quick', example: 'https://your-tunnel.trycloudflare.com', name: 'Cloudflare Quick', note: 'Temporary URL · no token' },
  { id: 'cloudflare-named', example: 'https://api.example.com', name: 'Cloudflare Named', note: 'Your own hostname', link: 'https://dash.cloudflare.com/' },
  { id: 'tailscale-funnel', example: 'https://device.tailnet.ts.net', name: 'Tailscale Funnel', note: 'Public HTTPS · ts.net' }
]
const labels = { online: 'Connected', connecting: 'Connecting', stopped: 'Stopped', error: 'Failed', rate_limited: 'Rate limited', retrying: 'Reconnecting' }
const current = ref(null)
const selected = ref(modes[0])
const host = ref('')
const token = ref('')
const edit = ref(false)
const busy = ref(false)
const error = ref('')
const offline = ref(false)
const mode = computed(() => selected.value.id)
const source = computed(() => current.value?.tokens[mode.value])
const active = computed(() => current.value?.running || current.value?.state === 'retrying')
const same = computed(() => current.value?.mode === mode.value)
const guideURL = computed(() => same.value && current.value?.state === 'online' ? current.value.url : '')
const live = computed(() => modes.find(m => m.id === current.value?.mode))
const named = computed(() => mode.value === 'cloudflare-named')
const needsToken = computed(() => !!selected.value.link && !source.value)
const installed = computed(() => current.value?.installed[mode.value])
let timer, seq = 0
function choose(item) {
  selected.value = item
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
    if (!current.value) {
      choose(modes.find(m => m.id === data.mode) || modes[0])
      host.value = data.hostname || ''
    }
    current.value = data
    offline.value = false
  } catch { if (id === seq) offline.value = true }
}
async function run(action) {
  if (busy.value) return
  busy.value = true
  ++seq
  error.value = ''
  try {
    current.value = await action()
    token.value = ''
    edit.value = false
  } catch (e) { error.value = e.message }
  finally { busy.value = false; await refresh() }
}
function start() { run(() => api.enableTunnel(mode.value, host.value.trim())) }
function remove() {
  if (window.confirm('Delete the saved token for ' + selected.value.name + '?')) run(() => api.deleteTunnelToken(mode.value))
}
onMounted(() => { refresh(); timer = setInterval(refresh, 3000) })
onUnmounted(() => clearInterval(timer))
</script>

<template>
  <div class="tunnels max-w-4xl space-y-5" :class="{ light: theme === 'light' }">
    <header>
      <h2 class="text-2xl font-bold">Tunnels</h2>
      <p class="muted mt-1">Connect remote clients to your local OpenAI-compatible API.</p>
    </header>
    <p v-if="offline" role="alert" class="warn">Cannot reach Code Proxy. Checking again in a few seconds.</p>
    <p v-else-if="!current" class="muted">Loading tunnel settings…</p>
    <template v-if="current && !offline">
      <section class="panel space-y-4">
        <div class="flex items-center gap-3 flex-wrap">
          <h3 class="font-semibold text-base">{{ live?.name }}</h3>
          <span class="badge" :class="current.state" role="status">{{ labels[current.state] }}</span>
          <button v-if="active" class="btn ml-auto" :disabled="busy" @click="run(api.disableTunnel)">{{ current.state === 'retrying' ? 'Cancel retry' : 'Stop tunnel' }}</button>
        </div>
        <p v-if="current.message" role="alert" class="warn">{{ current.message }}</p>
        <p v-if="current.state === 'retrying'" class="muted">Connection lost. Next attempt at {{ new Date(current.retry_at).toLocaleTimeString() }}.</p>
        <p v-if="current.state === 'connecting'" class="muted">Waiting for the connector to establish a session…</p>
        <div v-if="current.url && current.state === 'online'">
          <div class="muted mb-2">OpenAI Base URL</div>
          <CopySnippet :key="current.url" :text="current.url + '/v1'" label="Copy URL" />
          <p class="muted mt-2">Use a Code Proxy API key in your client. The dashboard stays local.</p>
        </div>
        <p v-else-if="current.state === 'stopped'" class="muted">Choose a provider below to start a tunnel.</p>
      </section>

      <section class="panel space-y-4">
        <h3 class="font-semibold text-base">Tunnel provider</h3>
        <div class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-3">
          <button v-for="item in modes" :key="item.id" class="choice" :aria-pressed="mode === item.id" :disabled="busy" @click="choose(item)">
            <span class="flex gap-2 items-center font-semibold"><i></i>{{ item.name }}</span>
            <span class="muted block mt-2">{{ item.note }}</span>
            <span v-if="item.id === 'ngrok'" class="text-xs text-blue-500">Default</span>
          </button>
        </div>
        <p v-if="!installed" class="warn">Install the connector using the instructions below and make it available on PATH.</p>
        <p v-if="mode === 'cloudflare-quick'" class="muted">The URL changes on each start. Quick Tunnels do not support SSE. A Cloudflare 1015 response pauses retries until you start manually.</p>
        <div v-if="named" class="space-y-2">
          <label class="block" for="hostname">Public hostname</label>
          <input id="hostname" v-model="host" class="field w-full" placeholder="api.example.com" :disabled="busy || (active && same)" />
          <p class="muted">In Cloudflare, route this hostname to <code>{{ current.origin }}</code>. Use a dedicated connector. The status shows connector health only.</p>
        </div>
        <div v-if="selected.link" class="space-y-3">
          <div class="flex flex-wrap gap-2 items-center">
            <span class="font-medium">{{ named ? 'Tunnel token' : 'ngrok Authtoken' }}</span>
            <span class="muted">{{ source ? 'Configured · ' + source : 'Required' }}</span>
            <a :href="selected.link" target="_blank" rel="noreferrer" class="ml-auto text-blue-500 hover:underline">Get token ↗</a>
          </div>
          <p v-if="source === 'environment'" class="muted">Change the environment variable and restart Code Proxy to update this token.</p>
          <p v-else-if="active && same" class="muted">Stop this tunnel to change its token.</p>
          <form v-else-if="!source || edit" class="flex gap-2 flex-wrap" @submit.prevent="run(() => api.setTunnelToken(mode, token.trim()))">
            <input type="password" v-model="token" class="field flex-1 min-w-0" autocomplete="new-password" aria-label="Provider token" placeholder="Paste token" />
            <button class="btn" :disabled="busy || !token.trim()">Save token</button>
            <button v-if="edit" type="button" class="btn" @click="edit = false; token = ''">Cancel</button>
          </form>
          <div v-else class="flex gap-2">
            <button class="btn" :disabled="busy" @click="edit = true">Replace token</button>
            <button class="btn" :disabled="busy" @click="remove">Remove token</button>
          </div>
        </div>
        <p v-if="error" role="alert" class="warn">{{ error }}</p>
        <div class="flex items-center gap-3 flex-wrap pt-1" v-if="!active || !same">
          <button class="btn primary" :disabled="busy || !installed || edit || needsToken || (named && !host.trim())" @click="start">{{ active ? 'Switch to ' + selected.name : 'Start tunnel' }}</button>
          <span v-if="active" class="muted">Switching stops {{ live?.name }} first.</span>
        </div>
      </section>
      <TunnelGuide class="panel" :key="mode + guideURL" :provider="selected" :url="guideURL"
        :origin="current.origin" :installed="installed" :active="active" :same="same" />
      <p class="muted">Public access requires an API key. Only GET /v1/models and POST /v1/chat/completions are forwarded.</p>
    </template>
  </div>
</template>

<style scoped>
.tunnels{--surface:#18181b;--line:#303035;--muted:#a1a1aa;--inset:#101013;--accent:#60a5fa;color:#fafafa;font-size:14px}
.light{--surface:#fff;--line:#e4e4e7;--muted:#52525b;--inset:#f9fafb;--accent:#2563eb;color:#18181b}
.muted{color:var(--muted);font-size:13px;line-height:1.6}
.panel,.choice,.btn,.field{background:var(--surface);border:1px solid var(--line);border-radius:10px}
.panel{padding:20px;border-radius:14px}
.choice{padding:14px;text-align:left;align-content:start}
.choice i{border:1px solid var(--muted);border-radius:50%;width:14px;height:14px;flex:none}
.choice[aria-pressed=true]{border-color:var(--accent);background:color-mix(in srgb,var(--accent) 8%,var(--surface))}
.choice[aria-pressed=true] i{border:4px solid var(--accent)}
.btn,.field{padding:9px 13px;font-size:13px;border-radius:8px}
.field{background:var(--inset)}
button{cursor:pointer}button:disabled{cursor:not-allowed;opacity:.5}
button:hover:not(:disabled){border-color:var(--accent)}
.primary{background:#2563eb;border-color:#2563eb;color:white;font-weight:600}
.badge,.warn{background:var(--inset);color:var(--muted);padding:4px 10px;border-radius:20px;font-size:12px}
.online{color:#22c55e;background:#22c55e18}.light .online{color:#15803d}
.connecting,.retrying{color:var(--accent)}
.warn,.rate_limited,.error{background:#f59e0b16;color:#fbbf24}
.light :is(.warn,.rate_limited,.error){color:#92400e}
.warn{border-radius:8px;padding:12px;font-size:14px}
</style>
