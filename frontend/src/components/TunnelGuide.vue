<script setup>
import { computed, ref, onMounted, onUnmounted } from 'vue'
import { api } from '../api.js'
import AppSelect from './AppSelect.vue'
import CopySnippet from './CopySnippet.vue'

const props = defineProps({
  provider: Object, url: String, origin: String, installed: Boolean, active: Boolean, same: Boolean
})
const mode = props.provider.id
const quick = mode === 'cloudflare-quick'
const named = mode === 'cloudflare-named'
const funnel = mode === 'tailscale-funnel'
const agent = funnel ? 'tailscale' : mode === 'ngrok' ? 'ngrok' : 'cloudflared'
const download = funnel ? 'https://tailscale.com/download' : mode === 'ngrok' ? 'https://ngrok.com/download' : 'https://developers.cloudflare.com/tunnel/downloads/'
const install = 'brew install ' + (funnel ? '--cask tailscale-app' : mode === 'ngrok' ? '--cask ngrok' : 'cloudflared')
const version = agent + (agent === 'cloudflared' ? ' --version' : ' version')
const base = computed(() => (props.url || props.provider.example) + '/v1')
const models = ref([])
const model = ref('')
const pending = ref('')
const results = ref({})
const controller = new AbortController()
onUnmounted(() => controller.abort())
onMounted(async () => {
  try {
    const list = await api.getProviderModels('codex-cli')
    if (!results.value.models) model.value = list.models.find(m => m.id.startsWith('cli-codex/'))?.id || ''
  } catch { /* The public model list is available after a connection check. */ }
})
async function test(kind) {
  if (!props.url || pending.value) return
  pending.value = kind
  if (kind === 'models') {
    results.value = {}
    models.value = []
  }
  delete results.value[kind]
  try {
    const data = await api.testTunnel({ mode, url: props.url, kind, model: model.value }, controller.signal)
    if (kind === 'models') {
      models.value = [...new Set(data.models || [])]
      if (!models.value.includes(model.value)) model.value = models.value.find(id => id.startsWith('cli-codex/')) || models.value[0] || ''
    }
    results.value[kind] = { message: data.message }
  } catch (e) {
    results.value[kind] = { error: true, message: e.message }
  } finally { pending.value = '' }
}
const curl = computed(() => 'curl -fsS "' + base.value + '/models" -H "Authorization: Bearer ${CODE_PROXY_API_KEY:?Set CODE_PROXY_API_KEY first}"')
</script>

<template>
  <section class="guide space-y-5" aria-labelledby="usage-heading">
    <header class="flex items-center gap-3 flex-wrap">
      <h3 class="font-semibold text-base" id="usage-heading">How to Use</h3>
      <span>{{ provider.name }}</span>
    </header>
    <ol class="space-y-4">
      <li>
        <h4>Install {{ agent }} <span>{{ installed ? 'Detected' : 'Not detected' }}</span></h4>
        <details :open="!installed">
          <summary>macOS · Homebrew and version check</summary>
          <CopySnippet :text="install" />
          <CopySnippet :text="version" />
          <p>Other platforms · <a :href="download" target="_blank" rel="noreferrer">Download {{ agent }} ↗</a>. Make the CLI available on the Code Proxy PATH.</p>
        </details>
      </li>
      <li>
        <h4>Authentication</h4>
        <p v-if="quick">No account, token or domain required. Anyone with the URL can reach the API, which requires a Code Proxy key.</p>
        <p v-else-if="named">Add your domain to <a :href="provider.link" target="_blank" rel="noreferrer">Cloudflare ↗</a>. Open Networking → Tunnels → Create a tunnel. Use a dedicated tunnel. Copy only the token from the connector command and choose <b>Save token</b> above. Skip the service installation.</p>
        <template v-else-if="funnel">
          <p>Open Tailscale, allow the network extension and VPN configuration, then sign in and connect. Verify that this device belongs to the intended tailnet. No tunnel token is needed.</p>
          <CopySnippet text="tailscale status" />
        </template>
        <p v-else>Sign in and copy <a :href="provider.link" target="_blank" rel="noreferrer">Your Authtoken ↗</a>. Paste just the token above and choose <b>Save token</b>. Skip this if configured. Code Proxy passes it to ngrok automatically.</p>
      </li>
      <li>
        <h4>Configure {{ provider.name }}</h4>
        <p v-if="quick">Each start creates a temporary trycloudflare.com URL. Update Cursor each time. Use another provider for SSE streaming.</p>
        <template v-else-if="named">
          <p>Enter a hostname like <code>api.example.com</code> above without a scheme or path. In Cloudflare, choose Routes → Add route → Published application. Match the hostname, choose HTTP and enter this service address. Save the route.</p>
          <CopySnippet :text="origin.replace('http://', '')" />
          <p>Keep the dashboard port private. Connected only confirms that the connector is running.</p>
        </template>
        <template v-else-if="funnel">
          <p>Enable MagicDNS, HTTPS certificates and <a href="https://tailscale.com/docs/features/tailscale-funnel" target="_blank" rel="noreferrer">Funnel access ↗</a>. Before starting, check that no existing Serve or Funnel route uses port 443. An active Code Proxy Funnel already uses this port.</p>
          <CopySnippet text="tailscale funnel status --json" />
        </template>
        <p v-else>Code Proxy uses the HTTPS domain assigned by ngrok. Stop any standalone agent using that domain before starting here.</p>
      </li>
      <li>
        <h4>Start tunnel</h4>
        <p v-if="url">Connected. Choose <b>Copy URL</b> above or copy the Base URL below.</p>
        <p v-else><template v-if="!same || !active">Choose <b>{{ active ? 'Switch to ' + provider.name : 'Start tunnel' }}</b> above. </template>Wait for <b>Connected</b>, then choose <b>Copy URL</b>. Code Proxy manages the connector.</p>
      </li>
      <li>
        <h4>Cursor configuration <span>{{ url ? 'Current Base URL' : 'Example only' }}</span></h4>
        <p>In Settings → Models → API Keys, enable <b>Override OpenAI Base URL</b>. Include <code>/v1</code> once.</p>
        <CopySnippet :text="base" />
        <p>API Key · Use a <router-link to="/keys">Code Proxy API key</router-link>. Keep the tunnel token out of Cursor.</p>
        <p>Model · {{ model ? 'Use this ID or select another from' : 'Copy an available ID from' }} <router-link to="/providers">Providers</router-link>.</p>
        <CopySnippet v-if="model" :text="model" />
      </li>
      <li>
        <h4>Test connection</h4>
        <p v-if="!url">Connect {{ provider.name }} to run checks against its current URL.</p>
        <p v-else>Check HTTPS, API key and models from this computer without invoking a model. The gateway uses <code>~/.config/api-keys/code-proxy.key</code> locally. Only a single-use token travels over the tunnel.</p>
        <button class="primary" :disabled="!url || !!pending" @click="test('models')">{{ pending === 'models' ? 'Checking…' : 'Test connection' }}</button>
        <template v-if="models.length">
          <p>Each button sends one “Reply only with PONG” request and may use model quota.</p>
          <div class="flex flex-wrap gap-2">
            <AppSelect v-model="model" label="Test model" :options="models" searchable
              class="flex-1 basis-60" :disabled="!!pending" @update:model-value="results = { models: results.models }" />
            <button :disabled="!!pending" @click="test('chat')">{{ pending === 'chat' ? 'Waiting…' : 'Test chat' }}</button>
            <button v-if="!quick" :disabled="!!pending" @click="test('sse')">{{ pending === 'sse' ? 'Streaming…' : 'Test SSE' }}</button>
          </div>
        </template>
        <div role="status">
          <p v-for="(result, key) in results" :key="key" :class="result.error ? 'failed' : 'passed'">{{ result.error ? '✕' : '✓' }} {{ key.toUpperCase() }} · {{ result.message }}</p>
        </div>
        <details v-if="url">
          <summary>Verify from another network with curl</summary>
          <p>Confirm the hostname first. Set CODE_PROXY_API_KEY privately in your remote shell. This request sends the actual key over HTTPS. Expect a JSON model list.</p>
          <CopySnippet :text="curl" />
        </details>
      </li>
    </ol>
    <details>
      <summary>Troubleshooting · {{ provider.name }}</summary>
      <template v-if="funnel">
        <p>If Sign in does nothing or status shows NeedsLogin, run the command below and complete browser authorization. For NeedsMachineAuth, ask the tailnet admin to approve this device.</p>
        <CopySnippet text="tailscale login" />
        <p>Check Funnel permissions with your admin. If port 443 is occupied, review existing routes before making changes. Verify from outside the tailnet to rule out private DNS.</p>
      </template>
      <p v-else-if="mode === 'ngrok'">If authentication fails, verify the Authtoken and account. For an endpoint conflict, check active agents in the ngrok dashboard. Check usage limits if requests are rejected.</p>
      <template v-else>
        <p>Cloudflare 1015 / HTTP 429 pauses automatic retries. Wait for the limit to clear before restarting manually.</p>
        <p v-if="named">For 502 errors, verify the HTTP service address above and check for duplicate connectors. For redirects, review Cloudflare Access rules.</p>
        <p v-else>For a stale URL, copy the latest address. If Cursor requires streaming, switch to ngrok, Named or Funnel.</p>
      </template>
      <p>For HTTP 401, verify that your Code Proxy key is active. If the model list works but chat fails, check the provider login and selected model.</p>
    </details>
  </section>
</template>

<style scoped>
.guide{font-size:13px;line-height:1.6;overflow-wrap:anywhere}
ol{counter-reset:step}
li{position:relative;padding-left:34px;counter-increment:step}
li::before{content:counter(step);position:absolute;left:0;top:0;border-radius:50%;background:color-mix(in srgb,var(--accent) 12%,transparent);color:var(--accent);width:23px;text-align:center;font-weight:600}
li>*+*,details[open]>*+*{margin-top:8px}
h4{font-weight:600;font-size:14px}
span,p{color:var(--muted)}
span{font-size:12px;background:var(--inset);padding:3px 9px;border-radius:16px;font-weight:400;margin-left:4px}
summary,a{color:var(--accent);cursor:pointer}
summary:hover,a:hover{text-decoration:underline}
button{background:var(--inset);max-width:100%;border:1px solid var(--line);padding:7px 12px;border-radius:8px;cursor:pointer}
button:hover:enabled{border-color:var(--accent)}
button:disabled{opacity:.55;cursor:not-allowed}
.primary{background:#2563eb;color:white}
.passed{color:var(--accent)}
.failed{color:inherit;border-left:3px solid #f59e0b;padding-left:8px}
.guide>details{border-top:1px solid var(--line);padding-top:14px}
</style>
