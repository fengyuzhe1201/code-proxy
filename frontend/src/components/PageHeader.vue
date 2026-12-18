<script setup>
defineProps({
  title: { type: String, required: true },
  description: { type: String, required: true }
})
</script>

<template>
  <header class="flex flex-wrap items-center justify-between gap-3 mb-5 sm:mb-6">
    <div>
      <h2 class="text-xl sm:text-2xl font-bold text-[var(--cp-text)]">{{ title }}</h2>
      <p class="mt-1 text-sm text-[var(--muted)]">{{ description }}</p>
    </div>
    <slot />
  </header>
</template>
