<script setup lang="ts">
import { computed } from 'vue'
import Icon from './Icon.vue'
import { currentModel, store } from '../store'
import { TIERS } from '../lib/format'

const nav = [
  { to: '/', label: 'Text to Speech', icon: 'speech' },
  { to: '/voices', label: 'Voices', icon: 'voices' },
  { to: '/history', label: 'History', icon: 'history' },
  { to: '/engine', label: 'Engine', icon: 'engine' },
]

const engine = computed(() => store.status?.engine)
const state = computed(() => (store.connected ? (engine.value?.state ?? 'stopped') : 'offline'))
const stateLabel = computed(
  () =>
    ({
      ready: 'Ready',
      external: 'Connected',
      starting: 'Loading model…',
      stopped: 'Stopped',
      error: 'Error',
      offline: 'Daemon offline',
    })[state.value] ?? state.value,
)
const dotClass = computed(() =>
  state.value === 'ready' || state.value === 'external' ? 'ready' : state.value === 'starting' ? 'starting' : state.value === 'error' || state.value === 'offline' ? 'error' : '',
)
const model = computed(() => currentModel())
const gpu = computed(() => store.status?.gpu)
const vramPct = computed(() => (gpu.value ? Math.min(100, (gpu.value.mem_used_mib / gpu.value.mem_total_mib) * 100) : 0))
const tier = computed(() => TIERS[engine.value?.health?.active_tier ?? 0])
const setupNeeded = computed(() => {
  const r = store.status?.readiness
  return r && !r.external && (!r.engine_ok || !r.model_ok)
})
</script>

<template>
  <aside class="side">
    <div class="brand">
      <span class="logo" aria-hidden="true"></span>
      <span class="word">orbiq</span>
      <span class="ver">Studio</span>
    </div>

    <nav class="nav">
      <RouterLink v-for="n in nav" :key="n.to" :to="n.to" class="nav-item" :title="n.label">
        <Icon :name="n.icon" />
        <span class="nav-label">{{ n.label }}</span>
        <span v-if="n.to === '/engine' && setupNeeded" class="badge-dot" title="Setup needed"></span>
      </RouterLink>
    </nav>

    <div class="spacer"></div>

    <RouterLink to="/engine" class="status matte" title="Engine status">
      <div class="status-row">
        <span class="dot" :class="dotClass"></span>
        <span class="status-label">{{ stateLabel }}</span>
        <span v-if="tier" class="tier">{{ store.status?.readiness.quant }} · {{ tier }}</span>
      </div>
      <div v-if="model" class="model" :title="model.vendor + ' ' + model.name">{{ model.name }}</div>
      <template v-if="gpu">
        <div class="gpu" :title="gpu.name">{{ gpu.name.replace('NVIDIA GeForce ', '') }}</div>
        <div class="bar"><span :style="{ width: vramPct + '%' }"></span></div>
        <div class="vram tabular">
          {{ (gpu.mem_used_mib / 1024).toFixed(1) }} / {{ (gpu.mem_total_mib / 1024).toFixed(0) }} GB VRAM
          <span v-if="gpu.utilization">· {{ gpu.utilization }}%</span>
        </div>
      </template>
    </RouterLink>

    <div class="foot">
      <button
        class="icon-btn sm"
        :title="store.theme === 'light' ? 'Dark theme' : 'Light theme'"
        @click="store.theme = store.theme === 'light' ? 'dark' : 'light'"
      >
        <Icon :name="store.theme === 'light' ? 'moon' : 'sun'" :size="16" />
      </button>
      <span class="muted ver-foot">v{{ store.status?.readiness.version ?? '—' }} · local</span>
    </div>
  </aside>
</template>

<style scoped>
.side {
  min-height: 0;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  padding: 18px 12px 12px;
  min-height: 0;
}
.brand {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 2px 10px 22px;
}
.logo {
  width: 26px;
  height: 26px;
  border-radius: 50%;
  background:
    radial-gradient(circle at 32% 28%, #f1f6d2 0%, transparent 42%),
    radial-gradient(circle at 70% 75%, #2f4313 0%, transparent 60%),
    radial-gradient(circle at 50% 50%, #8db04a 0%, #52731f 70%);
  box-shadow:
    inset 0 -2px 4px rgb(20 30 5 / 0.35),
    0 2px 6px rgb(60 85 20 / 0.35);
  position: relative;
  overflow: hidden;
}
.logo::after {
  content: '';
  position: absolute;
  inset: 0;
  background-image: var(--grain);
  mix-blend-mode: overlay;
  opacity: 0.9;
}
.word {
  font-family: var(--font-serif);
  font-size: 23px;
  letter-spacing: -0.02em;
  line-height: 1;
}
.ver {
  margin-left: auto;
  font-size: 10.5px;
  font-weight: 600;
  letter-spacing: 0.04em;
  padding: 3px 7px;
  border-radius: 999px;
  color: var(--av-700);
  background: var(--accent-soft);
}
:root[data-theme='dark'] .ver {
  color: var(--av-300);
}
.nav {
  display: grid;
  gap: 2px;
}
.nav-item {
  position: relative;
  display: flex;
  align-items: center;
  gap: 11px;
  height: 38px;
  padding: 0 12px;
  border-radius: 11px;
  color: var(--ink-2);
  text-decoration: none;
  font-size: 13.5px;
  font-weight: 500;
  transition:
    background-color 0.15s,
    color 0.15s;
}
.nav-item:hover {
  background: rgb(255 255 255 / 0.35);
  color: var(--ink);
}
:root[data-theme='dark'] .nav-item:hover {
  background: rgb(255 255 255 / 0.05);
}
.nav-item.router-link-exact-active {
  background: var(--surface-2);
  color: var(--ink);
  box-shadow: var(--orbiq-shadow-sm);
}
.nav-item.router-link-exact-active :deep(.icon) {
  color: var(--primary);
}
.badge-dot {
  margin-left: auto;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--warn);
}
.spacer {
  flex: 1;
}
.status {
  display: grid;
  gap: 7px;
  padding: 12px 13px;
  border-radius: 14px;
  text-decoration: none;
  color: inherit;
  transition: box-shadow 0.15s;
}
.status:hover {
  box-shadow: var(--orbiq-shadow-md);
}
.status-row {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  font-weight: 500;
}
.tier {
  margin-left: auto;
  font-size: 11px;
  color: var(--ink-3);
}
.model {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ink);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.gpu {
  font-size: 12px;
  color: var(--ink-2);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.bar {
  height: 4px;
  border-radius: 99px;
  background: var(--surface-sunk);
  overflow: hidden;
}
.bar span {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: linear-gradient(90deg, var(--av-400), var(--av-600));
  transition: width 0.6s ease;
}
.vram {
  font-size: 11px;
  color: var(--ink-3);
}
.foot {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 4px 0;
}
.ver-foot {
  font-size: 11px;
}
@media (max-width: 860px) {
  .nav-label,
  .word,
  .ver,
  .status,
  .ver-foot {
    display: none;
  }
  .brand {
    justify-content: center;
    padding: 2px 0 22px;
  }
  .nav-item {
    justify-content: center;
    padding: 0;
  }
}
</style>
