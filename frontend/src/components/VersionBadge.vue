<script setup>
import { build } from '../build.js'

defineProps({ theme: String })
const colors = {
  stable: ['bg-emerald-500/10 text-emerald-700', 'bg-emerald-500/10 text-emerald-400'],
  preview: ['bg-amber-500/10 text-amber-700', 'bg-amber-500/10 text-amber-400'],
  dev: ['bg-blue-500/10 text-blue-700', 'bg-blue-500/10 text-blue-400'],
}
</script>

<template>
  <span class="inline-flex items-center gap-1.5 whitespace-nowrap text-[10px] leading-4" :title="build.version">
    <span v-if="build.short !== 'dev'">{{ build.short }}</span>
    <span class="rounded px-1 text-[9px] font-semibold tracking-wide" :class="colors[build.channel][theme === 'light' ? 0 : 1]">{{ build.label }}</span>
  </span>
</template>
