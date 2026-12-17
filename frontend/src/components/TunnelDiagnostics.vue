<script setup>
import { computed, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api.js'

const { t, locale } = useI18n()
const props = defineProps({ mode: String, url: String, snapshot: Object, summary: Object })
const manual = ref(null)
const report = computed(() => {
  if (!manual.value || !props.snapshot) return manual.value || props.snapshot
  return Date.parse(manual.value.at) > Date.parse(props.snapshot.at) ? manual.value : props.snapshot
})
const preferred = computed(() => report.value?.nodes.find(n => n.role === 'preferred'))
const isolated = computed(() => report.value?.nodes.filter(n => n.role === 'isolated').length)
const partial = computed(() => reachable.value > 0 && report.value.nodes.some(n => ['suspect', 'isolated'].includes(n.role)))
const history = ref(null)
const expanded = ref(false)
const busy = ref(false)
const failed = ref(false)
const controller = new AbortController()
const reachable = computed(() => report.value.nodes.filter(n => ['ok', 'slow'].includes(n.status)).length)
const ms = value => value == null ? '—' : value + ' ms'

const labels = {
  preferred: 'diagPreferred',
  backup: 'diagBackup',
  suspect: 'diagSuspect',
  isolated: 'diagIsolated',
  recovering: 'diagRecovering',
  excluded: 'diagExcluded',
  httpFailed: 'diagHttpFailed',
  ok: 'diagOk',
  slow: 'diagSlow',
  dnsFailed: 'diagDnsFailed',
  dnsTimeout: 'diagDnsTimeout',
  tcpFailed: 'diagTcpFailed',
  tcpTimeout: 'diagTcpTimeout',
  tlsFailed: 'diagTlsFailed',
  tlsTimeout: 'diagTlsTimeout',
  noRoute: 'diagNoRoute',
  skipped: 'diagSkipped',
  limit: 'diagLimit'
}

function statusColor(status) {
  if (status === 'ok') return 'text-emerald-500'
  if (status === 'noRoute') return 'text-[var(--muted)]'
  return ['slow', 'limit', 'skipped'].includes(status) ? 'text-amber-600' : 'text-red-500'
}

async function toggleHistory() {
  if (history.value) { history.value = null; return }
  try {
    history.value = (await api.tunnelHistory(props.mode, controller.signal)).reverse()
  } catch { failed.value = true }
}

async function run() {
  if (busy.value) return
  busy.value = true
  failed.value = false
  expanded.value = true
  try {
    manual.value = await api.diagnoseTunnel(props.mode, props.url, controller.signal)
  } catch { failed.value = true }
  finally { busy.value = false }
}
onUnmounted(() => controller.abort())
</script>

<template>
  <div class="border-t border-gray-500/15 pt-4 space-y-3 text-[13px]">
    <div class="flex items-center gap-3 flex-wrap">
      <div>
        <h4 class="font-semibold text-sm">{{ t('diagTitle') }}</h4>
        <p class="mt-1 text-[var(--muted)]">{{ t('diagIntro') }}</p>
      </div>
      <button class="ml-auto rounded-lg px-3 py-2 border border-[var(--line)] text-[var(--accent)] hover:border-current cursor-pointer disabled:opacity-60"
        :disabled="busy" @click="run">{{ t(busy ? 'diagBusy' : report || failed ? 'diagAgain' : 'diagRun') }}</button>
    </div>
    <p v-if="failed" role="alert" class="text-amber-600">{{ t('diagError') }}</p>
    <div v-if="report" class="flex gap-x-4 gap-y-1 flex-wrap text-[var(--muted)]" role="status">
      <code class="break-all">{{ report.host }}</code>
      <span>{{ t('diagPublicDNS') }} · {{ ms(report.dns_ms) }}</span>
      <span v-if="report.failure" class="text-red-500">{{ t(labels[report.failure]) }}</span>
      <span v-else>{{ t('diagCount', { count: reachable + '/' + report.nodes.length }) }}</span>
      <span v-if="preferred" class="text-[var(--accent)] break-all">{{ t('diagPreferred') }} · {{ preferred.ip }}</span>
      <span v-if="isolated" class="text-red-500">{{ t('diagIsolated') }} · {{ isolated }}</span>
      <span v-if="partial" class="text-amber-600">{{ t('diagPartial') }}</span>
      <time class="ml-auto">{{ new Date(report.at).toLocaleTimeString(locale) }}</time>
    </div>
    <p v-if="expanded && report" class="text-xs text-[var(--muted)] break-all">{{ t('diagSystemDNS') }} · {{ report.system_ips?.join(', ') || '—' }}</p>
    <template v-if="report?.nodes.length">
      <button class="text-[var(--accent)] cursor-pointer" :aria-expanded="expanded" @click="expanded = !expanded">{{ t(expanded ? 'diagHide' : 'diagShow') }} {{ expanded ? '▴' : '▾' }}</button>
      <div v-if="expanded" class="overflow-x-auto rounded-lg border border-gray-500/15">
        <table class="w-full text-right tabular-nums whitespace-nowrap">
          <thead class="bg-[var(--inset)] text-[var(--muted)]">
            <tr><th class="text-left">{{ t('diagPublicDNS') }} · IP</th><th>TCP</th><th>TLS</th><th>HTTP</th><th class="text-left">{{ t('diagState') }}</th><th class="text-left">{{ t('diagRole') }}</th></tr>
          </thead>
          <tbody>
            <tr v-for="n in report.nodes" :key="n.ip" class="border-t border-gray-500/15" :class="{ 'bg-amber-500/5': n.status !== 'ok' && n.status !== 'noRoute' }">
              <td class="text-left"><span class="text-[var(--muted)] mr-3">{{ n.ip.includes(':') ? 'IPv6' : 'IPv4' }}</span><code>{{ n.ip }}</code></td>
              <td>{{ ms(n.tcp_ms) }}</td><td>{{ ms(n.tls_ms) }}</td><td>{{ ms(n.http_ms) }}</td>
              <td class="text-left font-medium" :class="statusColor(n.status)">{{ t(labels[n.status]) }}</td>
              <td class="text-left"><span class="rounded-md px-2 py-1 text-xs" :class="n.role">{{ t(labels[n.role]) }}</span></td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="expanded" class="text-xs leading-relaxed text-[var(--muted)]">{{ t('diagHint') }}</p>
    </template>
    <div v-if="summary" class="border-t border-gray-500/15 pt-3">
      <button class="flex flex-wrap items-center gap-3 cursor-pointer" :aria-expanded="!!history" @click="toggleHistory">
        <span class="text-[var(--accent)]">{{ t('diagHistory') }} {{ history ? '▴' : '▾' }}</span>
        <span>{{ t('diagOk') }} {{ summary.ok }}</span>
        <span>{{ t('failed') }} {{ summary.failed }}</span>
        <span class="text-[var(--muted)]">{{ t('unchecked') }} {{ summary.unknown }}</span>
      </button>
      <div v-if="history" class="mt-2 max-h-40 overflow-y-auto">
        <p v-if="!history.length">{{ t('noData') }}</p>
        <div v-for="sample in history" :key="sample.at" class="flex justify-between py-1 border-t border-gray-500/15">
          <time>{{ new Date(sample.at).toLocaleString(locale) }}</time>
          <span>{{ t(sample.result === 'ok' ? 'diagOk' : sample.result === 'failed' ? 'failed' : 'unchecked') }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
th,td{padding:9px 12px}
.preferred{background:#3b82f61a;color:var(--accent)}
.isolated{background:#ef44441a;color:#ef4444}
.suspect,.recovering{background:#f59e0b1a;color:#d97706}
.backup,.excluded{background:var(--inset);color:var(--muted)}
</style>
