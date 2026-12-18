import { ref, computed, onMounted } from 'vue'
import { fmtNum, fmtCost } from './i18n/format.js'
import { serverMessage } from './i18n/messages.js'

export function useUsage(fetchData) {
  const data = ref(null)
  const loading = ref(true)
  const error = ref('')
  const period = ref('30d')
  const chartMetric = ref('requests')
  const chartValueFmt = computed(() => chartMetric.value === 'cost' ? fmtCost : fmtNum)
  let sequence = 0

  function chartItems(rows = []) {
    return rows.map(row => {
      const cost = row.cost ?? row.estimated_cost ?? 0
      const label = row.model ?? row.key_name ?? row.label
      if (chartMetric.value === 'cost') return { label, value: cost }
      if (chartMetric.value === 'tokens') return {
        label, value: row.input_tokens + row.output_tokens,
        sub: fmtNum(row.input_tokens) + ' / ' + fmtNum(row.output_tokens)
      }
      return { label, value: row.count ?? row.requests, sub: fmtCost(cost) }
    }).sort((a, b) => b.value - a.value)
  }

  async function load() {
    const id = ++sequence
    loading.value = true
    error.value = ''
    try {
      const result = await fetchData(period.value)
      if (id === sequence) data.value = result
    } catch (e) {
      if (id === sequence) error.value = serverMessage(e.message)
    } finally {
      if (id === sequence) loading.value = false
    }
  }
  onMounted(load)
  return { data, loading, error, period, load, chartMetric, chartValueFmt, chartItems }
}
