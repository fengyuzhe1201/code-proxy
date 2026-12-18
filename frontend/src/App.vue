<script setup>
import { serverMessage } from './i18n/messages.js'
import { ref, onMounted, watchEffect } from 'vue'
import Sidebar from './components/Sidebar.vue'
import FeedbackHost from './components/FeedbackHost.vue'
import LanguageSwitch from './components/LanguageSwitch.vue'
import { api, setDashboardToken } from './api.js'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

// Theme
const theme = ref(localStorage.getItem('theme') || 'dark')
function toggleTheme() {
  theme.value = theme.value === 'dark' ? 'light' : 'dark'
  localStorage.setItem('theme', theme.value)
}
watchEffect(() => document.documentElement.classList.toggle('light', theme.value === 'light'))

// Auth gate
const authChecked = ref(false)
const needsLogin = ref(false)
const loginPassword = ref('')
const loginError = ref('')

onMounted(async () => {
  try {
    const status = await api.authStatus()
    if (status.has_password && !status.authenticated) {
      needsLogin.value = true
    }
  } catch {
    // No auth configured — allow through
  }
  authChecked.value = true
})

async function doLogin() {
  loginError.value = ''
  try {
    const res = await api.authLogin(loginPassword.value)
    setDashboardToken(res.token)
    needsLogin.value = false
  } catch (e) {
    loginError.value = serverMessage(e.message) || t('gateway_invalidPassword')
  }
}

</script>

<template>
  <!-- Login gate -->
  <div v-if="needsLogin" class="flex items-center justify-center min-h-screen"
       :class="theme === 'light' ? 'bg-gray-100' : 'bg-zinc-950'">
    <div class="w-80 p-6 rounded-xl border"
         :class="theme === 'light' ? 'bg-white border-gray-200' : 'bg-zinc-900 border-zinc-800/40'">
      <div class="flex items-center gap-2 mb-6">
        <img src="/favicon.svg" alt="CP" class="w-8 h-8 rounded-lg" />
        <h1 class="text-lg font-bold" :class="theme === 'light' ? 'text-gray-900' : 'text-white'">Code Proxy</h1>
      </div>
      <form @submit.prevent="doLogin" class="space-y-4">
        <input v-model="loginPassword" type="password" :placeholder="t('dashboardPassword')"
               class="w-full px-4 py-2.5 rounded-lg border text-sm focus:outline-none focus:border-blue-500"
               :class="theme === 'light'
                 ? 'bg-gray-50 border-gray-200 text-gray-900 placeholder-gray-400'
                 : 'bg-zinc-950 border-zinc-800 text-white placeholder-zinc-600'" />
        <p v-if="loginError" class="text-red-400 text-xs">{{ loginError }}</p>
        <button type="submit"
                class="w-full bg-blue-600 hover:bg-blue-700 text-white py-2.5 rounded-lg text-sm font-medium transition-colors">
          {{ t('login') }}
        </button>
      </form>
      <LanguageSwitch class="mt-4" />
    </div>
  </div>

  <div v-else-if="authChecked" class="min-h-dvh md:flex">
    <Sidebar :theme="theme" @toggle-theme="toggleTheme" />
    <main class="min-w-0 flex-1 p-4 md:p-6">
      <router-view :theme="theme" />
    </main>
    <FeedbackHost />
  </div>
</template>
