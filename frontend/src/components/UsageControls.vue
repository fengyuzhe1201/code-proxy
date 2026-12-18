<script setup>
import { useI18n } from 'vue-i18n'
import PeriodSelector from './PeriodSelector.vue'

const { t } = useI18n()
const period = defineModel({ type:String, required:true })
defineProps({ loading:Boolean })
defineEmits(['load'])
</script>

<template>
  <div class="flex gap-2 flex-wrap items-center">
    <PeriodSelector v-model="period" @change="$emit('load')" />
    <button class="btn" :disabled="loading" @click="$emit('load')">{{ t('refresh') }}</button>
  </div>
</template>
