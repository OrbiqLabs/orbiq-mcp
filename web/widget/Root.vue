<script setup lang="ts">
// Entry for every Orbiq view. The player stands alone; voices, studio and voice lab share
// one tabbed card backed by <KeepAlive> so drafts and takes survive tab switches.
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import BrandMark from '../src/components/BrandMark.vue'
import Icon from '../src/components/Icon.vue'
import Player from './Player.vue'
import Voices from './Voices.vue'
import Studio from './Studio.vue'
import Lab from './Lab.vue'
import { connect, connectError, connected, initialView, toolResult, type View, type ViewModel } from './bridge'

const view = ref<View | null>(null)
const initial = shallowRef<any>(null)
const initialViewName = ref<View | null>(null)
const studioVoice = ref('')
const studioVoiceSeq = ref(0)
const model = ref<ViewModel | null>(null)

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

function go(v: Exclude<View, 'player'>) {
  view.value = v
}

function openStudio(voiceId = '') {
  if (voiceId) {
    studioVoice.value = voiceId
    studioVoiceSeq.value++
  }
  view.value = 'studio'
}

onMounted(async () => {
  await connect()
  const v = initialView()
  if (v === 'player') {
    view.value = v
    return
  }
  if (!structured() && connected.value) {
    await new Promise<void>((resolve) => {
      const stop = watch(toolResult, () => (stop(), resolve()))
      setTimeout(() => (stop(), resolve()), 1500)
    })
  }
  const s = structured()
  if (s?.view === v) {
    initial.value = s
    initialViewName.value = v
  }
  view.value = v
})

const modelLabel = computed(() => model.value?.label ?? model.value?.name ?? '')
</script>

<template>
  <Player v-if="view === 'player'" />
  <div v-else class="w-wrap">
    <div class="w-card shell">
      <header class="head">
        <span class="brand">
          <BrandMark :size="18" />
          <span class="word">ORBIQ</span>
        </span>
        <nav class="tabs">
          <button v-for="t in TABS" :key="t.id" type="button" class="tab" :class="{ on: view === t.id }" @click="go(t.id)">
            <Icon :name="t.icon" :size="14" /> {{ t.label }}
          </button>
        </nav>
        <span class="w-grow"></span>
        <span v-if="modelLabel" class="model w-small">{{ modelLabel }}</span>
      </header>

      <div v-if="connectError" class="w-err"><Icon name="alert" :size="15" /> {{ connectError }}</div>
      <div v-else-if="!view" class="loading"><span class="w-spin"></span></div>

      <KeepAlive v-else>
        <Voices
          v-if="view === 'voices'"
          :initial="initialViewName === 'voices' ? initial : null"
          @studio="(id) => openStudio(id)"
          @lab="go('lab')"
        />
        <Studio
          v-else-if="view === 'studio'"
          :initial="initialViewName === 'studio' ? initial : null"
          :voice-id="studioVoice"
          :voice-seq="studioVoiceSeq"
          @voices="go('voices')"
          @lab="go('lab')"
        />
        <Lab v-else-if="view === 'lab'" @studio="(id) => openStudio(id)" @voices="go('voices')" />
      </KeepAlive>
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
}
.word {
  font-weight: 700;
  font-size: 13.5px;
  letter-spacing: 0.05em;
  color: var(--ink);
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
