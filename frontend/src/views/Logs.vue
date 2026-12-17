<script setup>
import { timeAgo, fmtNum } from '../i18n/format.js'
import { ref, computed, watch } from 'vue'
import { modes } from '../tunnels.js'
import { serverMessage } from '../i18n/messages.js'
import { useRoute } from 'vue-router'
import { api } from '../api.js'
import PageHeader from '../components/PageHeader.vue'
import { useI18n } from 'vue-i18n'

const { t, locale } = useI18n()
const route = useRoute()
const tunnel = computed(() => route.query.tab === 'tunnel')
const events = ref([])
const error = ref('')
const providerNames = Object.fromEntries(modes.map(({ id, name }) => [id, name]))
function eventColor(kind) {
  if (['online', 'verified', 'recovered'].includes(kind)) return 'text-emerald-500'
  if (['error', 'rate_limited', 'disconnected', 'publicFailed', 'localFailed', 'warning'].includes(kind)) return 'text-amber-500'
  return ''
}
let fetching = false
async function refreshTunnel() {
  if (fetching) return
  fetching = true
  try {
    events.value = await api.tunnelLogs() || []
    error.value = ''
  } catch (e) {
    error.value = serverMessage(e.message)
  } finally { fetching = false }
}

const props = defineProps({ theme: String })

const logs = ref([])
const total = ref(0)
const loading = ref(true)
const page = ref(0)
const limit = 50

async function load() {
  loading.value = true
  const res = await api.listLogs(limit, page.value * limit)
  logs.value = res.data || []
  total.value = res.total || 0
  loading.value = false
}

function nextPage() {
  if ((page.value + 1) * limit < total.value) {
    page.value++
    load()
  }
}

function prevPage() {
  if (page.value > 0) {
    page.value--
    load()
  }
}

function formatDuration(ms) {
  if (!ms) return '-'
  if (ms < 1000) return ms + 'ms'
  return (ms / 1000).toFixed(1) + 's'
}

function effortBadge(effort) {
  const light = props.theme === 'light'
  switch (effort) {
    case 'high': return { text: 'MAX', cls: light ? 'bg-red-100 text-red-700' : 'bg-red-400/10 text-red-400' }
    case 'medium': return { text: 'MED', cls: light ? 'bg-yellow-100 text-yellow-700' : 'bg-yellow-400/10 text-yellow-400' }
    case 'low': return { text: 'LOW', cls: light ? 'bg-green-100 text-green-700' : 'bg-green-400/10 text-green-400' }
    default: return { text: '-', cls: 'text-gray-600' }
  }
}

watch(tunnel, (active, _, onCleanup) => {
  if (!active) return load()
  refreshTunnel()
  const timer = setInterval(() => { if (!document.hidden) refreshTunnel() }, 5000)
  onCleanup(() => clearInterval(timer))
}, { immediate: true })
</script>

<template>
  <div>
    <PageHeader :title="t(tunnel ? 'tunnelLogs' : 'requestLogs')" :description="t(tunnel ? 'tunnelHistory' : 'detailedHistoryOfAllRequests')">
      <button @click="tunnel ? refreshTunnel() : load()"
              class="px-3 py-1.5 rounded-lg text-xs font-medium transition-colors"
              :class="props.theme === 'light'
                ? 'bg-gray-100 hover:bg-gray-200 text-gray-600'
                : 'bg-zinc-900 hover:bg-zinc-800 text-gray-300'">
        {{ t('refresh') }}
      </button>
    </PageHeader>

    <nav class="flex gap-1 mb-4 text-sm font-medium">
      <router-link v-for="item in [false, true]" :key="String(item)" :to="item ? '/logs?tab=tunnel' : '/logs'"
        class="px-3 py-2 rounded-lg" :class="tunnel === item ? 'bg-blue-500/10 text-blue-500' : 'opacity-70'">
        {{ t(item ? 'tunnelLogs' : 'requestLogs') }}
      </router-link>
    </nav>
    <section v-if="tunnel" class="dashboard-card overflow-x-auto">
      <p v-if="error" class="p-4 text-red-500" role="alert">{{ error }}</p>
      <p v-else-if="!events.length" class="text-center opacity-60 p-8 text-sm">{{ t('noLogsRecorded') }}</p>
      <div v-for="item in events" :key="item.at" class="grid gap-2 sm:grid-cols-[12rem_10rem_1fr] items-baseline border-b last:border-0 border-gray-500/15 px-4 py-3 text-sm">
        <time class="opacity-70 text-xs tabular-nums">{{ new Date(item.at).toLocaleString(locale) }}</time>
        <span>{{ providerNames[item.mode] || item.mode }}</span>
        <div class="flex flex-wrap gap-2 items-baseline">
          <strong class="font-medium" :class="eventColor(item.kind)">{{ t(`tunnelEvent_${item.kind}`) }}</strong>
          <span class="text-xs opacity-75 break-words">{{ serverMessage(item.detail) }}</span>
        </div>
      </div>
    </section>
    <div v-else class="dashboard-card overflow-x-auto">
      <table class="w-full text-sm">
        <thead>
          <tr class="border-b border-gray-500/15">
            <th class="text-left px-4 py-3 text-xs uppercase tracking-wider font-medium"
                :class="props.theme === 'light' ? 'text-gray-400' : 'text-gray-500'">{{ t('modelLabelTitle') }}</th>
            <th class="text-left px-4 py-3 text-xs uppercase tracking-wider font-medium"
                :class="props.theme === 'light' ? 'text-gray-400' : 'text-gray-500'">{{ t('effort') }}</th>
            <th class="text-right px-4 py-3 text-xs uppercase tracking-wider font-medium"
                :class="props.theme === 'light' ? 'text-gray-400' : 'text-gray-500'">{{ t('in') }}</th>
            <th class="text-right px-4 py-3 text-xs uppercase tracking-wider font-medium"
                :class="props.theme === 'light' ? 'text-gray-400' : 'text-gray-500'">{{ t('out') }}</th>
            <th class="text-right px-4 py-3 text-xs uppercase tracking-wider font-medium"
                :class="props.theme === 'light' ? 'text-gray-400' : 'text-gray-500'">{{ t('duration') }}</th>
            <th class="text-right px-4 py-3 text-xs uppercase tracking-wider font-medium whitespace-nowrap opacity-60" :title="t('serverTimingHint')">{{ t('firstText') }}</th>
            <th class="text-left px-4 py-3 text-xs uppercase tracking-wider font-medium"
                :class="props.theme === 'light' ? 'text-gray-400' : 'text-gray-500'">{{ t('key') }}</th>
            <th class="text-right px-4 py-3 text-xs uppercase tracking-wider font-medium"
                :class="props.theme === 'light' ? 'text-gray-400' : 'text-gray-500'">{{ t('when') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="loading">
            <td colspan="8" class="px-4 py-8 text-center text-xs"
                :class="props.theme === 'light' ? 'text-gray-400' : 'text-gray-500'">{{ t('loading') }}</td>
          </tr>
          <tr v-else-if="logs.length === 0">
            <td colspan="8" class="px-4 py-8 text-center text-xs"
                :class="props.theme === 'light' ? 'text-gray-400' : 'text-gray-500'">{{ t('noLogsRecorded') }}</td>
          </tr>
          <tr v-for="log in logs" :key="log.id"
              class="border-b last:border-0 border-gray-500/15 transition-colors hover:bg-gray-500/5">
            <td class="px-4 py-2.5">
              <span class="font-mono text-xs" :class="props.theme === 'light' ? 'text-gray-800' : 'text-white'">{{ log.model }}</span>
            </td>
            <td class="px-4 py-2.5">
              <span :class="effortBadge(log.effort).cls"
                    class="text-xs px-1.5 py-0.5 rounded font-mono">
                {{ effortBadge(log.effort).text }}
              </span>
            </td>
            <td class="px-4 py-2.5 text-right">
              <span class="text-blue-400 text-xs font-mono">{{ fmtNum(log.input_tokens) }}</span>
            </td>
            <td class="px-4 py-2.5 text-right">
              <span class="text-green-400 text-xs font-mono">{{ fmtNum(log.output_tokens) }}</span>
            </td>
            <td class="px-4 py-2.5 text-right text-xs font-mono"
                :class="props.theme === 'light' ? 'text-gray-500' : 'text-gray-400'">{{ formatDuration(log.duration_ms) }}</td>
            <td class="px-4 py-2.5 text-right text-xs whitespace-nowrap tabular-nums" :title="t('serverTimingHint')">
              <template v-if="log.worker">
                <span class="text-blue-400">{{ formatDuration(log.first_text_ms) }}</span>
                <div class="opacity-70">{{ t(log.worker === 'reused' ? 'workerReused' : 'workerNew') }} · {{ log.acquire_ms }}ms</div>
              </template>
              <span v-else class="opacity-50">—</span>
            </td>
            <td class="px-4 py-2.5">
              <span class="text-xs truncate block max-w-[100px]"
                    :class="props.theme === 'light' ? 'text-gray-400' : 'text-gray-500'">
                {{ log.api_key_name || '-' }}
              </span>
            </td>
            <td class="px-4 py-2.5 text-right text-xs"
                :class="props.theme === 'light' ? 'text-gray-400' : 'text-gray-500'">{{ timeAgo(log.created_at) }}</td>
          </tr>
        </tbody>
      </table>

      <!-- Pagination -->
      <div v-if="total > limit" class="flex items-center justify-between px-4 py-3 border-t border-gray-500/15">
        <span class="text-xs" :class="props.theme === 'light' ? 'text-gray-400' : 'text-gray-500'">
          {{ page * limit + 1 }}-{{ Math.min((page + 1) * limit, total) }} {{ t('of') }} {{ fmtNum(total) }}
        </span>
        <div class="flex gap-1">
          <button @click="prevPage" :disabled="page === 0"
                  class="px-3 py-1 rounded text-xs disabled:opacity-30 transition-colors"
                  :class="props.theme === 'light'
                    ? 'bg-gray-100 text-gray-500 hover:text-gray-700'
                    : 'bg-zinc-900 text-gray-400 hover:text-white'">
            {{ t('previous') }}
          </button>
          <button @click="nextPage" :disabled="(page + 1) * limit >= total"
                  class="px-3 py-1 rounded text-xs disabled:opacity-30 transition-colors"
                  :class="props.theme === 'light'
                    ? 'bg-gray-100 text-gray-500 hover:text-gray-700'
                    : 'bg-zinc-900 text-gray-400 hover:text-white'">
            {{ t('next') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
