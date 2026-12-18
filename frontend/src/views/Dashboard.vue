<script setup>
import AppPagination from '../components/AppPagination.vue'
import { useRequestPage } from '../useRequestPage.js'
import { timeAgo, fmtNum, fmtCost } from '../i18n/format.js'
import { ref, computed, watch } from 'vue'
import { useUsage } from '../useUsage.js'
import { api } from '../api.js'
import MetricSelector from '../components/MetricSelector.vue'
import UsageControls from '../components/UsageControls.vue'
import BarChart from '../components/BarChart.vue'
import PageHeader from '../components/PageHeader.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const { data:stats, loading, error, period, load, chartMetric, chartValueFmt, chartItems } = useUsage(api.getStats)
const { page, limit, total, rows, loading:fetching, error:pageError, reload } = useRequestPage(10, () =>
  !loading.value && !error.value && stats.value?.total_requests ? {
    period: period.value,
    // Earlier gateways ignore the period on /logs but still return newest first.
    maxRows: stats.value.recent_requests ? stats.value.total_requests : undefined
  } : null
)
const maskedKeys = computed(() => new Map(stats.value?.per_key?.map(k => [k.key_id, k.key_masked])))
const expandedKey = ref(null)
watch(stats, () => { expandedKey.value = null })
const breakdown = computed(() => chartItems(stats.value.per_key_models?.filter(m => m.key_id === expandedKey.value)))
const logLink = computed(() => ({ path:'/logs', query:{ period:period.value || undefined, key:expandedKey.value || undefined } }))

</script>

<template>
  <div>
    <PageHeader :title="t('usageAnalytics')" :description="t('apiUsageTokenConsumptionAndRequest')">
      <UsageControls v-model="period" :loading="loading" @load="load" />
    </PageHeader>

    <div v-if="loading" class="text-[var(--muted)]">{{ t('loading') }}</div>

    <p v-else-if="error" role="alert" class="text-[var(--danger)]">{{ error }}</p>
    <div v-else-if="!stats?.total_requests" class="dashboard-card p-8 text-center text-sm">
      <p class="muted mb-3">{{ t('emptyPeriod') }}</p>
      <router-link to="/" class="text-[var(--accent)]">{{ t('quickStart') }} ↗</router-link>
    </div>
    <template v-else>
      <!-- Stats Cards -->
      <div class="grid grid-cols-2 xl:grid-cols-4 gap-3 mb-6">
        <div class="dashboard-card p-3 sm:p-5">
          <p class="text-xs uppercase tracking-wider font-medium text-[var(--muted)]">{{ t('totalRequests') }}</p>
          <p class="text-lg sm:text-3xl break-all font-bold mt-2 text-[var(--cp-text)]">{{ fmtNum(stats.total_requests) }}</p>
          <p class="text-xs mt-1 text-[var(--muted)]">{{ t('today', { count: fmtNum(stats.today_requests) }) }}</p>
        </div>
        <div class="dashboard-card p-3 sm:p-5">
          <p class="text-xs uppercase tracking-wider font-medium text-[var(--muted)]">{{ t('inputTokens') }}</p>
          <p class="text-lg sm:text-3xl break-all font-bold text-blue-400 mt-2">{{ fmtNum(stats.total_input_tokens) }}</p>
        </div>
        <div class="dashboard-card p-3 sm:p-5">
          <p class="text-xs uppercase tracking-wider font-medium text-[var(--muted)]">{{ t('outputTokens') }}</p>
          <p class="text-lg sm:text-3xl break-all font-bold mt-2 text-[var(--cp-text)]">{{ fmtNum(stats.total_output_tokens) }}</p>
        </div>
        <div class="dashboard-card p-3 sm:p-5">
          <p class="text-xs uppercase tracking-wider font-medium text-[var(--muted)]">{{ t('estimatedCost') }}</p>
          <p class="text-lg sm:text-3xl break-all font-bold mt-2 text-[var(--cp-text)]">{{ fmtCost(stats.estimated_cost) }}</p>
          <p class="text-xs mt-1 text-[var(--muted)]">{{ t('estimateNotActualBilling') }}</p>
        </div>
      </div>

      <!-- Metric toggle -->
      <MetricSelector v-model="chartMetric" class="w-fit mb-4" />

      <div class="grid grid-cols-1 xl:grid-cols-3 gap-6">
        <!-- Left column -->
        <div class="xl:col-span-2 min-w-0 space-y-6">
          <!-- Top Models Chart -->
          <div v-if="stats.top_models?.length" class="dashboard-card p-3 sm:p-5">
            <h3 class="text-sm font-semibold mb-4 uppercase tracking-wider text-[var(--cp-text)]">{{ t('usageByModel') }}</h3>
            <BarChart :items="chartItems(stats.top_models)" :value-formatter="chartValueFmt" />
          </div>

          <!-- Per API Key Chart + Detail -->
          <div v-if="stats.per_key?.length" class="dashboard-card p-3 sm:p-5">
            <h3 class="text-sm font-semibold mb-4 uppercase tracking-wider text-[var(--cp-text)]">{{ t('usageByAPIKey') }}</h3>
            <BarChart :items="chartItems(stats.per_key)" :value-formatter="chartValueFmt" />

            <!-- Per-key detail: click a key to see model breakdown -->
            <div class="mt-4 pt-4 border-t border-[var(--line)]">
              <p class="text-[11px] uppercase tracking-wider mb-2 text-[var(--muted)]">
                {{ t('clickAKeyToSeeModel') }}
              </p>
              <div class="flex flex-wrap gap-1.5">
                <button v-for="k in stats.per_key" :key="k.key_id"
                        @click="expandedKey = expandedKey === k.key_id ? null : k.key_id"
                        class="text-xs px-2.5 py-1 rounded-full transition-colors"
                        :aria-pressed="expandedKey === k.key_id"
                        :class="expandedKey === k.key_id ? 'bg-blue-600 text-white' : 'bg-[var(--inset)] text-[var(--muted)] break-all'">
                  {{ k.key_name }}
                </button>
              </div>
              <router-link v-if="expandedKey" :to="logLink" class="mt-3 inline-block text-sm text-[var(--accent)]">{{ t('keyLogs') }} ↗</router-link>
              <div v-if="expandedKey !== null && breakdown.length" class="mt-3">
                <p class="text-xs font-medium mb-2 text-[var(--muted)]">
                  {{ t('modelsFor', { name: stats.per_key.find(k => k.key_id === expandedKey)?.key_name }) }}
                </p>
                <BarChart :items="breakdown" :value-formatter="chartValueFmt" :bar-height="24" />
              </div>
              <p v-else-if="expandedKey" class="mt-3 text-xs text-[var(--muted)]">{{ t('noModelDataForThisKey') }}</p>
            </div>
          </div>

        </div>

        <!-- Right column - Recent Requests -->
        <div class="dashboard-card p-4 sm:p-5 h-fit min-w-0">
          <div class="flex justify-between gap-2 items-center mb-4 flex-wrap">
            <h3 class="text-sm font-semibold">{{ t('recentRequests') }}</h3>
            <router-link :to="{path:'/logs',query:{ period }}" class="text-sm text-[var(--accent)]">{{ t('viewLogs') }}</router-link>
          </div>
          <div v-if="pageError" role="alert" class="muted flex flex-wrap gap-2 items-center">
            {{ pageError }} <button class="btn" @click="reload">{{ t('refresh') }}</button>
          </div>
          <div v-else :aria-busy="fetching" class="grid grid-cols-[minmax(0,1fr)_auto_auto_auto] gap-x-2 tabular-nums">
            <div class="grid col-span-full grid-cols-subgrid text-xs pb-2 border-b mb-2 text-[var(--muted)] border-[var(--line)]">
              <span>{{ t('modelLabelTitle') }}</span>
              <span class="text-right">Tokens</span>
              <span class="text-right">{{ t('cost') }}</span>
              <span class="text-right whitespace-nowrap">{{ t('when') }}</span>
            </div>
            <template v-if="rows.length">
              <div v-for="r in rows" :key="r.id"
                   class="grid col-span-full grid-cols-subgrid py-1.5 text-xs items-center">
                <div class="min-w-0">
                  <span class="font-mono break-all block text-[var(--cp-text)]">{{ r.model }}</span>
                  <span v-if="r.api_key_name" class="text-[11px] block truncate font-mono text-[var(--muted)]">{{ r.api_key_name }}</span>
                  <span v-if="maskedKeys.get(r.api_key_id)" class="text-[11px] block truncate font-mono text-[var(--muted)]">{{ maskedKeys.get(r.api_key_id) }}</span>
                </div>
                <span class="text-right whitespace-nowrap">
                  <span class="text-blue-400">{{ fmtNum(r.input_tokens) }}</span>
                  <span class="text-[var(--muted)]"> / </span>
                  <span class="text-green-400">{{ fmtNum(r.output_tokens) }}</span>
                </span>
                <span class="text-right text-[var(--muted)]">
                  {{ fmtCost(r.estimated_cost) }}
                </span>
                <span class="text-right whitespace-nowrap text-[var(--muted)]">{{ timeAgo(r.created_at) }}</span>
              </div>
            </template>
            <p v-else class="col-span-full text-xs text-center py-4 text-[var(--muted)]">{{ t(fetching ? 'loading' : 'noRequestsYet') }}</p>
          </div>
          <AppPagination v-model:page="page" v-model:limit="limit" :total="total" :loading="fetching"
                         class="mt-3 pt-3 border-t border-[var(--line)]" />
        </div>
      </div>
    </template>
  </div>
</template>
