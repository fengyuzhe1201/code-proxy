<script setup>
import { ref, computed } from 'vue'
import CopySnippet from './CopySnippet.vue'
const props = defineProps({ base: String, model: String, remote: Boolean, ready: Boolean })
const tab = ref('Cursor')
const clients = ['Cursor', 'Cline', 'Python', 'cURL', 'Claude Code', 'Codex CLI']
const payload = computed(() => JSON.stringify({model: props.model, messages: [{role:'user',content:'Reply only with PONG'}], stream:false}))
const quote = s => "'" + s.replaceAll("'", "'\\''") + "'"
const curl = computed(() => 'curl -fsS ' + quote(props.base + '/chat/completions') +
  ' -H "Authorization: Bearer ${CODE_PROXY_API_KEY:?Set CODE_PROXY_API_KEY first}" -H "Content-Type: application/json" -d ' + quote(payload.value))
const python = computed(() => [
  'import os, urllib.request',
  'request = urllib.request.Request(',
  '    ' + JSON.stringify(props.base + '/chat/completions') + ',',
  '    data=' + JSON.stringify(payload.value) + '.encode(),',
  '    headers={"Authorization": "Bearer " + os.environ["CODE_PROXY_API_KEY"],',
  '             "Content-Type": "application/json"},',
  ')',
  'with urllib.request.urlopen(request, timeout=90) as response:',
  '    print(response.read().decode())'
].join('\n'))
</script>

<template>
  <section class="panel space-y-3">
    <h3 class="font-semibold text-base">Client setup</h3>
    <div class="flex flex-wrap gap-2" aria-label="Client">
      <button v-for="item in clients" :key="item" :aria-pressed="tab === item" @click="tab = item">{{ item }}</button>
    </div>
    <p v-if="tab === 'Claude Code' || tab === 'Codex CLI'">
      Code Proxy can run {{ tab }} as a provider. As a client it needs {{ tab === 'Claude Code' ? 'Anthropic Messages (/v1/messages)' : 'Responses (/v1/responses)' }}, which this server does not expose. Use a Chat Completions client to call the selected model.
    </p>
    <template v-else-if="tab === 'Cursor'">
      <p v-if="!remote">Choose a public tunnel in step 3 for requests sent by Cursor’s servers. Local addresses only work on this computer.</p>
      <p>In Settings → Models → API Keys, enter the Code Proxy key under OpenAI. Enable Override OpenAI Base URL and paste the full Base URL including /v1. Add the exact model ID above and select it in chat.</p>
      <p>Use a Chat Completions model. Features requiring the Responses API are unavailable.</p>
    </template>
    <p v-else-if="tab === 'Cline'">Choose OpenAI Compatible in the provider settings. Paste the Base URL, API key and model ID above. Start a task with “Reply only with PONG” to check basic chat before using tools.</p>
    <template v-else-if="ready">
      <p>Set CODE_PROXY_API_KEY privately in your environment. Running this {{ tab === 'Python' ? 'Python 3' : 'shell' }} example sends one request. Look for PONG in the JSON response.</p>
      <CopySnippet :key="tab" :text="tab === 'Python' ? python : curl" />
    </template>
    <p v-else>Complete steps 1–3 to generate an example for your configuration.</p>
  </section>
</template>

<style scoped>
button{cursor:pointer;font-size:13px;padding:6px 12px;border-radius:8px;border:1px solid var(--line)}
button[aria-pressed=true],button:hover{color:var(--accent);border-color:var(--accent);background:var(--inset)}
p{font-size:13px;color:var(--muted);line-height:1.65}
</style>
