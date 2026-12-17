<script setup>
import { build } from '../build.js'
import VersionBadge from '../components/VersionBadge.vue'
import PageHeader from '../components/PageHeader.vue'
import { useI18n } from 'vue-i18n'

const { t, locale } = useI18n()

const props = defineProps({ theme: String })
</script>

<template>
  <div>
    <PageHeader :title="t('about')" :description="`Code Proxy ${build.version}`" />

    <div class="grid gap-6 xl:grid-cols-2">
      <!-- Project -->
      <div class="dashboard-card p-6">
        <div class="flex items-center gap-3 mb-4">
          <div class="w-12 h-12 rounded-xl bg-blue-500/20 flex items-center justify-center">
            <span class="text-blue-400 text-lg font-bold">CP</span>
          </div>
          <div>
            <h3 class="text-lg font-bold" :class="props.theme === 'light' ? 'text-gray-900' : 'text-white'">Code Proxy</h3>
            <VersionBadge :theme="props.theme" />
          </div>
        </div>
        <dl class="my-4 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-2 text-xs">
          <dt class="opacity-70">{{ t('buildChannel') }}</dt>
          <dd class="capitalize">{{ build.channel }}{{ build.lts ? ' · LTS' : '' }}</dd>
          <template v-if="build.commit">
            <dt class="opacity-70">{{ t('buildCommit') }}</dt>
            <dd><a class="font-mono text-blue-500 hover:underline" :href="`https://github.com/fengyuzhe1201/code-proxy/commit/${build.commit}`" :title="build.commit">{{ build.commit.slice(0, 12) }}</a></dd>
          </template>
          <template v-if="build.time">
            <dt class="opacity-70">{{ t('buildTime') }}</dt>
            <dd><time :datetime="build.time">{{ new Date(build.time).toLocaleString(locale) }}</time></dd>
          </template>
        </dl>
        <p class="text-sm leading-relaxed" :class="props.theme === 'light' ? 'text-gray-600' : 'text-gray-400'">
          {{ t('aUnifiedProxyThatLetsYou') }}
        </p>
      </div>

      <section class="border rounded-xl p-6 space-y-3 text-sm"
               :class="props.theme === 'light' ? 'bg-white border-gray-200 text-gray-700' : 'bg-zinc-900 border-zinc-800 text-gray-300'">
        <h3 class="font-semibold uppercase tracking-wider">{{ t('projectCredits') }}</h3>
        <p>{{ t('originalAuthor') }} <a class="underline" href="https://github.com/rodrigorodriguescosta/code-proxy">Rodrigo Rodrigues</a></p>
        <p>{{ t('independentForkMaintainedBy') }} <a class="underline" href="https://github.com/fengyuzhe1201/code-proxy">fengyuzhe1201</a></p>
        <div class="flex flex-wrap gap-4 text-blue-500">
          <a href="https://github.com/fengyuzhe1201/code-proxy/releases">{{ t('releases') }}</a>
          <a href="https://github.com/fengyuzhe1201/code-proxy/blob/main/LICENSE">{{ t('mitLicenseLabel') }}</a>
          <a href="/frontend-licenses.md">{{ t('frontendLicenses') }}</a>
        </div>
      </section>

      <!-- Important Notes -->
      <div class="xl:col-span-2 dashboard-card p-6">
        <h3 class="text-sm font-semibold uppercase tracking-wider mb-4"
            :class="props.theme === 'light' ? 'text-gray-700' : 'text-white'">{{ t('importantNotes') }}</h3>

        <div class="space-y-4">
          <!-- Cursor localhost warning -->
          <div class="rounded-lg p-4 border"
               :class="props.theme === 'light'
                 ? 'bg-amber-50 border-amber-200'
                 : 'bg-amber-500/5 border-amber-500/20'">
            <p class="text-sm font-semibold mb-1.5"
               :class="props.theme === 'light' ? 'text-amber-800' : 'text-amber-400'">
              {{ t('cursorDoesNotSupportLocalhost') }}
            </p>
            <p class="text-xs leading-relaxed"
               :class="props.theme === 'light' ? 'text-amber-700' : 'text-amber-300/80'">
              {{ t('cursorRequiresA') }} <strong>{{ t('publicURL') }}</strong> {{ t('forTheOpenAIBaseURL') }} <code class="font-mono">http://localhost:3456</code> {{ t('willNotWorkUseTheAPI') }}
            </p>
          </div>

          <!-- Tunnel URL problem -->
          <div class="rounded-lg p-4 border"
               :class="props.theme === 'light'
                 ? 'bg-blue-50 border-blue-200'
                 : 'bg-blue-500/5 border-blue-500/20'">
            <p class="text-sm font-semibold mb-1.5"
               :class="props.theme === 'light' ? 'text-blue-800' : 'text-blue-400'">
              {{ t('cloudflareQuickTunnelURLsChangeOn') }}
            </p>
            <p class="text-xs leading-relaxed mb-2"
               :class="props.theme === 'light' ? 'text-blue-700' : 'text-blue-300/80'">
              {{ t('theBuiltInCloudflareQuickTunnel') }} <code class="font-mono">*.trycloudflare.com</code> {{ t('urlThatChangesEveryTimeYou') }}
            </p>
            <p class="text-xs font-semibold mb-1"
               :class="props.theme === 'light' ? 'text-blue-800' : 'text-blue-300'">
              {{ t('solutionsForAFixedURL') }}
            </p>
            <ul class="text-xs space-y-1.5 list-disc list-inside"
                :class="props.theme === 'light' ? 'text-blue-700' : 'text-blue-300/80'">
              <li>
                <strong>Cloudflare Named Tunnel</strong> {{ t('createATunnelIn') }}
                <a href="https://one.dash.cloudflare.com" target="_blank" class="underline">Cloudflare Zero Trust</a>{{ t('pointItToYourCustomDomain') }} <code class="font-mono">proxy.yourdomain.com</code>{{ t('andPasteTheTokenInThe') }} <router-link to="/tunnel" class="underline">{{ t('tunnelSettings') }}</router-link>
              </li>
              <li>{{ t('useNgrokWithAnAssignedDomain') }}</li>
            </ul>
          </div>

          <!-- CLI providers note -->
          <div class="rounded-lg p-4 border"
               :class="props.theme === 'light'
                 ? 'bg-gray-50 border-gray-200'
                 : 'bg-zinc-900/50 border-zinc-800/50'">
            <p class="text-sm font-semibold mb-1.5"
               :class="props.theme === 'light' ? 'text-gray-800' : 'text-gray-300'">
              {{ t('cliProvidersRequireTheCLITool') }}
            </p>
            <p class="text-xs leading-relaxed"
               :class="props.theme === 'light' ? 'text-gray-500' : 'text-gray-400'">
              {{ t('for') }} <code class="font-mono">cc/*</code> {{ t('modelsYouNeed') }} <code class="font-mono">claude</code> {{ t('cliInstalledAndAuthenticatedFor') }} <code class="font-mono">codex/*</code> {{ t('modelsYouNeed') }} <code class="font-mono">codex</code> {{ t('cliAPIProviders') }}<code class="font-mono">anthropic/*</code>, <code class="font-mono">openai/*</code>{{ t('etcOnlyNeedAnAPIKey') }}
            </p>
          </div>
        </div>
      </div>

      <!-- Tech Stack -->
      <div class="xl:col-span-2 dashboard-card p-6">
        <h3 class="text-sm font-semibold uppercase tracking-wider mb-3"
            :class="props.theme === 'light' ? 'text-gray-700' : 'text-white'">{{ t('builtWith') }}</h3>
        <div class="flex flex-wrap gap-2">
          <span v-for="tech in ['Go', 'Vue 3', 'Tailwind CSS', 'SQLite', 'Cloudflare Tunnel', 'OpenAI API']"
                :key="tech"
                class="text-xs px-2.5 py-1 rounded-full"
                :class="props.theme === 'light'
                  ? 'bg-gray-100 text-gray-600'
                  : 'bg-zinc-900 text-gray-400'">
            {{ tech }}
          </span>
        </div>
      </div>
    </div>
  </div>
</template>
