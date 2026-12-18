<script setup>
import { useI18n } from 'vue-i18n'
defineProps({ model: String })
const { t } = useI18n()
</script>

<template>
  <router-link class="text-sm text-[var(--accent)] hover:underline" :to="{ path: '/', query: { model } }">
    {{ t('testInQuick') }} ↗
  </router-link>
</template>
