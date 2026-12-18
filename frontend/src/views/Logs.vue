<script setup>
import AppPagination from '../components/AppPagination.vue'
import { useRequestPage } from '../useRequestPage.js'
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api } from '../api.js'
import { modes } from '../tunnels.js'
import { usePolling } from '../usePolling.js'
import { serverMessage } from '../i18n/messages.js'
import { fmtNum, fmtCost, timeAgo } from '../i18n/format.js'
import PageHeader from '../components/PageHeader.vue'
import PeriodSelector from '../components/PeriodSelector.vue'
import AppSelect from '../components/AppSelect.vue'
import StatusPill from '../components/StatusPill.vue'

const { t, locale } = useI18n()
const providers = Object.fromEntries(modes.map(m => [m.id, m.name]))
const route = useRoute()
const tunnel = computed(() => route.query.tab === 'tunnel')
const period = ref(''), mode = ref(''), key = ref(''), account = ref(''), query = ref(''), slow = ref(false), issues = ref(false)
watch(() => route.query, params => {
  const param = name => typeof params[name] === 'string' ? params[name] : ''
  mode.value = Object.hasOwn(providers, param('mode')) ? params.mode : ''
  period.value = param('period')
  query.value = param('q')
  key.value = param('key')
  account.value = param('account')
  slow.value = issues.value = false
}, { immediate:true })
const { page, limit, total, rows:logs, loading:fetching, error:pageError, reload } = useRequestPage(50, () =>
  tunnel.value ? null : { period:period.value, q:query.value.trim(), key:key.value, account:account.value, slow:slow.value ? 1 : 0 }
)
const events = ref([]), polling = ref(false), tunnelError = ref('')
const loading = computed(() => tunnel.value ? polling.value : fetching.value)
const error = computed(() => tunnel.value ? tunnelError.value : pageError.value)
const options = computed(() => [{ value:'', label:t('allRoutes') }, ...modes.map(m => ({ value:m.id, label:m.name }))])
const warnings = new Set(['error', 'rate_limited', 'disconnected', 'publicFailed', 'localFailed', 'warning', 'retrying'])
const filtered = computed(() => events.value.filter(e =>
  (!mode.value || mode.value === e.mode) && (!issues.value || warnings.has(e.kind))))
const duration = ms => !ms ? '—' : ms < 1000 ? ms + ' ms' : (ms / 1000).toFixed(1) + ' s'
const timestamp = value => new Date(value).toLocaleString(locale.value)
async function refreshEvents() {
  if (!tunnel.value || polling.value) return
  polling.value = true
  tunnelError.value = ''
  try { events.value = await api.tunnelLogs() || [] }
  catch (e) { tunnelError.value = serverMessage(e.message) }
  finally { polling.value = false }
}
watch(tunnel, refreshEvents)
usePolling(refreshEvents, 5000)
</script>

<template>
  <div>
    <PageHeader :title="t(tunnel ? 'tunnelLogs' : 'requestLogs')" :description="t(tunnel ? 'tunnelHistory' : 'detailedHistoryOfAllRequests')">
      <button class="btn" :disabled="loading" @click="tunnel ? refreshEvents() : reload()">{{ t('refresh') }}</button>
    </PageHeader>
    <nav class="flex gap-2 mb-4">
      <router-link v-for="tab in [false,true]" :key="String(tab)" :to="tab ? '/logs?tab=tunnel' : '/logs'"
        class="rounded-lg px-3 py-2 text-sm font-medium" :class="tab === tunnel ? 'bg-blue-500/10 text-[var(--accent)]' : 'text-[var(--muted)]'">
        {{ t(tab ? 'tunnelLogs' : 'requestLogs') }}
      </router-link>
    </nav>
    <div class="flex flex-wrap items-center gap-3 mb-4">
      <template v-if="tunnel">
        <div class="w-56 max-w-full"><AppSelect v-model="mode" :options="options" :label="t('tunnelProvider')" /></div>
        <button class="btn" :aria-pressed="issues" @click="issues = !issues">{{ t('issuesOnly') }}</button>
      </template>
      <template v-else>
        <input type="search" class="field min-w-0 grow basis-56" v-model="query" :placeholder="t('logSearch')" :aria-label="t('logSearch')" />
        <PeriodSelector v-model="period" />
        <button class="btn" :aria-pressed="slow" @click="slow = !slow">{{ t('slowOnly') }}</button>
        <button v-if="account" class="btn" @click="account = ''">{{ t('account') }} · {{ account.slice(-6) }} ×</button>
        <button v-if="key" class="btn" @click="key = ''">{{ t('key') }} · {{ logs[0]?.api_key_name || key.slice(-6) }} ×</button>
      </template>
      <span class="muted ml-auto tabular-nums" v-if="tunnel && !error">{{ t('recordCount', { count: fmtNum(filtered.length) }) }}</span>
    </div>
    <section class="dashboard-card">
      <p v-if="error" role="alert" class="p-5 text-[var(--danger)]">{{ error }}</p>
      <p v-else-if="!(tunnel ? filtered : logs).length" class="muted p-8 text-center">{{ t(loading ? 'loading' : 'noMatch') }}</p>
      <template v-else-if="tunnel">
        <div v-for="(e,i) in filtered" :key="e.at + i" class="grid gap-2 md:grid-cols-[11rem_10rem_1fr] items-baseline border-b last:border-0 border-[var(--line)] px-4 py-3 text-sm">
          <time class="muted tabular-nums">{{ timestamp(e.at) }}</time>
          <router-link class="text-[var(--accent)]" :to="{path:'/tunnel',query:{mode:e.mode}}">{{ providers[e.mode] || e.mode }} ↗</router-link>
          <div class="flex flex-wrap gap-2 items-baseline">
            <StatusPill :tone="warnings.has(e.kind) ? 'warning' : ['recovered','verified','online'].includes(e.kind) ? 'active' : ''">{{ t(`tunnelEvent_${e.kind}`) }}</StatusPill>
            <span class="muted break-all">{{ serverMessage(e.detail) }}</span>
          </div>
        </div>
      </template>
      <template v-else>
        <div class="columns hidden lg:grid muted border-b border-[var(--line)]">
          <span>{{ t('modelLabelTitle') }}</span><span>{{ t('key') }}</span>
          <span>{{ t('in') }} / {{ t('out') }}</span><span :title="t('serverTimingHint')">{{ t('firstText') }}</span>
          <span>{{ t('duration') }}</span><span>{{ t('when') }}</span>
        </div>
        <details v-for="l in logs" :key="l.id" class="border-b last:border-0 border-[var(--line)]">
          <summary class="columns grid text-xs cursor-pointer hover:bg-[var(--inset)]">
            <strong class="break-all font-mono">{{ l.model }}</strong>
            <span class="break-all">{{ l.api_key_name || '—' }}</span>
            <span><small>{{ t('in') }} / {{ t('out') }}</small>{{ fmtNum(l.input_tokens) }} / {{ fmtNum(l.output_tokens) }}</span>
            <span><small>{{ t('firstText') }}</small>{{ duration(l.first_text_ms) }}</span>
            <span :class="{'text-[var(--warning)]': l.duration_ms >= 10000}"><small>{{ t('duration') }}</small>{{ duration(l.duration_ms) }}</span>
            <span :title="timestamp(l.created_at)">{{ timeAgo(l.created_at) }} <b aria-hidden="true">⌄</b></span>
          </summary>
          <div class="flex gap-x-5 gap-y-2 flex-wrap bg-[var(--inset)] px-4 py-3 muted break-all">
            <time>{{ timestamp(l.created_at) }}</time>
            <span>{{ t('provider') }} · {{ l.provider }}</span>
            <span>{{ t('effort') }} · {{ l.effort || '—' }}</span>
            <span>{{ t('estimatedCost') }} · {{ fmtCost(l.estimated_cost) }}</span>
            <span v-if="l.worker">{{ t(l.worker === 'reused' ? 'workerReused' : 'workerNew') }} · {{ l.acquire_ms }} ms</span>
          </div>
        </details>
      </template>
    </section>
    <AppPagination v-if="!tunnel" v-model:page="page" v-model:limit="limit" :total="total" :loading="loading" class="mt-4" />
  </div>
</template>

<style scoped>
.btn[aria-pressed=true]{background:var(--inset);color:var(--accent);border-color:currentColor}
.columns{grid-template-columns:1fr 1fr;gap:10px;padding:14px 16px;align-items:center;font-variant-numeric:tabular-nums}
.columns span:nth-child(even){text-align:right}
.columns small{display:block;color:var(--muted);font-size:11px}
details[open] b{display:inline-block;transform:rotate(180deg)}
@media(min-width:1024px){
  .columns{grid-template-columns:2fr 1.3fr 1.3fr 1fr 1fr 1fr}
  .columns span:nth-child(2){text-align:left}
  .columns span:nth-child(n+3){text-align:right}
  .columns small{display:none}
}
</style>
