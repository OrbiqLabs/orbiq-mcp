<script setup lang="ts">
import Icon from './Icon.vue'
import { store, dismissToast } from '../store'
</script>

<template>
  <div class="toasts" role="status" aria-live="polite">
    <TransitionGroup name="pop">
      <div v-for="t in store.toasts" :key="t.id" class="toast" :class="t.kind" @click="dismissToast(t.id)">
        <Icon :name="t.kind === 'error' ? 'alert' : t.kind === 'ok' ? 'check' : 'sparkles'" :size="16" />
        <span>{{ t.text }}</span>
      </div>
    </TransitionGroup>
  </div>
</template>

<style scoped>
.toasts {
  position: fixed;
  top: 16px;
  right: 16px;
  z-index: 100;
  display: grid;
  gap: 8px;
  width: min(380px, calc(100vw - 32px));
}
.toast {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  padding: 11px 14px;
  border-radius: 14px;
  background: var(--btn-dark);
  color: var(--btn-dark-ink);
  font-size: 13px;
  line-height: 1.45;
  box-shadow: var(--orbiq-shadow-lg);
  cursor: pointer;
}
.toast :deep(.icon) {
  margin-top: 1px;
}
.toast.error :deep(.icon) {
  color: #f0a08c;
}
.toast.ok :deep(.icon) {
  color: var(--av-300);
}
</style>
