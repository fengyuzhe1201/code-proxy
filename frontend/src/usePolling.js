import { onMounted, onUnmounted } from 'vue'

// Schedule after completion so a slow status request never overlaps the next tick.
export function usePolling(refresh, delay) {
  let timer, stopped = false, pending = false
  async function tick() {
    if (pending || stopped) return
    clearTimeout(timer)
    if (document.hidden) return
    pending = true
    try { await refresh() }
    finally {
      pending = false
      if (!stopped && !document.hidden) timer = setTimeout(tick, delay)
    }
  }
  onMounted(() => {
    document.addEventListener('visibilitychange', tick)
    tick()
  })
  onUnmounted(() => {
    stopped = true
    clearTimeout(timer)
    document.removeEventListener('visibilitychange', tick)
  })
}
