<script setup lang="ts">
import { onBeforeUnmount, onMounted } from 'vue'
import Icon from './Icon.vue'

withDefaults(defineProps<{ title: string; width?: number }>(), { width: 560 })
const emit = defineEmits<{ close: [] }>()
function esc(e: KeyboardEvent) {
  if (e.key === 'Escape') emit('close')
}
onMounted(() => document.addEventListener('keydown', esc))
onBeforeUnmount(() => document.removeEventListener('keydown', esc))
</script>

<template>
  <Teleport to="body">
    <div class="overlay" @pointerdown.self="emit('close')">
      <div class="dialog matte" role="dialog" aria-modal="true" :aria-label="title" :style="{ width: `min(${width}px, calc(100vw - 32px))` }">
        <header class="dh">
          <h2>{{ title }}</h2>
          <button class="icon-btn" title="Close" @click="emit('close')"><Icon name="x" /></button>
        </header>
        <div class="db scroll"><slot /></div>
        <footer v-if="$slots.footer" class="df"><slot name="footer" /></footer>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.overlay {
  position: fixed;
  inset: 0;
  z-index: 80;
  display: grid;
  place-items: center;
  background: rgb(22 28 10 / 0.28);
  backdrop-filter: blur(3px);
  animation: fadein 0.16s ease;
}
.dialog {
  max-height: calc(100vh - 48px);
  display: flex;
  flex-direction: column;
  border-radius: var(--radius-xl);
  background-color: var(--surface-2);
  box-shadow: var(--orbiq-shadow-lg);
  animation: rise 0.22s cubic-bezier(0.2, 0.8, 0.3, 1.05);
}
.dh {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 20px 20px 6px 24px;
}
.dh h2 {
  font-size: 19px;
  font-weight: 600;
  letter-spacing: -0.015em;
}
.db {
  padding: 10px 24px 8px;
  min-height: 0;
}
.df {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 14px 20px 18px;
  border-top: 1px solid var(--line);
}
@keyframes fadein {
  from {
    opacity: 0;
  }
}
@keyframes rise {
  from {
    opacity: 0;
    transform: translateY(10px) scale(0.985);
  }
}
</style>
