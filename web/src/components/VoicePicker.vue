<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import Icon from './Icon.vue'
import Popover from './Popover.vue'
import VoiceOrb from './VoiceOrb.vue'
import { store, voiceById } from '../store'
import { langName } from '../lib/format'

const model = defineModel<string>({ required: true })
withDefaults(defineProps<{ compact?: boolean }>(), { compact: false })

const open = ref(false)
const q = ref('')
const input = ref<HTMLInputElement>()
const current = computed(() => voiceById(model.value))
const list = computed(() => {
  const s = q.value.trim().toLowerCase()
  if (!s) return store.voices
  return store.voices.filter((v) =>
    [v.name, v.language, langName(v.language), v.description, ...(v.tags ?? [])].some((x) => x?.toLowerCase().includes(s)),
  )
})

async function toggle() {
  open.value = !open.value
  if (open.value) {
    q.value = ''
    await nextTick()
    input.value?.focus()
  }
}
function pick(id: string) {
  model.value = id
  open.value = false
}
</script>

<template>
  <Popover :open="open" :width="320" @close="open = false">
    <template #trigger>
      <button class="vchip" :class="{ compact }" type="button" @click="toggle">
        <VoiceOrb :id="model" :name="current?.name" :size="compact ? 20 : 22" />
        <span class="vname">{{ current?.name ?? 'Choose voice' }}</span>
        <span v-if="current && !compact" class="vlang">{{ langName(current.language) }}</span>
        <Icon name="chevron" :size="14" />
      </button>
    </template>
    <div class="search">
      <Icon name="search" :size="15" />
      <input ref="input" v-model="q" placeholder="Search voices" @keydown.enter="list[0] && pick(list[0].voice_id)" />
    </div>
    <div class="list scroll">
      <button v-for="v in list" :key="v.voice_id" class="row" :class="{ on: v.voice_id === model }" @click="pick(v.voice_id)">
        <VoiceOrb :id="v.voice_id" :name="v.name" :size="30" />
        <span class="row-main">
          <span class="row-name">{{ v.name }}</span>
          <span class="row-sub">{{ [langName(v.language), ...(v.tags ?? []).slice(0, 2)].join(' · ') }}</span>
        </span>
        <Icon v-if="v.voice_id === model" name="check" :size="16" class="tick" />
      </button>
      <div v-if="!list.length" class="empty muted">No voices match.</div>
    </div>
    <RouterLink to="/voices?new=1" class="add" @click="open = false"><Icon name="plus" :size="15" /> Add a voice</RouterLink>
  </Popover>
</template>

<style scoped>
.vchip {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 32px;
  padding: 0 10px 0 5px;
  border-radius: 999px;
  border: 1px solid var(--line);
  background: var(--surface-2);
  cursor: pointer;
  font-size: 13px;
  font-weight: 500;
  transition:
    border-color 0.15s,
    box-shadow 0.15s;
}
.vchip:hover {
  border-color: var(--line-strong);
  box-shadow: var(--orbiq-shadow-sm);
}
.vchip.compact {
  height: 28px;
  font-size: 12.5px;
}
.vlang {
  font-weight: 400;
  color: var(--ink-3);
  font-size: 12px;
}
.vchip :deep(.icon) {
  color: var(--ink-3);
}
.search {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 10px 8px;
  border-bottom: 1px solid var(--line);
  margin-bottom: 4px;
  color: var(--ink-3);
}
.search input {
  flex: 1;
  border: 0;
  outline: 0;
  background: transparent;
  height: 30px;
  font-size: 13.5px;
  color: var(--ink);
}
.list {
  display: grid;
  gap: 1px;
  min-height: 0;
}
.row {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 7px 8px;
  border: 0;
  border-radius: 10px;
  background: transparent;
  cursor: pointer;
  text-align: left;
}
.row:hover {
  background: var(--surface-sunk);
}
.row.on {
  background: var(--accent-soft);
}
.row-main {
  display: grid;
  min-width: 0;
  flex: 1;
}
.row-name {
  font-size: 13.5px;
  font-weight: 500;
}
.row-sub {
  font-size: 12px;
  color: var(--ink-3);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.tick {
  color: var(--primary);
}
.empty {
  padding: 16px;
  text-align: center;
  font-size: 13px;
}
.add {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 4px;
  padding: 9px 10px;
  border-top: 1px solid var(--line);
  font-size: 13px;
  font-weight: 500;
  color: var(--primary);
  text-decoration: none;
  border-radius: 0 0 10px 10px;
}
.add:hover {
  background: var(--surface-sunk);
}
</style>
