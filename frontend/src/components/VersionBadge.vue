<script setup>
import { build } from '../build.js'

</script>

<template>
  <span class="inline-flex items-center gap-1.5 whitespace-nowrap text-[10px] leading-4" :title="build.version">
    <span v-if="build.short !== 'dev'">{{ build.short }}</span>
    <span class="rounded px-1 text-[9px] font-semibold tracking-wide" :class="build.channel">{{ build.label }}</span>
  </span>
</template>

<style scoped>
.dev,.preview,.stable{background:color-mix(in srgb,currentColor 10%,transparent)}
.stable{color:var(--ok)}
.preview{color:var(--warning)}
.dev{color:var(--accent)}
</style>
