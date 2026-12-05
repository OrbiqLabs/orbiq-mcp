<script setup lang="ts">
// Viewport-clamped popover teleported to body so scrolling ancestors never clip it.
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'

const props = withDefaults(defineProps<{ open: boolean; align?: 'start' | 'end'; width?: number }>(), { align: 'start', width: 300 })
const emit = defineEmits<{ close: [] }>()
const root = ref<HTMLElement>()
const panel = ref<HTMLElement>()
const stylePos = ref<Record<string, string>>({})

function reposition() {
  const tr = root.value?.getBoundingClientRect()
  if (!tr) return
  const pad = 10
  const w = Math.min(props.width, window.innerWidth - pad * 2)
  const h = panel.value?.offsetHeight || 280
  let left = props.align === 'end' ? tr.right - w : tr.left
  left = Math.max(pad, Math.min(window.innerWidth - w - pad, left))

  const roomBelow = window.innerHeight - tr.bottom - pad
  const roomAbove = tr.top - pad
  let top = tr.bottom + 6
  let maxH = Math.min(420, Math.max(160, roomBelow - 6))
  if (roomBelow < Math.min(h, 240) && roomAbove > roomBelow) {
    maxH = Math.min(420, Math.max(160, roomAbove - 6))
    top = Math.max(pad, tr.top - Math.min(h, maxH) - 6)
  }
  stylePos.value = {
    width: `${Math.round(w)}px`,
    left: `${Math.round(left)}px`,
    top: `${Math.round(top)}px`,
    maxHeight: `${Math.round(maxH)}px`,
  }
}

function outside(e: PointerEvent) {
  const t = e.target as Node
  if (root.value?.contains(t) || panel.value?.contains(t)) return
  emit('close')
}
function esc(e: KeyboardEvent) {
  if (e.key === 'Escape') emit('close')
}
function onScroll(e: Event) {
  const t = e.target as Node | null
  if (t && panel.value?.contains(t)) return
  reposition()
}
function onResize() {
  emit('close')
}

function attach() {
  document.addEventListener('pointerdown', outside, true)
  document.addEventListener('keydown', esc)
  document.addEventListener('scroll', onScroll, true)
  window.addEventListener('resize', onResize)
}
function detach() {
  document.removeEventListener('pointerdown', outside, true)
  document.removeEventListener('keydown', esc)
  document.removeEventListener('scroll', onScroll, true)
  window.removeEventListener('resize', onResize)
}

watch(
  () => props.open,
  async (o) => {
    if (o) {
      attach()
      await nextTick()
      reposition()
      await nextTick()
      reposition()
    } else {
      detach()
    }
  },
)
onBeforeUnmount(detach)
</script>

<template>
  <div ref="root" class="pop-root">
    <slot name="trigger" />
    <Teleport to="body">
      <Transition name="pop">
        <div v-if="open" ref="panel" class="pop matte" :style="stylePos">
          <slot />
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<style scoped>
.pop-root {
  position: relative;
  display: inline-flex;
}
.pop {
  position: fixed;
  z-index: 70;
  border-radius: 16px;
  box-shadow:
    0 0 0 1px var(--glass-ring),
    inset 0 1px 0 var(--glass-highlight),
    var(--orbiq-shadow-lg);
  background: var(--surface-solid);
  padding: 6px;
  display: flex;
  flex-direction: column;
}
</style>
