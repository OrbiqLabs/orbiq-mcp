<script setup lang="ts">
import { computed } from 'vue'
import { orbBackground, voiceInitials } from '../lib/orb'

const props = withDefaults(defineProps<{ id: string; name?: string; size?: number; playing?: boolean }>(), { size: 32 })
const bg = computed(() => orbBackground(props.id || 'none'))
const initials = computed(() => (props.size >= 22 ? voiceInitials(props.name) : ''))
const fontSize = computed(() => {
  const ratio = initials.value.length > 1 ? 0.34 : 0.42
  return Math.max(9, Math.round(props.size * ratio)) + 'px'
})
</script>

<template>
  <span
    class="orb"
    :class="{ playing }"
    :style="{ width: size + 'px', height: size + 'px', background: bg }"
    aria-hidden="true"
  >
    <span v-if="initials" class="ini" :style="{ fontSize }">{{ initials }}</span>
  </span>
</template>

<style scoped>
.orb {
  position: relative;
  display: inline-grid;
  place-items: center;
  flex: none;
  border-radius: 50%;
  box-shadow:
    inset 0 -2px 6px rgb(18 28 6 / 0.28),
    inset 0 1px 1.5px rgb(255 255 255 / 0.45),
    0 1px 3px rgb(24 36 8 / 0.16);
  isolation: isolate;
  user-select: none;
}
.orb::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: inherit;
  background: radial-gradient(circle at 30% 24%, rgb(255 255 255 / 0.28), transparent 58%);
  pointer-events: none;
}
.ini {
  position: relative;
  z-index: 1;
  font-family: var(--font-sans);
  font-weight: 600;
  line-height: 1;
  letter-spacing: -0.02em;
  color: rgb(255 255 255 / 0.95);
  text-shadow: 0 1px 2px rgb(14 22 6 / 0.42);
}
.orb.playing {
  animation: orb-halo 1.5s ease-out infinite;
}
@keyframes orb-halo {
  0% {
    box-shadow:
      inset 0 -2px 6px rgb(18 28 6 / 0.28),
      inset 0 1px 1.5px rgb(255 255 255 / 0.45),
      0 0 0 0 rgb(105 148 42 / 0.48);
  }
  70% {
    box-shadow:
      inset 0 -2px 6px rgb(18 28 6 / 0.28),
      inset 0 1px 1.5px rgb(255 255 255 / 0.45),
      0 0 0 7px rgb(105 148 42 / 0);
  }
  100% {
    box-shadow:
      inset 0 -2px 6px rgb(18 28 6 / 0.28),
      inset 0 1px 1.5px rgb(255 255 255 / 0.45),
      0 0 0 0 rgb(105 148 42 / 0);
  }
}
</style>
