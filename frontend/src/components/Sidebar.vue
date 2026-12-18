<script setup>
import { ref, onUnmounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import LanguageSwitch from './LanguageSwitch.vue'
import VersionBadge from './VersionBadge.vue'

defineProps({ theme: String })
defineEmits(['toggleTheme'])
const { t, locale } = useI18n()
const route = useRoute()
const phone = matchMedia('(max-width: 767px)')
const tablet = matchMedia('(max-width: 1023px)')
const mobile = ref(phone.matches)
const collapsed = ref(false)
const drawer = ref()
function resize() {
  if (!phone.matches && drawer.value?.open) drawer.value.close()
  mobile.value = phone.matches
  collapsed.value = !mobile.value && (tablet.matches || localStorage.getItem('sidebar') === 'compact')
}
resize()
for (const screen of [phone, tablet]) {
  screen.addEventListener('change', resize)
  onUnmounted(() => screen.removeEventListener('change', resize))
}
function toggle() {
  if (mobile.value) return drawer.value.close()
  collapsed.value = !collapsed.value
  if (!tablet.matches) localStorage.setItem('sidebar', collapsed.value ? 'compact' : 'full')
}
watch(() => route.path, () => drawer.value?.close?.())

const groups = [
  { label: '', items: [
      { path: '/', label: 'quickStart', icon: 'M13 2L3 14h7l-1 8 12-13h-8z' },
  ] },
  { label: 'navModels', items: [
      { path: '/providers', label: 'providers', icon: 'M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm-1 17.93c-3.95-.49-7-3.85-7-7.93 0-.62.08-1.21.21-1.79L9 15v1c0 1.1.9 2 2 2v1.93zm6.9-2.54c-.26-.81-1-1.39-1.9-1.39h-1v-3c0-.55-.45-1-1-1H8v-2h2c.55 0 1-.45 1-1V7h2c1.1 0 2-.9 2-2v-.41c2.93 1.19 5 4.06 5 7.41 0 2.08-.8 3.97-2.1 5.39z' },
      { path: '/combos', label: 'combos', icon: 'M11.99 18.54l-7.37-5.73L3 14.07l9 7 9-7-1.63-1.27-7.38 5.74zM12 16l7.36-5.73L21 9l-9-7-9 7 1.63 1.27L12 16z' },
      { path: '/keys', label: 'apiKeys', icon: 'M12.65 10C11.83 7.67 9.61 6 7 6c-3.31 0-6 2.69-6 6s2.69 6 6 6c2.61 0 4.83-1.67 5.65-4H17v4h4v-4h2v-4H12.65zM7 14c-1.1 0-2-.9-2-2s.9-2 2-2 2 .9 2 2-.9 2-2 2z' },
  ] },
  { label: 'navNetwork', items: [
      { path: '/tunnel', label: 'tunnelLabel', icon: 'M12 1L3 5v6c0 5.55 3.84 10.74 9 12 5.16-1.26 9-6.45 9-12V5l-9-4zm0 10.99h7c-.53 4.12-3.28 7.79-7 8.94V12H5V6.3l7-3.11v8.8z' },
      { path: '/client', label: 'client', icon: 'M4 3h16a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2h-7v2h4v2H7v-2h4v-2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2zm0 2v11h16V5H4zm9 2 4 3.5-4 3.5v-2.5H7v-2h6V7z' },
  ] },
  { label: 'navMonitor', items: [
      { path: '/usage', label: 'usageAnalytics', icon: 'M3 13h8V3H3v10zm0 8h8v-6H3v6zm10 0h8V11h-8v10zm0-18v6h8V3h-8z' },
      { path: '/accounts', label: 'accountUsage', icon: 'M19 3H5c-1.1 0-2 .9-2 2v14c0 1.1.9 2 2 2h14c1.1 0 2-.9 2-2V5c0-1.1-.9-2-2-2zM9 17H7v-7h2v7zm4 0h-2V7h2v10zm4 0h-2v-4h2v4z' },
      { path: '/logs', label: 'logsLabel', icon: 'M4 6h18V4H4c-1.1 0-2 .9-2 2v11H0v3h14v-3H4V6zm19 2h-6c-.55 0-1 .45-1 1v10c0 .55.45 1 1 1h6c.55 0 1-.45 1-1V9c0-.55-.45-1-1-1zm-1 9h-4v-7h4v7z' },
  ] },
  { label: 'navSystem', items: [
      { path: '/settings', label: 'settings', icon: 'M19.14 12.94c.04-.3.06-.61.06-.94 0-.32-.02-.64-.07-.94l2.03-1.58c.18-.14.23-.41.12-.61l-1.92-3.32c-.12-.22-.37-.29-.59-.22l-2.39.96c-.5-.38-1.03-.7-1.62-.94l-.36-2.54c-.04-.24-.24-.41-.48-.41h-3.84c-.24 0-.43.17-.47.41l-.36 2.54c-.59.24-1.13.57-1.62.94l-2.39-.96c-.22-.08-.47 0-.59.22L2.74 8.87c-.12.21-.08.47.12.61l2.03 1.58c-.05.3-.07.62-.07.94s.02.64.07.94l-2.03 1.58c-.18.14-.23.41-.12.61l1.92 3.32c.12.22.37.29.59.22l2.39-.96c.5.38 1.03.7 1.62.94l.36 2.54c.05.24.24.41.48.41h3.84c.24 0 .44-.17.47-.41l.36-2.54c.59-.24 1.13-.56 1.62-.94l2.39.96c.22.08.47 0 .59-.22l1.92-3.32c.12-.22.07-.47-.12-.61l-2.01-1.58zM12 15.6c-1.98 0-3.6-1.62-3.6-3.6s1.62-3.6 3.6-3.6 3.6 1.62 3.6 3.6-1.62 3.6-3.6 3.6z' },
      { path: '/about', label: 'about', icon: 'M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm1 15h-2v-6h2v6zm0-8h-2V7h2v2z' },
  ] },
]
</script>

<template>
  <div v-if="mobile" class="mobile-bar">
    <button class="icon-btn" :aria-label="t('openNav')" @click="drawer.showModal()">
      <svg viewBox="0 0 24 24"><path d="M3 5h18M3 12h18M3 19h18"/></svg>
    </button>
    <img src="/favicon.svg" alt="" width="24" />
    <strong>Code Proxy</strong>
    <VersionBadge />
  </div>
  <component :is="mobile ? 'dialog' : 'aside'" ref="drawer" class="sidebar" :class="{ collapsed }"
             :aria-label="t('navigation')" @click.self="mobile && drawer.close()">
    <div class="side-body">
      <div class="brand">
        <img v-if="!collapsed" src="/favicon.svg" alt="" width="28" />
        <div v-if="!collapsed" class="grow">
          <strong class="block">Code Proxy</strong>
          <VersionBadge />
        </div>
        <button class="icon-btn" :title="t(mobile ? 'closeNav' : collapsed ? 'expandNav' : 'collapseNav')" @click="toggle">
          <svg viewBox="0 0 24 24">
            <path v-if="mobile" d="m6 6 12 12M6 18 18 6"/>
            <path v-else d="M4 3h16a1 1 0 0 1 1 1v16a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1ZM9 3v18"/>
          </svg>
        </button>
      </div>
      <nav>
        <section v-for="group in groups" :key="group.label">
          <h2 v-if="group.label && !collapsed">{{ t(group.label) }}</h2>
          <router-link v-for="item in group.items" :key="item.path" :to="item.path"
                       :aria-label="t(item.label)" :title="collapsed ? t(item.label) : undefined"
                       @click="mobile && drawer.close()">
            <svg class="size-4 shrink-0" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path :d="item.icon"/></svg>
            <span v-if="!collapsed">{{ t(item.label) }}</span>
          </router-link>
        </section>
      </nav>
      <footer>
        <LanguageSwitch v-if="!collapsed" class="grow" />
        <button v-else class="icon-btn" :title="t('language')" @click="locale = locale === 'en' ? 'zh-CN' : 'en'">{{ locale === 'en' ? '中' : 'EN' }}</button>
        <button class="icon-btn" :title="t(theme === 'light' ? 'darkMode' : 'lightMode')" @click="$emit('toggleTheme')">
          <svg v-if="theme === 'light'" class="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
            <path stroke-linecap="round" stroke-linejoin="round" d="M20.354 15.354A9 9 0 018.646 3.646 9.003 9.003 0 0012 21a9.003 9.003 0 008.354-5.646z" />
          </svg>
          <svg v-else class="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor" stroke-width="2">
            <path stroke-linecap="round" stroke-linejoin="round" d="M12 3v1m0 16v1m9-9h-1M4 12H3m15.364 6.364l-.707-.707M6.343 6.343l-.707-.707m12.728 0l-.707.707M6.343 17.657l-.707.707M16 12a4 4 0 11-8 0 4 4 0 018 0z" />
          </svg>
        </button>
      </footer>
    </div>
  </component>
</template>

<style scoped>
.sidebar,.mobile-bar{background:var(--surface);color:var(--cp-text);font-size:14px}
.sidebar{position:sticky;top:0;flex:none;width:208px;height:100dvh;border-right:1px solid var(--line)}
.sidebar.collapsed{width:64px}
dialog.sidebar{position:fixed;width:min(285px,90vw);max-height:none;margin:0;padding:0}
.side-body{height:100%;display:flex;flex-direction:column}
.brand,.mobile-bar,footer{display:flex;align-items:center;gap:8px;padding:12px;border-bottom:1px solid var(--line)}
.mobile-bar{padding:8px 12px;position:sticky;top:0;z-index:25}
footer{border:0;border-top:1px solid var(--line);padding-bottom:max(12px,env(safe-area-inset-bottom))}
.icon-btn{width:36px;height:36px;flex:none;display:grid;place-items:center;border-radius:8px;color:var(--muted)}
.icon-btn svg{width:18px;height:18px;stroke:currentColor;stroke-width:1.8;fill:none;stroke-linecap:round}
nav{padding:10px 8px;overflow:auto;flex:1}
section+section{margin-top:16px}
h2{font-size:11px;letter-spacing:.05em;font-weight:600;color:var(--muted);margin:0 10px 6px;text-transform:uppercase}
a{display:flex;align-items:center;gap:10px;padding:8px 10px;min-height:37px;color:var(--muted);border-radius:8px}
a:hover,.icon-btn:hover{background:var(--cp-card-alt);color:var(--cp-text)}
a.router-link-exact-active{color:var(--accent);background:color-mix(in srgb,var(--accent) 11%,transparent);font-weight:600}
.collapsed :is(a,.brand,footer){justify-content:center}
.collapsed footer{flex-direction:column}
.collapsed section+section{margin-top:6px;padding-top:6px;border-top:1px solid var(--line)}
dialog a{min-height:44px}
</style>
