<script setup>
defineProps({ tone: String })
</script>

<template>
  <span class="badge inline-flex items-center gap-1.5" :class="tone">
    <span aria-hidden="true" class="size-1.5 rounded-full bg-current"></span>
    <slot />
  </span>
</template>

<style scoped>
.badge.info{color:var(--accent)}
.badge.warning{color:var(--warning)}
.badge:is(.info,.warning){background:color-mix(in srgb,currentColor 10%,transparent)}
</style>
