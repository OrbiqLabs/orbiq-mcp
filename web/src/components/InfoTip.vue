<script setup lang="ts">
// Accessible interactive parameter tooltip:
// - mode="float" (Playground): Teleported to body with viewport clamping; opens on hover (intent), focus, or click.
// - mode="inline" (MCP App iframes): Explicit click/keyboard disclosure toggle only (prevents hover layout jump loops).
import { nextTick, onBeforeUnmount, ref, useId } from 'vue'
import Icon from './Icon.vue'

const props = withDefaults(
  defineProps<{
    label: string
    apiKey?: string
    summary: string
    recommended?: string
    engineNote?: string
    caution?: string
    mode?: 'float' | 'inline'
  }>(),
  { mode: 'float' },
)

const open = ref(false)
const trigger = ref<HTMLButtonElement>()
const card = ref<HTMLElement>()
const pos = ref({ top: '0px', left: '0px' })
const tipId = useId()
let closeTimer = 0
let pinned = false

function clearTimer() {
  if (closeTimer) {
    clearTimeout(closeTimer)
    closeTimer = 0
  }
}

async function positionFloat() {
  if (props.mode !== 'float' || !open.value) return
  await nextTick()
  const tr = trigger.value?.getBoundingClientRect()
  const el = card.value
  if (!tr || !el) return
  const w = el.offsetWidth || 280
  const h = el.offsetHeight || 120
  const pad = 12
  let left = tr.left + tr.width / 2 - w / 2
  left = Math.max(pad, Math.min(window.innerWidth - w - pad, left))
  const roomBelow = window.innerHeight - tr.bottom - pad
  const roomAbove = tr.top - pad
  let top = tr.bottom + 8
  if (roomBelow < h && roomAbove > roomBelow) {
    top = Math.max(pad, tr.top - h - 8)
  } else {
    top = Math.min(window.innerHeight - h - pad, top)
  }
  pos.value = { top: `${Math.round(top)}px`, left: `${Math.round(left)}px` }
}

function show() {
  clearTimer()
  if (!open.value) {
    open.value = true
    if (props.mode === 'float') {
      document.addEventListener('pointerdown', onOutside, true)
      document.addEventListener('keydown', onKey)
      window.addEventListener('resize', positionFloat)
      document.addEventListener('scroll', positionFloat, true)
    }
  }
  void positionFloat()
}

function hide() {
  clearTimer()
  pinned = false
  if (!open.value) return
  open.value = false
  document.removeEventListener('pointerdown', onOutside, true)
  document.removeEventListener('keydown', onKey)
  window.removeEventListener('resize', positionFloat)
  document.removeEventListener('scroll', positionFloat, true)
}

function scheduleHide() {
  if (pinned || props.mode !== 'float') return
  clearTimer()
  closeTimer = window.setTimeout(hide, 140)
}

function onOutside(e: PointerEvent) {
  const t = e.target as Node
  if (trigger.value?.contains(t) || card.value?.contains(t)) return
  hide()
}
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    hide()
    trigger.value?.focus()
  }
}

function onTriggerClick() {
  if (props.mode === 'inline') {
    open.value = !open.value
    return
  }
  if (open.value && pinned) {
    hide()
  } else {
    pinned = true
    show()
  }
}
function onEnter() {
  if (props.mode === 'float') show()
}
function onLeave() {
  if (props.mode === 'float') scheduleHide()
}
function onFocus() {
  if (props.mode === 'float') show()
}
function onBlur(e: FocusEvent) {
  if (props.mode !== 'float' || pinned) return
  const next = e.relatedTarget as Node | null
  if (next && card.value?.contains(next)) return
  scheduleHide()
}

onBeforeUnmount(() => {
  clearTimer()
  document.removeEventListener('pointerdown', onOutside, true)
  document.removeEventListener('keydown', onKey)
  window.removeEventListener('resize', positionFloat)
  document.removeEventListener('scroll', positionFloat, true)
})
</script>

<template>
  <span class="tip-root" :class="{ inline: mode === 'inline' }">
    <button
      ref="trigger"
      type="button"
      class="tip-btn"
      :class="{ on: open, warn: !!caution }"
      :aria-label="`About ${label}`"
      :aria-expanded="open"
      :aria-controls="tipId"
      @click.stop="onTriggerClick"
      @mouseenter="onEnter"
      @mouseleave="onLeave"
      @focus="onFocus"
      @blur="onBlur"
    >
      ?
    </button>

    <Teleport v-if="mode === 'float'" to="body">
      <Transition name="pop">
        <div
          v-if="open"
          :id="tipId"
          ref="card"
          role="tooltip"
          class="tip-card float matte"
          :style="pos"
          @mouseenter="clearTimer"
          @mouseleave="scheduleHide"
        >
          <div class="tip-head">
            <strong>{{ label }}</strong>
            <code v-if="apiKey" class="api-key">{{ apiKey }}</code>
          </div>
          <p class="tip-summary">{{ summary }}</p>
          <div v-if="recommended" class="tip-rec">
            <span class="rec-dot"></span>
            <span>Recommended: <strong>{{ recommended }}</strong></span>
          </div>
          <p v-if="engineNote" class="tip-note">{{ engineNote }}</p>
          <div v-if="caution" class="tip-caution">
            <Icon name="alert" :size="13" />
            <span>{{ caution }}</span>
          </div>
        </div>
      </Transition>
    </Teleport>

    <div v-if="mode === 'inline' && open" :id="tipId" class="tip-card in-flow">
      <div class="tip-head">
        <strong>{{ label }}</strong>
        <code v-if="apiKey" class="api-key">{{ apiKey }}</code>
      </div>
      <p class="tip-summary">{{ summary }}</p>
      <div v-if="recommended" class="tip-rec">
        <span class="rec-dot"></span>
        <span>Recommended: <strong>{{ recommended }}</strong></span>
      </div>
      <p v-if="engineNote" class="tip-note">{{ engineNote }}</p>
      <div v-if="caution" class="tip-caution">
        <Icon name="alert" :size="13" />
        <span>{{ caution }}</span>
      </div>
    </div>
  </span>
</template>

<style scoped>
.tip-root {
  display: inline-flex;
  align-items: center;
}
.tip-root.inline {
  display: contents;
}
.tip-btn {
  display: inline-grid;
  place-items: center;
  width: 17px;
  height: 17px;
  padding: 0;
  border-radius: 50%;
  border: 1px solid var(--line-strong);
  background: var(--surface-2);
  color: var(--ink-3);
  font-size: 10.5px;
  font-weight: 600;
  line-height: 1;
  cursor: pointer;
  flex: none;
  transition:
    border-color 0.14s,
    color 0.14s,
    background-color 0.14s;
}
.tip-btn:hover,
.tip-btn.on {
  border-color: var(--primary);
  color: var(--primary);
  background: var(--accent-soft);
}
.tip-btn.warn {
  border-color: var(--warn);
  color: var(--warn-ink);
  background: var(--warn-soft);
}
.tip-card {
  display: grid;
  gap: 8px;
  padding: 12px 13px;
  border-radius: 14px;
  font-size: 12px;
  line-height: 1.5;
  color: var(--ink);
}
.tip-card.float {
  position: fixed;
  z-index: 95;
  width: min(286px, calc(100vw - 24px));
  background: var(--surface-solid);
  box-shadow:
    0 0 0 1px var(--glass-ring),
    inset 0 1px 0 var(--glass-highlight),
    var(--orbiq-shadow-lg);
}
.tip-card.in-flow {
  flex: 1 0 100%;
  order: 10;
  grid-column: 1 / -1;
  margin-top: 4px;
  background: var(--surface-2);
  border: 1px solid var(--line-strong);
  border-radius: 11px;
  padding: 10px 11px;
}
.tip-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.tip-head strong {
  font-size: 12.5px;
  font-weight: 600;
}
.api-key {
  font-family: var(--font-mono);
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 6px;
  background: var(--surface-sunk);
  color: var(--ink-2);
  border: 1px solid var(--line);
}
.tip-summary,
.tip-note {
  margin: 0;
}
.tip-summary {
  color: var(--ink-2);
}
.tip-rec {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  justify-self: start;
  padding: 3px 8px;
  border-radius: 999px;
  background: var(--accent-soft);
  color: var(--av-700);
  font-size: 11.5px;
}
:root[data-theme='dark'] .tip-rec {
  color: var(--av-300);
}
.rec-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--primary);
  flex: none;
}
.tip-note {
  padding-top: 7px;
  border-top: 1px solid var(--line);
  font-size: 11.5px;
  color: var(--ink-3);
}
.tip-caution {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  padding: 7px 9px;
  border-radius: 9px;
  background: var(--warn-soft);
  color: var(--warn-ink);
  font-size: 11.5px;
  line-height: 1.4;
}
.tip-caution :deep(.icon) {
  margin-top: 1px;
}
</style>
