<script setup>
const props = defineProps({ theme: String })

const version = import.meta.env.VITE_APP_VERSION || 'dev'
</script>

<template>
  <div>
    <div class="mb-6">
      <h2 class="text-2xl font-bold" :class="props.theme === 'light' ? 'text-gray-900' : 'text-white'">About</h2>
      <p class="text-sm mt-1" :class="props.theme === 'light' ? 'text-gray-500' : 'text-gray-500'">
        Code Proxy {{ version }}
      </p>
    </div>

    <div class="space-y-6 max-w-2xl">
      <!-- Project -->
      <div class="border rounded-xl p-6"
           :class="props.theme === 'light' ? 'bg-white border-gray-200' : 'bg-zinc-900 border-zinc-800/40'">
        <div class="flex items-center gap-3 mb-4">
          <div class="w-12 h-12 rounded-xl bg-blue-500/20 flex items-center justify-center">
            <span class="text-blue-400 text-lg font-bold">CP</span>
          </div>
          <div>
            <h3 class="text-lg font-bold" :class="props.theme === 'light' ? 'text-gray-900' : 'text-white'">Code Proxy</h3>
            <p class="text-xs" :class="props.theme === 'light' ? 'text-gray-400' : 'text-gray-500'">{{ version }} &middot; MIT License</p>
          </div>
        </div>
        <p class="text-sm leading-relaxed" :class="props.theme === 'light' ? 'text-gray-600' : 'text-gray-400'">
          A unified proxy that lets you use Claude Code, OpenAI Codex, Gemini and other AI coding agents
          through any OpenAI-compatible client — like Cursor, VS Code, or any tool that speaks the OpenAI API.
          Route CLI subscriptions and API keys through a single endpoint, track usage, and manage access for your team.
        </p>
      </div>

      <section class="border rounded-xl p-6 space-y-3 text-sm"
               :class="props.theme === 'light' ? 'bg-white border-gray-200 text-gray-700' : 'bg-zinc-900 border-zinc-800 text-gray-300'">
        <h3 class="font-semibold uppercase tracking-wider">Project credits</h3>
        <p>Original author · <a class="underline" href="https://github.com/rodrigorodriguescosta/code-proxy">Rodrigo Rodrigues</a></p>
        <p>Independent fork maintained by <a class="underline" href="https://github.com/fengyuzhe1201/code-proxy">fengyuzhe1201</a></p>
        <div class="flex flex-wrap gap-4 text-blue-500">
          <a href="https://github.com/fengyuzhe1201/code-proxy/releases">Releases</a>
          <a href="https://github.com/fengyuzhe1201/code-proxy/blob/main/LICENSE">MIT license</a>
          <a href="/frontend-licenses.md">Frontend licenses</a>
        </div>
      </section>

      <!-- Important Notes -->
      <div class="border rounded-xl p-6"
           :class="props.theme === 'light' ? 'bg-white border-gray-200' : 'bg-zinc-900 border-zinc-800/40'">
        <h3 class="text-sm font-semibold uppercase tracking-wider mb-4"
            :class="props.theme === 'light' ? 'text-gray-700' : 'text-white'">Important Notes</h3>

        <div class="space-y-4">
          <!-- Cursor localhost warning -->
          <div class="rounded-lg p-4 border"
               :class="props.theme === 'light'
                 ? 'bg-amber-50 border-amber-200'
                 : 'bg-amber-500/5 border-amber-500/20'">
            <p class="text-sm font-semibold mb-1.5"
               :class="props.theme === 'light' ? 'text-amber-800' : 'text-amber-400'">
              Cursor does not support localhost
            </p>
            <p class="text-xs leading-relaxed"
               :class="props.theme === 'light' ? 'text-amber-700' : 'text-amber-300/80'">
              Cursor requires a <strong>public URL</strong> for the OpenAI Base URL — <code class="font-mono">http://localhost:3456</code> will not work.
              Use the API-only Tunnel page. Keep the dashboard port private.
            </p>
          </div>

          <!-- Tunnel URL problem -->
          <div class="rounded-lg p-4 border"
               :class="props.theme === 'light'
                 ? 'bg-blue-50 border-blue-200'
                 : 'bg-blue-500/5 border-blue-500/20'">
            <p class="text-sm font-semibold mb-1.5"
               :class="props.theme === 'light' ? 'text-blue-800' : 'text-blue-400'">
              Cloudflare Quick Tunnel URLs change on every restart
            </p>
            <p class="text-xs leading-relaxed mb-2"
               :class="props.theme === 'light' ? 'text-blue-700' : 'text-blue-300/80'">
              The built-in Cloudflare "Quick Tunnel" generates a random <code class="font-mono">*.trycloudflare.com</code> URL
              that changes every time you restart the tunnel. This means you'll have to update Cursor's settings each time.
            </p>
            <p class="text-xs font-semibold mb-1"
               :class="props.theme === 'light' ? 'text-blue-800' : 'text-blue-300'">
              Solutions for a fixed URL:
            </p>
            <ul class="text-xs space-y-1.5 list-disc list-inside"
                :class="props.theme === 'light' ? 'text-blue-700' : 'text-blue-300/80'">
              <li>
                <strong>Cloudflare Named Tunnel</strong> — create a tunnel in
                <a href="https://one.dash.cloudflare.com" target="_blank" class="underline">Cloudflare Zero Trust</a>,
                point it to your custom domain (e.g. <code class="font-mono">proxy.yourdomain.com</code>),
                and paste the token in the <router-link to="/tunnel" class="underline">Tunnel settings</router-link>
              </li>
              <li>Use ngrok with an assigned domain or enable Tailscale Funnel on this device.</li>
            </ul>
          </div>

          <!-- CLI providers note -->
          <div class="rounded-lg p-4 border"
               :class="props.theme === 'light'
                 ? 'bg-gray-50 border-gray-200'
                 : 'bg-zinc-900/50 border-zinc-800/50'">
            <p class="text-sm font-semibold mb-1.5"
               :class="props.theme === 'light' ? 'text-gray-800' : 'text-gray-300'">
              CLI providers require the CLI tool installed
            </p>
            <p class="text-xs leading-relaxed"
               :class="props.theme === 'light' ? 'text-gray-500' : 'text-gray-400'">
              For <code class="font-mono">cc/*</code> models you need <code class="font-mono">claude</code> CLI installed and authenticated.
              For <code class="font-mono">codex/*</code> models you need <code class="font-mono">codex</code> CLI.
              API providers (<code class="font-mono">anthropic/*</code>, <code class="font-mono">openai/*</code>, etc.) only need an API key or OAuth — no CLI required.
            </p>
          </div>
        </div>
      </div>

      <!-- Tech Stack -->
      <div class="border rounded-xl p-6"
           :class="props.theme === 'light' ? 'bg-white border-gray-200' : 'bg-zinc-900 border-zinc-800/40'">
        <h3 class="text-sm font-semibold uppercase tracking-wider mb-3"
            :class="props.theme === 'light' ? 'text-gray-700' : 'text-white'">Built With</h3>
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
