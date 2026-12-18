import { computed, ref, watch } from 'vue'
import { api } from './api.js'
import { serverMessage } from './i18n/messages.js'

export function useRequestPage(size, getFilters) {
  const page = ref(0), limit = ref(size), total = ref(0)
  const rows = ref([]), loading = ref(false), error = ref('')
  const filters = computed(getFilters)
  const revision = ref(0)
  watch([filters, limit], () => { page.value = 0 })
  watch([filters, limit, page, revision], ([params, count, index], previous, cleanup) => {
    if (!params) return
    let cancelled = false
    let timer
    cleanup(() => {
      cancelled = true
      clearTimeout(timer)
    })
    loading.value = true
    error.value = ''
    if (previous?.[0] !== params) {
      rows.value = []
      total.value = 0
    }
    async function fetchPage() {
      try {
        const { maxRows, ...filters } = params
        const offset = index * count
        const result = await api.listLogs({ ...filters, limit: count, offset })
        if (cancelled) return
        total.value = Math.min(maxRows ?? result.total, result.total)
        const last = Math.max(0, Math.ceil(total.value / count) - 1)
        if (index > last) {
          page.value = last
          return
        }
        rows.value = (result.data || []).slice(0, total.value - offset)
      } catch (e) {
        if (!cancelled) error.value = serverMessage(e.message)
      } finally {
        if (!cancelled) loading.value = false
      }
    }
    if (previous?.[0] && previous[0].q !== params.q) timer = setTimeout(fetchPage, 250)
    else fetchPage()
  }, { immediate: true })
  return { page, limit, total, rows, loading, error, reload: () => { revision.value++ } }
}
