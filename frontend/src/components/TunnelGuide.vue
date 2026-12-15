<script setup>
import { serverMessage } from '../i18n/messages.js'
import { computed, ref, onMounted, onUnmounted } from 'vue'
import { api } from '../api.js'
import AppSelect from './AppSelect.vue'
import CopySnippet from './CopySnippet.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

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
      <h3 class="font-semibold text-base" id="usage-heading">{{ t('howToUse') }}</h3>
      <span>{{ provider.name }}</span>
    </header>
    <ol class="space-y-4">
      <li>
        <h4>{{ t('install') }} {{ agent }} <span>{{ installed ? t('detected') : t('notDetected') }}</span></h4>
        <details :open="!installed">
          <summary>{{ t('macosHomebrewAndVersionCheck') }}</summary>
          <CopySnippet :text="install" />
          <CopySnippet :text="version" />
          <p>{{ t('otherPlatforms') }} <a :href="download" target="_blank" rel="noreferrer">{{ t('download') }} {{ agent }} ↗</a>{{ t('makeTheCLIAvailableOnThe') }}</p>
        </details>
      </li>
      <li>
        <h4>{{ t('authentication') }}</h4>
        <p v-if="quick">{{ t('noAccountTokenOrDomainRequired') }}</p>
        <p v-else-if="named">{{ t('addYourDomainTo') }} <a :href="provider.link" target="_blank" rel="noreferrer">Cloudflare ↗</a>{{ t('openNetworkingTunnelsCreateATunnel') }} <b>{{ t('saveToken') }}</b> {{ t('aboveSkipTheServiceInstallation') }}</p>
        <template v-else-if="funnel">
          <p>{{ t('openTailscaleAllowTheNetworkExtension') }}</p>
          <CopySnippet text="tailscale status" />
        </template>
        <p v-else>{{ t('signInAndCopy') }} <a :href="provider.link" target="_blank" rel="noreferrer">Your Authtoken ↗</a>{{ t('pasteJustTheTokenAboveAnd') }} <b>{{ t('saveToken') }}</b>{{ t('skipThisIfConfiguredCodeProxy') }}</p>
      </li>
      <li>
        <h4>{{ t('configure') }} {{ provider.name }}</h4>
        <p v-if="quick">{{ t('eachStartCreatesATemporaryTrycloudflare') }}</p>
        <template v-else-if="named">
          <p>{{ t('enterAHostnameLike') }} <code>api.example.com</code> {{ t('aboveWithoutASchemeOrPath') }}</p>
          <CopySnippet :text="origin.replace('http://', '')" />
          <p>{{ t('keepTheDashboardPortPrivateConnected') }}</p>
        </template>
        <template v-else-if="funnel">
          <p>{{ t('enableMagicDNSHTTPSCertificatesAnd') }} <a href="https://tailscale.com/docs/features/tailscale-funnel" target="_blank" rel="noreferrer">{{ t('funnelAccess') }}</a>{{ t('beforeStartingCheckThatNoExisting') }}</p>
          <CopySnippet text="tailscale funnel status --json" />
        </template>
        <p v-else>{{ t('codeProxyUsesTheHTTPSDomain') }}</p>
      </li>
      <li>
        <h4>{{ t('startTunnel') }}</h4>
        <p v-if="url">{{ t('connectedChoose') }} <b>{{ t('copyURL') }}</b> {{ t('aboveOrCopyTheBaseURL') }}</p>
        <p v-else><template v-if="!same || !active">{{ t('choose') }} <b>{{ active ? t('switchToName', { name: provider.name }) : t('startTunnel') }}</b> {{ t('above') }} </template>{{ t('waitFor') }} <b>{{ t('connected') }}</b>{{ t('thenChoose') }} <b>{{ t('copyURL') }}</b>{{ t('codeProxyManagesTheConnector') }}</p>
      </li>
      <li>
        <h4>{{ t('cursorConfiguration') }} <span>{{ url ? t('currentBaseURL') : t('exampleOnly') }}</span></h4>
        <p>{{ t('inSettingsModelsAPIKeysEnable') }} <b>Override OpenAI Base URL</b>{{ t('include') }} <code>/v1</code> {{ t('once') }}</p>
        <CopySnippet :text="base" />
        <p>{{ t('apiKeyUseA') }} <router-link to="/keys">Code Proxy API key</router-link>{{ t('keepTheTunnelTokenOutOf') }}</p>
        <p>{{ t('model') }} {{ model ? t('useThisIDOrSelectAnother') : t('copyAnAvailableIDFrom') }} <router-link to="/providers">{{ t('providers') }}</router-link>.</p>
        <CopySnippet v-if="model" :text="model" />
      </li>
      <li>
        <h4>{{ t('testConnection') }}</h4>
        <p v-if="!url">{{ t('connect') }} {{ provider.name }} {{ t('toRunChecksAgainstItsCurrent') }}</p>
        <p v-else>{{ t('checkHTTPSAPIKeyAndModels') }} <code>~/.config/api-keys/code-proxy.key</code> {{ t('locallyOnlyASingleUseToken') }}</p>
        <button class="primary" :disabled="!url || !!pending" @click="test('models')">{{ pending === 'models' ? t('checking') : t('testConnection') }}</button>
        <template v-if="models.length">
          <p>{{ t('eachButtonSendsOneReplyOnly') }}</p>
          <div class="flex flex-wrap gap-2">
            <AppSelect v-model="model" :label="t('testModel')" :options="models" searchable
              class="flex-1 basis-60" :disabled="!!pending" @update:model-value="results = { models: results.models }" />
            <button :disabled="!!pending" @click="test('chat')">{{ pending === 'chat' ? t('waiting') : t('testChat') }}</button>
            <button v-if="!quick" :disabled="!!pending" @click="test('sse')">{{ pending === 'sse' ? t('streaming') : t('testSSE') }}</button>
          </div>
        </template>
        <div role="status">
          <p v-for="(result, key) in results" :key="key" :class="result.error ? 'failed' : 'passed'">{{ result.error ? '✕' : '✓' }} {{ key.toUpperCase() }} · {{ serverMessage(result.message) }}</p>
        </div>
        <details v-if="url">
          <summary>{{ t('verifyFromAnotherNetworkWithCurl') }}</summary>
          <p>{{ t('confirmTheHostnameFirstSetCODE') }}</p>
          <CopySnippet :text="curl" />
        </details>
      </li>
    </ol>
    <details>
      <summary>{{ t('troubleshooting') }} {{ provider.name }}</summary>
      <template v-if="funnel">
        <p>{{ t('ifSignInDoesNothingOr') }}</p>
        <CopySnippet text="tailscale login" />
        <p>{{ t('checkFunnelPermissionsWithYourAdmin') }}</p>
      </template>
      <p v-else-if="mode === 'ngrok'">{{ t('ifAuthenticationFailsVerifyTheAuthtoken') }}</p>
      <template v-else>
        <p>{{ t('cloudflare1015HTTP429PausesAutomatic') }}</p>
        <p v-if="named">{{ t('for502ErrorsVerifyTheHTTP') }}</p>
        <p v-else>{{ t('forAStaleURLCopyThe') }}</p>
      </template>
      <p>{{ t('forHTTP401VerifyThatYour') }}</p>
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
