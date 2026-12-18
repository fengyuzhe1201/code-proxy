<script setup>
import { ask, copyText, notify } from '../feedback.js'
import ModelLink from '../components/ModelLink.vue'
import AppDialog from '../components/AppDialog.vue'
import { serverMessage } from '../i18n/messages.js'
import { ref, computed, onMounted } from 'vue'
import { api } from '../api.js'
import PageHeader from '../components/PageHeader.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = defineProps({ theme: String })

const accounts = ref([])
const loading = ref(true)
const adding = ref(null)
const addProviderType = computed(() => adding.value?.type)
const addForm = ref({ label: '', api_key: '', base_url: '', metadata: {} })
const oauthState = ref(null)
const oauthCallbackUrl = ref('')
const query = ref('')
const filter = ref('all')
const browsing = ref(null)
const modelQuery = ref('')
const modelFailure = ref(false)
const providerModels = ref({})
const editAccount = ref(null)
const editForm = ref({ label: '', priority: 0 })
const providerStatuses = ref([])
const imgErrors = ref({})
const testingAccount = ref('')
const testResults = ref({})

// CLI Tools (auto-detected from environment, proxy communicates with local CLIs)
const cliCatalog = [
  { type: 'claude-cli', label: 'Claude Code', icon: '/providers/claude.png', color: '#D97757', textIcon: 'CC', descKey: 'detectedFromLocalMachine', prefix: 'cli-cc', category: 'cli' },
  { type: 'codex-cli', label: 'OpenAI Codex', icon: '/providers/codex.png', color: '#3B82F6', textIcon: 'CX', descKey: 'detectedFromLocalMachine', prefix: 'cli-codex', category: 'cli' },
  { type: 'gemini-cli', label: 'Gemini CLI', icon: '/providers/gemini-cli.png', color: '#4285F4', textIcon: 'GC', descKey: 'detectedFromLocalMachine', prefix: 'cli-gc', category: 'cli' },
]

// OAuth Providers (subscription-based tokens via OAuth, like 9router)
const oauthCatalog = [
  { type: 'claude-cli', label: 'Claude Code', icon: '/providers/claude.png', color: '#D97757', textIcon: 'CC', descKey: 'claudeMaxSubscription', prefix: 'cc', category: 'oauth' },
  { type: 'codex-cli', label: 'OpenAI Codex', icon: '/providers/codex.png', color: '#3B82F6', textIcon: 'CX', descKey: 'codexProSubscription', prefix: 'codex', category: 'oauth' },
  { type: 'gemini-cli', label: 'Gemini CLI', icon: '/providers/gemini-cli.png', color: '#4285F4', textIcon: 'GC', descKey: 'googleAISubscription', prefix: 'gc', category: 'oauth' },
  { type: 'antigravity', label: 'Antigravity', icon: '/providers/antigravity.png', color: '#F59E0B', textIcon: 'AG', desc: 'Google Cloud Code', prefix: 'ag', category: 'oauth' },
  { type: 'github-copilot', label: 'GitHub Copilot', icon: '/providers/github.png', color: '#333333', textIcon: 'GH', descKey: 'githubCopilotSubscription', prefix: 'github', category: 'oauth' },
]

// API Key Providers (pay-per-token)
const apikeyCatalog = [
  { type: 'anthropic-api', label: 'Anthropic', icon: '/providers/anthropic.png', color: '#D97757', textIcon: 'AN', desc: 'Claude Sonnet, Opus, Haiku', prefix: 'anthropic', category: 'apikey' },
  { type: 'openai-api', label: 'OpenAI', icon: '/providers/openai.png', color: '#10A37F', textIcon: 'OA', desc: 'GPT-5, o3, o4-mini', prefix: 'openai', category: 'apikey' },
  { type: 'gemini-api', label: 'Gemini', icon: '/providers/gemini.png', color: '#4285F4', textIcon: 'GE', desc: 'Gemini 2.5 Pro/Flash', prefix: 'gemini', category: 'apikey' },
  { type: 'generic-openai', label: 'DeepSeek', icon: '/providers/deepseek.png', color: '#4D6BFE', textIcon: 'DS', desc: 'DeepSeek Chat/Coder/Reasoner', defaultBaseUrl: 'https://api.deepseek.com', prefix: 'deepseek', category: 'apikey' },
  { type: 'generic-openai', label: 'Groq', icon: '/providers/groq.png', color: '#F55036', textIcon: 'GQ', desc: 'Llama, Mixtral via Groq', defaultBaseUrl: 'https://api.groq.com/openai', providerSubtype: 'groq', prefix: 'groq', category: 'apikey' },
  { type: 'generic-openai', label: 'xAI (Grok)', icon: '/providers/xai.png', color: '#1DA1F2', textIcon: 'XA', descKey: 'grokModels', defaultBaseUrl: 'https://api.x.ai', providerSubtype: 'xai', prefix: 'xai', category: 'apikey' },
  { type: 'generic-openai', label: 'Mistral', icon: '/providers/mistral.png', color: '#FF7000', textIcon: 'MI', desc: 'Mistral, Codestral', defaultBaseUrl: 'https://api.mistral.ai', providerSubtype: 'mistral', prefix: 'mistral', category: 'apikey' },
  { type: 'generic-openai', label: 'OpenRouter', icon: '/providers/openrouter.png', color: '#F97316', textIcon: 'OR', descKey: 'multiProviderGateway', defaultBaseUrl: 'https://openrouter.ai/api', providerSubtype: 'openrouter', prefix: 'openrouter', category: 'apikey' },
  { type: 'generic-openai', label: 'Together AI', icon: '/providers/together.png', color: '#0F6FFF', textIcon: 'TG', desc: 'Llama, Mixtral via Together', defaultBaseUrl: 'https://api.together.xyz', providerSubtype: 'together', prefix: 'together', category: 'apikey' },
  { type: 'generic-openai', label: 'Fireworks AI', icon: '/providers/fireworks.png', color: '#7B2EF2', textIcon: 'FW', descKey: 'fastInference', defaultBaseUrl: 'https://api.fireworks.ai/inference', providerSubtype: 'fireworks', prefix: 'fireworks', category: 'apikey' },
  { type: 'generic-openai', label: 'Cerebras', icon: '/providers/cerebras.png', color: '#FF4F00', textIcon: 'CB', descKey: 'ultraFastInference', defaultBaseUrl: 'https://api.cerebras.ai', providerSubtype: 'cerebras', prefix: 'cerebras', category: 'apikey' },
  { type: 'generic-openai', label: 'Perplexity', icon: '/providers/perplexity.png', color: '#20808D', textIcon: 'PP', descKey: 'searchAugmentedAI', defaultBaseUrl: 'https://api.perplexity.ai', providerSubtype: 'perplexity', prefix: 'perplexity', category: 'apikey' },
  { type: 'generic-openai', label: 'NVIDIA NIM', icon: '/providers/nvidia.png', color: '#76B900', textIcon: 'NV', descKey: 'nvidiaInference', defaultBaseUrl: 'https://integrate.api.nvidia.com', providerSubtype: 'nvidia', prefix: 'nvidia', category: 'apikey' },
  { type: 'generic-openai', label: 'Cohere', icon: '/providers/cohere.png', color: '#39594D', textIcon: 'CO', descKey: 'commandModels', defaultBaseUrl: 'https://api.cohere.com', providerSubtype: 'cohere', prefix: 'cohere', category: 'apikey' },
  { type: 'generic-openai', label: 'Ollama (Local)', icon: null, color: '#6B7280', textIcon: 'OL', descKey: 'localModelsViaOllama', defaultBaseUrl: 'http://localhost:11434', providerSubtype: 'ollama', prefix: 'ollama', category: 'apikey' },
  { type: 'generic-openai', label: 'Custom Endpoint', icon: null, color: '#6B7280', textIcon: '?', descKey: 'anyOpenAICompatibleAPI', prefix: 'generic', category: 'apikey' },
]

const knownSubtypes = new Set(apikeyCatalog.map(c => c.providerSubtype).filter(Boolean))

const categories = [
  { key: 'cli', label: 'cliTools', descKey: 'detectedFromLocalMachine', catalog: cliCatalog },
  { key: 'oauth', label: 'oauthProviders', descKey: 'connectViaSubscriptionTokens', catalog: oauthCatalog },
  { key: 'apikey', label: 'apiKeyProviders', descKey: 'connectViaAPIKey', catalog: apikeyCatalog },
]

const filters = [
  { key: 'all', label: 'allProviders' }, { key: 'configured', label: 'configured' }, ...categories
]
const configured = c => c.category === 'cli' ? getCliStatus(c).detected : accountsForCatalog(c).length > 0
const visible = computed(() => {
  const term = query.value.trim().toLowerCase()
  return categories.flatMap(cat => {
    if (!['all', 'configured', cat.key].includes(filter.value)) return []
    const catalog = cat.catalog.filter(c =>
      (filter.value !== 'configured' || configured(c)) &&
      [c.label, c.prefix, ...accountsForCatalog(c).map(a => a.label)].some(v => v?.toLowerCase().includes(term)))
    catalog.sort((a, b) => Number(configured(b)) - Number(configured(a)))
    return catalog.length ? [{ ...cat, catalog }] : []
  })
})

function accountsForCatalog(catalogItem) {
  return accounts.value.filter(a => {
    // CLI section: no accounts shown (they're auto-detected)
    if (catalogItem.category === 'cli') return false
    // OAuth section: only show oauth accounts for this provider type
    if (catalogItem.category === 'oauth') {
      return a.provider_type === catalogItem.type && a.auth_mode === 'oauth'
    }
    // API Key section
    if (catalogItem.providerSubtype) {
      return a.provider_type === catalogItem.type && a.metadata?.provider_subtype === catalogItem.providerSubtype
    }
    if (catalogItem.type === 'generic-openai' && !catalogItem.providerSubtype) {
      return a.provider_type === 'generic-openai' && !knownSubtypes.has(a.metadata?.provider_subtype)
    }
    // For apikey category, only show apikey accounts
    if (catalogItem.category === 'apikey') {
      return a.provider_type === catalogItem.type && a.auth_mode !== 'oauth'
    }
    return a.provider_type === catalogItem.type
  })
}

function onImgError(key) {
  imgErrors.value[key] = true
}

// Provider stats: connected / errors
function getProviderStats(catalogItem) {
  const accts = accountsForCatalog(catalogItem)
  const connected = accts.filter(a => a.is_active && !isExpired(a) && !isCooldown(a)).length
  const errors = accts.filter(a => a.last_error || isExpired(a) || isCooldown(a)).length
  return { connected, errors, total: accts.length }
}

// CLI status from backend provider statuses
function getCliStatus(catalogItem) {
  const status = providerStatuses.value.find(s => s.type === catalogItem.type)
  if (!status) return { detected: false }
  return { detected: status.available || false, version: status.version || '' }
}

// --- Actions ---

async function load() {
  try { accounts.value = await api.listAccounts() } catch (e) { notify(serverMessage(e.message), true) }
  try { providerStatuses.value = await api.getProviderStatuses() } catch {}
  loading.value = false
}

function openAddForm(catalogItem) {
  adding.value = catalogItem
  addForm.value = {
    label: '',
    api_key: '',
    base_url: catalogItem.defaultBaseUrl || '',
    metadata: catalogItem.providerSubtype ? { provider_subtype: catalogItem.providerSubtype } : {},
  }
  oauthState.value = null
  oauthCallbackUrl.value = ''
}

function closeAddForm() {
  adding.value = null
  addForm.value.api_key = ''
  oauthState.value = null
}

async function createApiKeyAccount() {
  if (!addForm.value.api_key && addProviderType.value !== 'generic-openai') return
  const data = {
    provider_type: addProviderType.value,
    label: addForm.value.label || 'Account',
    api_key: addForm.value.api_key,
    auth_mode: 'apikey',
  }
  if (addForm.value.base_url || Object.keys(addForm.value.metadata).length > 0) {
    data.metadata = { ...addForm.value.metadata }
    if (addForm.value.base_url) data.metadata.base_url = addForm.value.base_url
  }
  await api.createAccount(data)
  closeAddForm()
  await load()
}

async function startOAuthFlow() {
  oauthState.value = { waiting: true, error: null }
  try {
    const result = await api.startOAuth(addProviderType.value)
    if (!result.auth_url) {
      oauthState.value = { error: t('backendDidNotReturnAuthUrl'), waiting: false }
      return
    }
    oauthState.value = { flowId: result.flow_id, authUrl: result.auth_url, waiting: false, error: null, polling: false }
  } catch (e) {
    const msg = e instanceof Error ? serverMessage(e.message) : (typeof e === 'string' ? e : JSON.stringify(e))
    oauthState.value = { error: msg, waiting: false }
  }
}

async function waitForCallback() {
  if (!oauthState.value?.flowId) return
  oauthState.value.polling = true
  oauthState.value.error = null
  try {
    const account = await api.completeOAuth(oauthState.value.flowId, addProviderType.value, null, addForm.value.label)
    if (account.error) {
      oauthState.value.error = account.error
      oauthState.value.polling = false
      return
    }
    closeAddForm()
    await load()
  } catch (e) {
    const msg = e instanceof Error ? serverMessage(e.message) : String(e)
    oauthState.value.error = msg
    oauthState.value.polling = false
  }
}

async function submitCallbackUrl() {
  if (!oauthCallbackUrl.value || !oauthState.value?.flowId) return
  oauthState.value.polling = true
  oauthState.value.error = null
  try {
    const account = await api.completeOAuth(oauthState.value.flowId, addProviderType.value, oauthCallbackUrl.value, addForm.value.label)
    if (account.error) {
      oauthState.value.error = account.error
      oauthState.value.polling = false
      return
    }
    closeAddForm()
    await load()
  } catch (e) {
    const msg = e instanceof Error ? serverMessage(e.message) : String(e)
    oauthState.value.error = msg
    oauthState.value.polling = false
  }
}

async function toggleAccount(a) {
  await api.updateAccount(a.id, { is_active: !a.is_active })
  await load()
}

async function refreshAccountToken(a) {
  await api.refreshAccount(a.id)
  await load()
}

async function deleteAccount(a) {
  if (!await ask(t('deleteAccountName', { name: a.label }))) return
  await api.deleteAccount(a.id)
  await load()
}

async function doTestAccount(a) {
  testingAccount.value = a.id
  testResults.value[a.id] = null
  try {
    const result = await api.testAccount(a.id)
    testResults.value[a.id] = result
  } catch (e) {
    testResults.value[a.id] = { valid: false, error: serverMessage(e.message) || t('testFailed') }
  }
  testingAccount.value = ''
  await load() // Refresh to pick up any status changes
}

function formatExpiry(expiresAt) {
  if (!expiresAt) return ''
  const d = new Date(expiresAt)
  if (d.getFullYear() < 2000) return ''
  const now = new Date()
  const diff = d - now
  if (diff < 0) return t('expired')
  if (diff < 3600000) return `${Math.round(diff / 60000)}min`
  if (diff < 86400000) return `${Math.round(diff / 3600000)}h`
  return `${Math.round(diff / 86400000)}d`
}

function isExpired(a) {
  if (!a.expires_at) return false
  const d = new Date(a.expires_at)
  return d.getFullYear() > 2000 && d < new Date()
}

function isCooldown(a) {
  if (!a.cooldown_until) return false
  return new Date(a.cooldown_until) > new Date()
}

function statusBadge(a) {
  const light = props.theme === 'light'
  if (!a.is_active) return { text: t('paused'), cls: light ? 'bg-gray-100 text-gray-500' : 'bg-gray-500/10 text-gray-500' }
  if (isExpired(a)) return { text: t('expired'), cls: light ? 'bg-red-100 text-red-700' : 'bg-red-400/10 text-red-400' }
  if (isCooldown(a)) return { text: t('cooling'), cls: light ? 'bg-yellow-100 text-yellow-700' : 'bg-yellow-400/10 text-yellow-400' }
  return { text: t('active'), cls: light ? 'bg-green-100 text-green-700' : 'bg-green-400/10 text-green-400' }
}

const matchingModels = computed(() => {
  const term = modelQuery.value.trim().toLowerCase()
  return (providerModels.value[browsing.value?.prefix] || []).filter(m =>
    m.id.toLowerCase().includes(term) || m.name?.toLowerCase().includes(term))
})
async function showModels(c) {
  browsing.value = c
  modelQuery.value = ''
  modelFailure.value = false
  if (providerModels.value[c.prefix]) return
  try {
    const { models } = await api.getProviderModels(c.type)
    providerModels.value[c.prefix] = (models || []).filter(m => m.id.startsWith(c.prefix + '/'))
  } catch {
    if (browsing.value?.prefix === c.prefix) modelFailure.value = true
  }
}

function openEditAccount(a) {
  editAccount.value = a
  editForm.value = { label: a.label || '', priority: a.priority || 0 }
}

function closeEditAccount() {
  editAccount.value = null
}

async function saveEditAccount() {
  if (!editAccount.value) return
  try {
    await api.updateAccount(editAccount.value.id, {
      label: editForm.value.label,
      priority: editForm.value.priority,
    })
    closeEditAccount()
    await load()
  } catch (e) {
    console.error(e)
  }
}

async function testEditAccount() {
  if (!editAccount.value) return
  await doTestAccount(editAccount.value)
}

onMounted(load)
</script>

<template>
  <div>
    <PageHeader :title="t('providers')" :description="t('manageAIProvidersAndConnectedAccounts')" />

    <div v-if="loading" class="text-gray-500 text-center py-8">{{ t('loading') }}</div>

    <template v-else>
      <div class="flex flex-wrap items-center gap-3 mb-6">
        <input class="field grow sm:max-w-xs" type="search" v-model="query" :placeholder="t('findProvider')" :aria-label="t('findProvider')" />
        <div class="flex flex-wrap gap-1">
          <button v-for="f in filters" :key="f.key" class="btn" :class="{primary: filter === f.key}"
                  :aria-pressed="filter === f.key" @click="filter = f.key">{{ t(f.label) }}</button>
        </div>
      </div>
      <p v-if="!visible.length" class="muted dashboard-card p-5">{{ t('noMatch') }}</p>
      <div v-for="cat in visible" :key="cat.key" class="mb-8">
        <div class="flex items-center gap-2 mb-3">
          <h3 class="text-lg font-semibold text-[var(--cp-text)]">{{ t(cat.label) }}</h3>
          <span class="text-xs text-[var(--muted)]">{{ t(cat.descKey) }}</span>
        </div>
        <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-3">
          <div v-for="c in cat.catalog" :key="cat.key + '-' + c.prefix"
               class="dashboard-card p-4 flex flex-col">
            <!-- Card header -->
            <div class="flex items-center gap-3">
              <div class="w-10 h-10 rounded-lg flex items-center justify-center shrink-0 overflow-hidden "
                   :style="{ backgroundColor: c.color + '15' }">
                <img v-if="c.icon && !imgErrors[c.prefix]"
                     :src="c.icon" :alt="c.label"
                     class="w-7 h-7 object-contain rounded"
                     @error="onImgError(c.prefix)" />
                <span v-else class="text-sm font-bold" :style="{ color: c.color }">{{ c.textIcon }}</span>
              </div>
              <div class="flex-1 min-w-0 ">
                <div class="flex items-center gap-2">
                  <p class="text-sm font-semibold text-[var(--cp-text)]">{{ c.label }}</p>
                </div>
                <div class="flex items-center gap-1.5 mt-0.5">
                  <!-- CLI: show detected / not detected -->
                  <template v-if="cat.key === 'cli'">
                    <span v-if="getCliStatus(c).detected"
                          class="text-[11px] px-1.5 py-0.5 rounded-full font-medium"
                          :class="props.theme === 'light' ? 'bg-green-100 text-green-700' : 'bg-green-400/10 text-green-400'">
                      {{ t('detected') }}{{ getCliStatus(c).version ? ' (' + getCliStatus(c).version + ')' : '' }}
                    </span>
                    <span v-else
                          class="text-[11px] text-[var(--muted)]">{{ t('notDetected') }}</span>
                  </template>
                  <!-- OAuth / API Key: show connected accounts -->
                  <template v-else>
                    <template v-if="getProviderStats(c).connected > 0">
                      <span class="text-[11px] px-1.5 py-0.5 rounded-full font-medium"
                            :class="props.theme === 'light' ? 'bg-green-100 text-green-700' : 'bg-green-400/10 text-green-400'">
                        {{ getProviderStats(c).connected }} {{ t('connected') }}
                      </span>
                    </template>
                    <template v-if="getProviderStats(c).errors > 0">
                      <span class="text-[11px] px-1.5 py-0.5 rounded-full font-medium"
                            :class="props.theme === 'light' ? 'bg-red-100 text-red-700' : 'bg-red-400/10 text-red-400'">
                        {{ getProviderStats(c).errors }} {{ t('error') }}
                      </span>
                    </template>
                    <span v-if="getProviderStats(c).total === 0"
                          class="text-[11px] text-[var(--muted)]">{{ c.descKey ? t(c.descKey) : c.desc }}</span>
                  </template>
                </div>
              </div>
              <!-- Add button: only for OAuth and API Key sections -->
              <button v-if="cat.key !== 'cli'"
                      @click.stop="openAddForm(c)"
                      class="text-xs px-2.5 py-1 rounded-lg font-medium transition-colors shrink-0"
                      :class="props.theme === 'light'
                        ? 'text-blue-600 hover:bg-blue-50'
                        : 'text-blue-400 hover:bg-blue-500/10'">
                {{ t('add') }}
              </button>
            </div>

            <!-- Connected accounts inline (not for CLI) -->
            <div v-if="cat.key !== 'cli' && accountsForCatalog(c).length > 0" class="mt-3 pt-3 border-t space-y-1.5 border-[var(--line)]">
              <div v-for="a in accountsForCatalog(c)" :key="a.id"
                   class="flex items-center justify-between gap-2 px-2 py-1.5 rounded-lg transition-colors cursor-pointer"
                   :class="props.theme === 'light' ? 'hover:bg-gray-50' : 'hover:bg-zinc-900/50'"
                   @click="openEditAccount(a)">
                <div class="min-w-0 flex-1">
                  <div class="flex items-center gap-1.5">
                    <span class="text-xs font-medium truncate text-[var(--muted)]">{{ a.label || t('unnamed') }}</span>
                    <span :class="statusBadge(a).cls" class="text-[9px] px-1.5 py-0.5 rounded-full font-medium whitespace-nowrap">
                      {{ statusBadge(a).text }}
                    </span>
                    <span v-if="a.priority > 0" class="text-[9px] px-1.5 py-0.5 rounded-full font-medium whitespace-nowrap"
                          :class="props.theme === 'light' ? 'bg-blue-100 text-blue-700' : 'bg-blue-500/10 text-blue-400'">
                      P{{ a.priority }}
                    </span>
                  </div>
                  <!-- Test result -->
                  <div v-if="testResults[a.id]" class="mt-0.5">
                    <span v-if="testResults[a.id].valid"
                          class="text-[11px] font-medium" :class="props.theme === 'light' ? 'text-green-700' : 'text-green-400'">
                      {{ t('connectedLabel') }}{{ testResults[a.id].latency_ms }}ms)
                    </span>
                    <span v-else
                          class="text-[11px] font-medium" :class="props.theme === 'light' ? 'text-red-600' : 'text-red-400'" :title="testResults[a.id].error">
                      &#10007; {{ testResults[a.id].error }}
                    </span>
                  </div>
                  <div v-else-if="a.last_error" class="mt-0.5">
                    <span class="text-[11px] truncate block max-w-[200px]"
                          :class="props.theme === 'light' ? 'text-red-500' : 'text-red-400/70'" :title="a.last_error">{{ a.last_error }}</span>
                  </div>
                </div>
                <div class="flex items-center gap-1 shrink-0" @click.stop>
                  <button @click="toggleAccount(a)"
                          class="text-[11px] px-1.5 py-0.5 rounded transition-colors"
                          :class="props.theme === 'light' ? 'text-gray-400 hover:text-gray-700 hover:bg-gray-100' : 'text-gray-500 hover:text-white hover:bg-zinc-900'">
                    {{ a.is_active ? t('pause') : t('on') }}
                  </button>
                  <button @click="deleteAccount(a)"
                          class="text-[11px] px-1 py-0.5 rounded transition-colors"
                          :class="props.theme === 'light' ? 'text-gray-400 hover:text-red-500 hover:bg-gray-100' : 'text-gray-500 hover:text-red-400 hover:bg-zinc-900'">
                    &#10005;
                  </button>
                </div>
              </div>
            </div>

            <div class="mt-auto pt-3">
              <button class="text-xs font-medium text-[var(--accent)] hover:underline" @click="showModels(c)">{{ t('browseModels') }} →</button>
            </div>
          </div>
        </div>
      </div>
      <AppDialog v-if="browsing" wide :title="browsing.label + ' · ' + t('models')" @close="browsing = null">
        <p class="muted mb-3">{{ t(browsing.category === 'cli' ? 'cliVerify' : 'catalogHint') }}</p>
        <p v-if="modelFailure" role="alert">{{ t('couldNotLoadProviderModels') }} <button class="btn" @click="showModels(browsing)">{{ t('retry') }}</button></p>
        <p v-else-if="!providerModels[browsing.prefix]">{{ t('loadingModels') }}</p>
        <p v-else-if="!providerModels[browsing.prefix].length">{{ t('noModelsRegistered') }}</p>
        <template v-else>
          <input v-model="modelQuery" type="search" class="field w-full" :placeholder="t('searchModels')" :aria-label="t('searchModelsLabel')" />
          <p v-if="!matchingModels.length" class="muted mt-3">{{ t('noMatch') }}</p>
          <div v-for="m in matchingModels" :key="m.id" class="flex flex-wrap gap-2 items-center py-3 border-b border-[var(--line)]">
            <code class="text-xs grow basis-48">{{ m.id }}</code>
            <button class="btn" @click="copyText(m.id)">{{ t('copy') }}</button>
            <ModelLink v-if="configured(browsing)" :model="m.id" />
          </div>
        </template>
      </AppDialog>

      <AppDialog v-if="adding" wide :title="t('addAccount') + ' ' + adding.label" @close="closeAddForm">
        <div v-if="adding.category === 'apikey'" class="space-y-3">
          <div>
            <label class="block text-xs mb-1 text-[var(--muted)]">{{ t('label') }}</label>
            <input v-model="addForm.label" :placeholder="t('eGProductionTest')"
                   class="w-full field" />
          </div>
          <div>
            <label class="block text-xs mb-1 text-[var(--muted)]">API Key</label>
            <input v-model="addForm.api_key" type="password" placeholder="sk-..."
                   class="w-full font-mono field" />
          </div>
          <div v-if="addProviderType === 'generic-openai'">
            <label class="block text-xs mb-1 text-[var(--muted)]">Base URL</label>
            <input v-model="addForm.base_url" placeholder="https://api.example.com"
                   class="w-full font-mono field" />
          </div>
          <button @click="createApiKeyAccount"
                  class="btn primary">
            {{ t('createAccount') }}
          </button>
        </div>

        <!-- OAuth Flow -->
        <div v-if="adding.category === 'oauth'" class="space-y-3">
          <div v-if="!oauthState" class="space-y-3">
            <div>
              <label class="block text-xs mb-1 text-[var(--muted)]">{{ t('labelOptional') }}</label>
              <input v-model="addForm.label" :placeholder="t('eGPersonalProduction')"
                     class="w-full field" />
            </div>
            <p class="text-sm text-[var(--muted)]">
              {{ t('clickToAuthenticateViaOAuthA') }}
            </p>
            <button @click="startOAuthFlow"
                    class="btn primary">
              {{ t('connectVia') }} {{ adding.label }}
            </button>
          </div>

          <div v-else-if="oauthState.waiting" class="text-sm text-[var(--muted)]">
            {{ t('startingOAuthFlow') }}
          </div>

          <div v-else-if="oauthState.authUrl && !oauthState.polling">
            <div class="border rounded-lg p-4 mb-4"
                 :class="props.theme === 'light' ? 'bg-gray-50 border-gray-200' : 'bg-zinc-950 border-zinc-800'">
              <p class="text-sm mb-2 text-[var(--muted)]">{{ t('clickTheLinkToAuthenticate') }}</p>
              <a :href="oauthState.authUrl" target="_blank" rel="noopener"
                 class="text-blue-400 hover:text-blue-300 text-sm underline break-all">{{ t('openLoginPage') }}</a>
              <button @click="copyText(oauthState.authUrl)"
                      class="text-xs ml-3" :class="props.theme === 'light' ? 'text-gray-400 hover:text-gray-600' : 'text-gray-500 hover:text-gray-300'">
                {{ t('copyURLLabel') }}
              </button>
            </div>

            <p class="text-xs mb-3 text-[var(--muted)]">{{ t('afterAuthenticatingChooseAnOption') }}</p>

            <div class="space-y-3">
              <button @click="waitForCallback"
                      class="w-full btn primary">
                {{ t('waitForAutomaticCallback') }}
              </button>
              <div class="flex items-center gap-3">
                <div class="flex-1 border-t border-[var(--line)]"></div>
                <span class="text-xs text-[var(--muted)]">{{ t('or') }}</span>
                <div class="flex-1 border-t border-[var(--line)]"></div>
              </div>
              <div>
                <label class="block text-xs mb-1 text-[var(--muted)]">
                  {{ t('pasteCallbackURLFromAddressBar') }}
                </label>
                <div class="flex gap-2">
                  <input v-model="oauthCallbackUrl" placeholder="http://localhost:.../callback?code=..."
                         class="flex-1 font-mono field" />
                  <button @click="submitCallbackUrl" :disabled="!oauthCallbackUrl"
                          class="px-4 py-2 rounded-lg text-sm font-medium transition-colors disabled:opacity-50"
                          :class="props.theme === 'light' ? 'bg-gray-200 hover:bg-gray-300 text-gray-700' : 'bg-zinc-800 hover:bg-zinc-700 text-white'">
                    {{ t('submit') }}
                  </button>
                </div>
              </div>
            </div>
          </div>

          <div v-else-if="oauthState.polling" class="flex items-center gap-3">
            <div class="w-4 h-4 border-2 border-blue-400 border-t-transparent rounded-full animate-spin"></div>
            <span class="text-sm text-[var(--muted)]">{{ t('waitingForAuthentication') }}</span>
          </div>

          <div v-if="oauthState?.error" class="bg-red-500/10 border border-red-500/20 rounded-lg p-3 mt-3">
            <p class="text-red-400 text-sm">{{ oauthState.error }}</p>
            <button @click="oauthState = null" class="text-red-400 hover:text-red-300 text-xs mt-1 underline">{{ t('tryAgain') }}</button>
          </div>
        </div>
      </AppDialog>
      <AppDialog v-if="editAccount" :title="t('editConnection')" @close="closeEditAccount">
        <div class="space-y-4">
          <!-- Name -->
          <div>
            <label class="block text-xs font-medium mb-1.5 text-[var(--muted)]">{{ t('name') }}</label>
            <input v-model="editForm.label" :placeholder="t('accountName')"
                   class="w-full field" />
          </div>

          <!-- Priority -->
          <div>
            <label class="block text-xs font-medium mb-1.5 text-[var(--muted)]">{{ t('priority') }}</label>
            <input v-model.number="editForm.priority" type="number" min="0" max="99"
                   class="w-full field" />
            <p class="text-[11px] mt-1 text-[var(--muted)]">
              {{ t('lowerNumberHigherPriorityAccountsWith') }}
            </p>
          </div>

          <!-- Test Connection -->
          <button @click.stop="testEditAccount"
                  :disabled="testingAccount === editAccount.id"
                  class="w-full border rounded-lg px-3 py-2 text-sm font-medium transition-colors"
                  :class="testingAccount === editAccount.id
                    ? 'opacity-50 cursor-wait'
                    : props.theme === 'light'
                      ? 'border-gray-200 text-gray-700 hover:bg-gray-50'
                      : 'border-zinc-800 text-gray-300 hover:bg-zinc-800'">
            {{ testingAccount === editAccount.id ? t('testingLabel') : t('testConnectionLabel') }}
          </button>
          <!-- Test result inside dialog -->
          <div v-if="testResults[editAccount.id]" class="rounded-lg p-2.5 text-xs"
               :class="testResults[editAccount.id].valid
                 ? (props.theme === 'light' ? 'bg-green-50 text-green-700' : 'bg-green-500/10 text-green-400')
                 : (props.theme === 'light' ? 'bg-red-50 text-red-600' : 'bg-red-500/10 text-red-400')">
            <template v-if="testResults[editAccount.id].valid">
              {{ t('connectedLabel') }}{{ testResults[editAccount.id].latency_ms }}ms)
            </template>
            <template v-else>
              &#10007; {{ testResults[editAccount.id].error }}
            </template>
          </div>

          <!-- Actions -->
          <div class="flex items-center gap-3 pt-1">
            <button @click="saveEditAccount"
                    class="btn primary">
              {{ t('save') }}
            </button>
            <button @click="closeEditAccount"
                    class="text-sm" :class="props.theme === 'light' ? 'text-gray-500 hover:text-gray-700' : 'text-gray-400 hover:text-white'">
              {{ t('cancel') }}
            </button>
          </div>
        </div>
      </AppDialog>
    </template>
  </div>
</template>
