<script setup>
import { onMounted, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'

defineProps({ title: { type: String, required: true }, wide: Boolean })
defineEmits(['close'])
const { t } = useI18n()
const dialog = ref()
onMounted(() => dialog.value.showModal())
onBeforeUnmount(() => dialog.value.close())
</script>

<template>
  <Teleport to="body">
    <dialog ref="dialog" :aria-label="title" class="dashboard-card" :class="{ wide }"
            @cancel.prevent="$emit('close')" @click.self="$emit('close')">
      <div class="p-4 sm:p-5">
        <header class="flex items-center justify-between gap-3 mb-4">
          <h3 class="text-base font-semibold">{{ title }}</h3>
          <button type="button" class="size-8 shrink-0 rounded-lg text-xl hover:bg-[var(--inset)]"
                  :aria-label="t('closeDialog')" @click="$emit('close')">×</button>
        </header>
        <slot />
      </div>
    </dialog>
  </Teleport>
</template>

<style scoped>
dialog{margin:auto;color:var(--cp-text);width:min(28rem,100vw - 32px);max-height:90dvh;overflow:auto;box-shadow:0 18px 60px #0003;overflow-wrap:anywhere}
dialog.wide{width:min(36rem,100vw - 32px)}
</style>
