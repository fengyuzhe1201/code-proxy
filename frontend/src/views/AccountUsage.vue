<script setup>
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api.js'
import { providerNames } from '../models.js'
import { timeAgo, fmtNum, fmtCost } from '../i18n/format.js'
import { serverMessage } from '../i18n/messages.js'
import { useUsage } from '../useUsage.js'
import { usePolling } from '../usePolling.js'
import PageHeader from '../components/PageHeader.vue'
import UsageControls from '../components/UsageControls.vue'
import MetricSelector from '../components/MetricSelector.vue'
import BarChart from '../components/BarChart.vue'

const { t, locale } = useI18n()
const { data, loading, error, period, load, chartMetric, chartValueFmt, chartItems } = useUsage(api.getAccountUsage)
const query = ref('')
const auto = ref(true)
const quotas = ref({})
const accounts = computed(() => (data.value || []).map(a => ({
  ...a, provider: providerNames[a.provider_type] || a.provider_type,
  label: a.label || a.provider_type
})))
const visible = computed(() => accounts.value.filter(a =>
  [a.label, a.provider, a.provider_type, a.account_id].some(field => field.toLowerCase().includes(query.value.trim().toLowerCase()))
))
const isSubscription = a => a.auth_mode === 'oauth' && a.provider_type !== 'generic-openai' && Object.hasOwn(providerNames, a.provider_type)
const subscriptions = computed(() => accounts.value.filter(isSubscription))
const cards = computed(() => visible.value.filter(isSubscription))
const quotaBusy = ref({})
async function refresh(id) {
  if (quotaBusy.value[id]) return
  quotaBusy.value[id] = true
  try {
    const result = await api.getAccountQuota(id)
    quotas.value[id] = { ...result, at: new Date() }
  } catch (e) {
    quotas.value[id] = { error: serverMessage(e.message) || t('failedToFetchQuota') }
  } finally {
    quotaBusy.value[id] = false
  }
}
watch(subscriptions, list => {
  for (const a of list) if (!quotas.value[a.account_id]) refresh(a.account_id)
})
usePolling(() => {
  if (auto.value && !error.value) return Promise.all(cards.value.map(a => refresh(a.account_id)))
}, 60000)

function remaining(q) {
  return Math.max(0, Math.min(100, q.percentage))
}
function resetDate(at) {
  return new Date(at).toLocaleString(locale.value, { month:'short', day:'numeric', hour:'2-digit', minute:'2-digit' })
}
</script>

<template>
  <div>
    <PageHeader :title="t('accountUsage')" :description="t('activeUsageHint')">
      <UsageControls v-model="period" :loading="loading" @load="load" />
    </PageHeader>
    <p v-if="loading" class="muted">{{ t('loading') }}</p>
    <p v-else-if="error" role="alert" class="text-[var(--danger)]">{{ error }}</p>
    <div v-else class="space-y-5 text-sm">
      <div class="flex flex-wrap gap-3 items-center justify-between">
        <input v-if="accounts.length" type="search" v-model="query" :aria-label="t('findProvider')" :placeholder="t('findProvider')" class="field w-full sm:w-80" />
        <router-link to="/providers" class="text-[var(--accent)]">{{ t('providersLabel') }}</router-link>
      </div>
      <p v-if="!visible.length" class="dashboard-card muted text-center p-6">{{ t(accounts.length ? 'noMatch' : 'noAccountsFound') }}</p>
      <template v-else>
        <section class="dashboard-card p-4 sm:p-5">
          <div class="flex flex-wrap items-center justify-between gap-3 mb-4">
            <h3 class="font-semibold">{{ t('usageByAccount') }} · {{ visible.length }}</h3>
            <MetricSelector v-model="chartMetric" />
          </div>
          <BarChart v-if="visible.some(a => a.requests)" :items="chartItems(visible)" :value-formatter="chartValueFmt" />
          <p v-else class="muted">{{ t('emptyPeriod') }}</p>
          <article v-for="a in visible" :key="a.account_id" class="border-t border-[var(--line)] mt-4 pt-4 grid gap-3 lg:grid-cols-[minmax(0,1fr)_2fr_auto] items-center">
            <div class="break-all">
              <strong>{{ a.label }}</strong>
              <p class="muted">{{ a.provider }} · {{ a.account_id.slice(-6) }}</p>
            </div>
            <dl class="grid grid-cols-2 sm:grid-cols-4 gap-3 tabular-nums">
              <div><dt>{{ t('requests') }}</dt><dd>{{ fmtNum(a.requests) }}</dd></div>
              <div><dt>{{ t('in') }} / {{ t('out') }}</dt><dd>{{ fmtNum(a.input_tokens) }} / {{ fmtNum(a.output_tokens) }}</dd></div>
              <div><dt>{{ t('estimatedCost') }}</dt><dd>{{ fmtCost(a.estimated_cost) }}</dd></div>
              <div><dt>{{ t('lastUsed') }}</dt><dd :title="a.last_used_at && new Date(a.last_used_at).toLocaleString(locale)">{{ timeAgo(a.last_used_at) }}</dd></div>
            </dl>
            <router-link class="text-[var(--accent)]" :to="{path:'/logs',query:{account:a.account_id,period}}">{{ t('viewLogs') }}</router-link>
          </article>
        </section>
        <section v-if="cards.length">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h3 class="font-semibold">{{ t('subscriptionLimits') }}</h3>
            <label class="muted flex items-center gap-2"><input type="checkbox" v-model="auto" />{{ t('autoRefresh') }} · 60 s</label>
          </div>
          <p class="muted mt-1 mb-3">{{ t('quotaHint') }}</p>
          <div class="grid gap-4" :class="cards.length > 1 && (cards.length === 2 ? 'md:grid-cols-2' : 'md:grid-cols-2 xl:grid-cols-3')">
            <article v-for="{account_id:id,label,provider} in cards" :key="id" class="dashboard-card p-4 space-y-3 break-words">
              <div class="flex justify-between items-center gap-2">
                <div class="min-w-0"><strong>{{ label }}</strong><p class="muted">{{ provider }} {{ quotas[id]?.plan }}</p></div>
                <button class="btn shrink-0" :disabled="quotaBusy[id]" @click="refresh(id)">{{ t('refreshQuota') }}</button>
              </div>
              <p v-if="quotas[id]?.error" role="alert" class="text-[var(--danger)]">{{ serverMessage(quotas[id].error) }}</p>
              <template v-else-if="quotas[id]?.quotas?.length">
                <div v-for="q in quotas[id].quotas" :key="q.name">
                  <div class="flex justify-between gap-2">
                    <span>{{ q.name }}</span>
                    <strong :class="!q.unlimited && remaining(q) < 30 ? 'text-[var(--warning)]' : 'text-[var(--ok)]'">
                      {{ q.unlimited ? t('quotaUnlimited') : t('quotaLeft', {count: Math.round(remaining(q))}) }}
                    </strong>
                  </div>
                  <div v-if="!q.unlimited" role="progressbar" :aria-label="q.name" :aria-valuenow="remaining(q)"
                       class="h-2 my-2 overflow-hidden rounded-full bg-[var(--line)]">
                    <div class="h-full rounded-full" :class="remaining(q) < 30 ? 'bg-[var(--warning)]' : 'bg-[var(--ok)]'"
                         :style="{ width: remaining(q) + '%' }"></div>
                  </div>
                  <p class="muted" v-if="q.total && !q.unlimited">{{ t('quotaUsed') }} {{ fmtNum(q.used) }} / {{ fmtNum(q.total) }}</p>
                  <p class="muted" v-if="q.reset_at && Number.isFinite(Date.parse(q.reset_at))">{{ t('quotaReset') }} · {{ resetDate(q.reset_at) }}</p>
                </div>
              </template>
              <p v-else class="muted">{{ quotaBusy[id] ? t('loading') : serverMessage(quotas[id]?.message) || t('noQuotaData') }}</p>
              <p class="muted" v-if="quotas[id]?.at">{{ t('checkedAt') }} {{ quotas[id].at.toLocaleTimeString(locale) }}</p>
            </article>
          </div>
        </section>
      </template>
    </div>
  </div>
</template>

<style scoped>
dt{font-size:12px;color:var(--muted)}
dd{overflow-wrap:anywhere}
</style>
