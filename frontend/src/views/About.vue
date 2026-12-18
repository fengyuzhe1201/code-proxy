<script setup>
import { useI18n } from 'vue-i18n'
import { build } from '../build.js'
import { copyText } from '../feedback.js'
import VersionBadge from '../components/VersionBadge.vue'
import PageHeader from '../components/PageHeader.vue'

const { t, locale } = useI18n()
const repo = 'https://github.com/fengyuzhe1201/code-proxy'
const info = [`Code Proxy ${build.version}`, build.channel + (build.lts ? ' LTS' : ''), build.commit, build.time].filter(Boolean).join(' · ')
const resources = [
  ['releases', repo + '/releases'], ['mitLicenseLabel', repo + '/blob/main/LICENSE'],
  ['frontendLicenses', '/frontend-licenses.md']
]
const links = [
  ['quickStart', '/', 'guideSetup'], ['providers', '/providers', 'guideProviders'],
  ['tunnels', '/tunnel', 'guideTunnel'], ['logsLabel', '/logs', 'guideLogs']
]
</script>

<template>
  <div class="text-sm">
    <PageHeader :title="t('about')" :description="t('aboutIntro')">
      <button class="btn" @click="copyText(info)">{{ t('copyBuild') }}</button>
    </PageHeader>
    <div class="grid gap-5 lg:grid-cols-2">
      <section class="dashboard-card p-5 space-y-4 min-w-0">
        <div class="flex flex-wrap items-center gap-3">
          <strong class="text-lg">Code Proxy</strong>
          <VersionBadge />
        </div>
        <dl class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-3">
          <dt>{{ t('fullVersion') }}</dt>
          <dd class="font-mono break-all">{{ build.version }}</dd>
          <dt>{{ t('buildChannel') }}</dt>
          <dd class="capitalize">{{ build.channel }}{{ build.lts ? ' · LTS' : '' }}</dd>
          <template v-if="build.commit">
            <dt>{{ t('buildCommit') }}</dt>
            <dd><a class="font-mono" :href="repo + '/commit/' + build.commit" target="_blank" rel="noopener noreferrer" :title="build.commit">{{ build.commit.slice(0, 12) }} ↗</a></dd>
          </template>
          <template v-if="build.time">
            <dt>{{ t('buildTime') }}</dt>
            <dd><time :datetime="build.time">{{ new Date(build.time).toLocaleString(locale) }}</time></dd>
          </template>
        </dl>
        <p class="muted">{{ t('copyBuildHint') }}</p>
      </section>
      <section class="dashboard-card p-5 space-y-4">
        <h3 class="font-semibold">{{ t('projectCredits') }}</h3>
        <p>{{ t('originalAuthor') }} <a href="https://github.com/rodrigorodriguescosta/code-proxy" target="_blank" rel="noopener noreferrer">Rodrigo Rodrigues ↗</a></p>
        <p>{{ t('independentForkMaintainedBy') }} <a :href="repo" target="_blank" rel="noopener noreferrer">fengyuzhe1201 ↗</a></p>
        <div class="flex flex-wrap gap-3 pt-3 border-t border-[var(--line)]">
          <a v-for="[label,url] in resources" :key="label" :href="url" target="_blank" rel="noopener noreferrer">{{ t(label) }} ↗</a>
        </div>
      </section>
      <section class="dashboard-card lg:col-span-2 p-5">
        <h3 class="font-semibold mb-3">{{ t('helpLinks') }}</h3>
        <div class="grid sm:grid-cols-2 gap-3">
          <router-link v-for="[label,path,hint] in links" :key="path" :to="path" class="rounded-lg p-4 bg-[var(--inset)]">
            {{ t(label) }} ↗
            <p class="muted mt-1">{{ t(hint) }}</p>
          </router-link>
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
dt{color:var(--muted)}
a{color:var(--accent)}
a:hover{text-decoration:underline}
</style>
