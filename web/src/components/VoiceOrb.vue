<script setup lang="ts">
import { computed } from 'vue'
import { orbBackground } from '../lib/orb'

const props = withDefaults(defineProps<{ id: string; size?: number; playing?: boolean }>(), { size: 32 })
const bg = computed(() => orbBackground(props.id || 'none'))
</script>

<template>
  <span class="orb" :class="{ playing }" :style="{ width: size + 'px', height: size + 'px', background: bg }" aria-hidden="true"></span>
</template>

<style scoped>
.orb {
  position: relative;
  display: inline-block;
  flex: none;
  border-radius: 50%;
  overflow: hidden;
  box-shadow:
    inset 0 -2px 6px rgb(20 30 5 / 0.25),
    inset 0 1px 2px rgb(255 255 255 / 0.4),
    0 1px 3px rgb(30 40 10 / 0.18);
  isolation: isolate;
}
.orb::after {
  content: '';
  position: absolute;
  inset: 0;
  background-image: var(--grain);
  mix-blend-mode: overlay;
  opacity: 0.85;
}
.orb.playing {
  animation: breathe 1.6s ease-in-out infinite;
}
@keyframes breathe {
  50% {
    transform: scale(1.06);
    filter: saturate(1.25);
  }
}
</style>
