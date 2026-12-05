<script setup lang="ts">
// Anchored popover: opens below (or above when there is no room), closes on outside click / Escape.
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'

const props = withDefaults(defineProps<{ open: boolean; align?: 'start' | 'end'; width?: number }>(), { align: 'start', width: 300 })
const emit = defineEmits<{ close: [] }>()
const root = ref<HTMLElement>()
const panel = ref<HTMLElement>()
const up = ref(false)

function outside(e: PointerEvent) {
  if (root.value && !root.value.contains(e.target as Node)) emit('close')
}
function esc(e: KeyboardEvent) {
  if (e.key === 'Escape') emit('close')
}
watch(
  () => props.open,
  async (o) => {
    if (o) {
      document.addEventListener('pointerdown', outside, true)
      document.addEventListener('keydown', esc)
      await nextTick()
      const r = root.value?.getBoundingClientRect()
      const h = panel.value?.offsetHeight ?? 0
      up.value = !!r && r.bottom + h + 12 > window.innerHeight && r.top > h + 12
    } else {
      document.removeEventListener('pointerdown', outside, true)
      document.removeEventListener('keydown', esc)
    }
  },
)
onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', outside, true)
  document.removeEventListener('keydown', esc)
})
</script>

<template>
  <div ref="root" class="pop-root">
    <slot name="trigger" />
    <Transition name="pop">
      <div v-if="open" ref="panel" class="pop matte" :class="[align, { up }]" :style="{ width: width + 'px' }">
        <slot />
      </div>
    </Transition>
  </div>
</template>

<style scoped>
.pop-root {
  position: relative;
  display: inline-flex;
}
.pop {
  position: absolute;
  top: calc(100% + 6px);
  z-index: 40;
  border-radius: 16px;
  box-shadow: var(--orbiq-shadow-lg);
  background-color: var(--surface-2);
  padding: 6px;
  max-height: min(420px, 70vh);
  display: flex;
  flex-direction: column;
}
.pop.up {
  top: auto;
  bottom: calc(100% + 6px);
}
.pop.start {
  left: 0;
}
.pop.end {
  right: 0;
}
</style>
