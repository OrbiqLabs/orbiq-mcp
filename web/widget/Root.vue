<script setup lang="ts">
// Entry for every Orbiq view. The player stands alone; voices, studio and voice lab share
// one tabbed card so the user can move between them without asking the model again.
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import Icon from '../src/components/Icon.vue'
import Player from './Player.vue'
import Voices from './Voices.vue'
import Studio from './Studio.vue'
import Lab from './Lab.vue'
import { connect, connectError, connected, initialView, toolResult, type View, type ViewModel } from './bridge'

const view = ref<View | null>(null)
const initial = shallowRef<any>(null) // structured result of the tool that opened this view
const studioVoice = ref('')
const model = ref<ViewModel | null>(null)
const nav = ref(0) // remount key, so each visit starts clean

const TABS: { id: Exclude<View, 'player'>; label: string; icon: string }[] = [
  { id: 'studio', label: 'Studio', icon: 'speech' },
  { id: 'voices', label: 'Voices', icon: 'voices' },
  { id: 'lab', label: 'Voice lab', icon: 'mic' },
]

function structured(): any {
  const s = toolResult.value?.structuredContent as any
  return s && typeof s === 'object' ? s : null
}

watch(toolResult, () => {
  const s = structured()
  if (s?.model) model.value = s.model
})

function go(v: Exclude<View, 'player'>, voiceId = '') {
  studioVoice.value = voiceId
  initial.value = null
  view.value = v
  nav.value++
}

onMounted(async () => {
  await connect()
  const v = initialView()
  if (v === 'player') {
    view.value = v
    return
  }
  // Wait briefly for the tool result so the view starts from the model's data instead of
  // fetching it again; fall back to an empty view if the host is slow or sends none.
  if (!structured() && connected.value) {
    await new Promise<void>((resolve) => {
      const stop = watch(toolResult, () => (stop(), resolve()))
      setTimeout(() => (stop(), resolve()), 1500)
    })
  }
  const s = structured()
  if (s?.view === v) initial.value = s
  view.value = v
})

const modelLabel = computed(() => model.value?.label ?? model.value?.name ?? '')
</script>

<template>
  <Player v-if="view === 'player'" />
  <div v-else class="w-wrap">
    <div class="w-card shell">
      <header class="head">
        <span class="brand"><span class="dot"></span> Orbiq</span>
        <nav class="tabs">
          <button v-for="t in TABS" :key="t.id" class="tab" :class="{ on: view === t.id }" @click="go(t.id)">
            <Icon :name="t.icon" :size="14" /> {{ t.label }}
          </button>
        </nav>
        <span class="w-grow"></span>
        <span v-if="modelLabel" class="model w-small">{{ modelLabel }}</span>
      </header>

      <div v-if="connectError" class="w-err"><Icon name="alert" :size="15" /> {{ connectError }}</div>
      <div v-else-if="!view" class="loading"><span class="w-spin"></span></div>

      <Voices v-else-if="view === 'voices'" :key="'v' + nav" :initial="initial" @studio="(id) => go('studio', id)" @lab="go('lab')" />
      <Studio v-else-if="view === 'studio'" :key="'s' + nav" :initial="initial" :voice-id="studioVoice" @voices="go('voices')" @lab="go('lab')" />
      <Lab v-else-if="view === 'lab'" :key="'l' + nav" @studio="(id) => go('studio', id)" @voices="go('voices')" />
    </div>
  </div>
</template>

<style scoped>
.shell {
  display: grid;
  gap: 14px;
}
.head {
  position: relative;
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}
.brand {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  font-weight: 650;
  font-size: 14px;
  letter-spacing: -0.01em;
}
.dot {
  width: 14px;
  height: 14px;
  border-radius: 50%;
  background: radial-gradient(circle at 35% 30%, var(--av-300, #c9e37a), var(--av-600, #5b7a1e));
  box-shadow: 0 0 0 3px var(--accent-soft);
}
.tabs {
  display: inline-flex;
  padding: 3px;
  border-radius: 999px;
  background: var(--surface-sunk);
}
.tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding: 0 12px;
  border: 0;
  border-radius: 999px;
  background: none;
  color: var(--ink-2);
  font: inherit;
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
}
.tab:hover {
  color: var(--ink);
}
.tab.on {
  background: var(--surface-2);
  color: var(--ink);
  box-shadow: var(--orbiq-shadow-sm);
}
.model {
  color: var(--ink-3);
}
.loading {
  display: grid;
  place-items: center;
  min-height: 120px;
}
@media (max-width: 520px) {
  .tab {
    padding: 0 9px;
  }
}
</style>
