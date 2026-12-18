<script setup>
import { ref, computed, watch } from 'vue'
import ModeSelect from './ModeSelect.vue'
import CopySnippet from './CopySnippet.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const props = defineProps({ keyMode: { type: String, default: 'stateless' }, base: String, model: String, remote: Boolean, ready: Boolean })
const tab = ref('Cursor')
const clients = ['Cursor', 'Cline', 'Python', 'cURL', 'Claude Code', 'Codex CLI']
const mode = ref(props.keyMode)
watch(() => props.keyMode, v => { mode.value = v })
const isCodex = computed(() => /^(cli-codex|codex|cx)\//.test(props.model))
const session = computed(() => isCodex.value && mode.value === 'session')
const override = computed(() => isCodex.value && mode.value !== props.keyMode)
const payload = computed(() => JSON.stringify({model: props.model, messages: [{role:'user',content:'Reply only with PONG'}], stream:false}))
const quote = s => "'" + s.replaceAll("'", "'\\''") + "'"
const curl = computed(() => 'curl -fsS ' + quote(props.base + '/chat/completions') +
  ' -H "Authorization: Bearer ${CODE_PROXY_API_KEY:?Set CODE_PROXY_API_KEY first}" -H "Content-Type: application/json" -d ' + quote(payload.value) +
  (override.value ? ` -H "X-Code-Proxy-Mode: ${mode.value}"` : ''))
const python = computed(() => [
  'import os, urllib.request',
  'request = urllib.request.Request(',
  '    ' + JSON.stringify(props.base + '/chat/completions') + ',',
  '    data=' + JSON.stringify(payload.value) + '.encode(),',
  '    headers={"Authorization": "Bearer " + os.environ["CODE_PROXY_API_KEY"],',
  ...(override.value ? [`             "X-Code-Proxy-Mode": "${mode.value}",`] : []),
  '             "Content-Type": "application/json"},',
  ')',
  'with urllib.request.urlopen(request, timeout=90) as response:',
  '    print(response.read().decode())'
].join('\n'))
</script>

<template>
  <section class="dashboard-card space-y-3">
    <h3 class="font-semibold text-base">{{ t('clientSetup') }}</h3>
    <div class="flex flex-wrap gap-2" :aria-label="t('client')">
      <button v-for="item in clients" :key="item" :aria-pressed="tab === item" @click="tab = item">{{ item }}</button>
    </div>
    <div v-if="isCodex" class="space-y-2">
      <div class="flex flex-wrap items-center gap-3">
        <span class="text-sm font-medium">{{ t('codexMode') }}</span>
        <ModeSelect class="w-60 max-w-full" v-model="mode" />
      </div>
      <p>{{ t(session ? 'sessionHelp' : 'statelessHelp') }}</p>
      <p>{{ t('keyDefault', { mode: keyMode === 'session' ? t('modeSession') : t('modeStateless') }) }} <router-link to="/keys">{{ t('apiKeys') }}</router-link></p>
      <CopySnippet v-if="override" :text="`X-Code-Proxy-Mode: ${mode}`" />
    </div>
    <p v-if="tab === 'Claude Code' || tab === 'Codex CLI'">
      {{ t('codeProxyCanRun') }} {{ tab }} {{ t('asAProviderAsAClient') }} {{ tab === 'Claude Code' ? 'Anthropic Messages (/v1/messages)' : 'Responses (/v1/responses)' }}{{ t('whichThisServerDoesNotExpose') }}
    </p>
    <template v-else-if="tab === 'Cursor'">
      <p v-if="!remote">{{ t('chooseAPublicTunnelInStep') }}</p>
      <p>{{ t('inSettingsModelsAPIKeysEnter') }}</p>
      <p>{{ t('useAChatCompletionsModelFeatures') }}</p>
    </template>
    <p v-else-if="tab === 'Cline'">{{ t('chooseOpenAICompatibleInTheProvider') }}</p>
    <template v-else-if="ready">
      <p>{{ t('setCODEPROXYAPIKEYPrivately') }} {{ tab === 'Python' ? 'Python 3' : 'shell' }} {{ t('exampleSendsOneRequestLookFor') }}</p>
      <CopySnippet :key="tab" :text="tab === 'Python' ? python : curl" />
    </template>
    <p v-else>{{ t('completeSteps13ToGenerate') }}</p>
  </section>
</template>

<style scoped>
button{cursor:pointer;font-size:13px;padding:6px 12px;border-radius:8px;border:1px solid var(--line)}
button[aria-pressed=true],button:hover{color:var(--accent);border-color:var(--accent);background:var(--inset)}
p{font-size:13px;color:var(--muted);line-height:1.65}
</style>
