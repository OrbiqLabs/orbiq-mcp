<script setup lang="ts">
// Voice picker for the views. The list opens inline (not as a floating popover) so the
// iframe grows with it instead of clipping it.
import { computed, nextTick, ref } from 'vue'
import VoiceOrb from '../src/components/VoiceOrb.vue'
import Icon from '../src/components/Icon.vue'
import { langName } from '../src/lib/format'
import type { VoiceCard } from './bridge'

const props = defineProps<{ voices: VoiceCard[]; modelValue: string; compact?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [string] }>()

const open = ref(false)
const q = ref('')
const input = ref<HTMLInputElement>()
const current = computed(() => props.voices.find((v) => v.voice_id === props.modelValue))
const list = computed(() => {
  const s = q.value.trim().toLowerCase()
  if (!s) return props.voices
  return props.voices.filter((v) => [v.name, v.language, v.description, ...(v.tags ?? [])].join(' ').toLowerCase().includes(s))
})

async function toggle() {
  open.value = !open.value
  q.value = ''
  if (open.value) {
    await nextTick()
    input.value?.focus()
  }
}
function pick(id: string) {
  emit('update:modelValue', id)
  open.value = false
}
</script>

<template>
  <div class="vs" :class="{ open, compact }">
    <button class="trigger" type="button" @click="toggle">
      <VoiceOrb :id="modelValue || 'none'" :name="current?.name" :size="compact ? 18 : 22" />
      <span class="nm">{{ current?.name ?? 'Choose a voice' }}</span>
      <span v-if="current && !compact" class="lang">{{ langName(current.language) }}</span>
      <Icon name="chevron" :size="13" class="chev" />
    </button>
    <div v-if="open" class="panel">
      <div class="search">
        <Icon name="search" :size="14" />
        <input ref="input" v-model="q" placeholder="Search voices" @keydown.esc="open = false" @keydown.enter="list[0] && pick(list[0].voice_id)" />
      </div>
      <div class="items w-scroll">
        <button v-for="v in list" :key="v.voice_id" type="button" class="item" :class="{ on: v.voice_id === modelValue }" @click="pick(v.voice_id)">
          <VoiceOrb :id="v.voice_id" :name="v.name" :size="26" />
          <span class="meta">
            <span class="n">{{ v.name }}</span>
            <span class="d">{{ langName(v.language) }}<template v-if="v.description"> · {{ v.description }}</template></span>
          </span>
          <Icon v-if="v.voice_id === modelValue" name="check" :size="14" />
        </button>
        <div v-if="!list.length" class="empty w-muted w-small">No voice matches “{{ q }}”.</div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.vs {
  min-width: 0;
}
.trigger {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  max-width: 100%;
  height: 30px;
  padding: 0 10px 0 5px;
  border-radius: 999px;
  border: 1px solid var(--line-strong);
  background: var(--surface-2);
  color: var(--ink);
  font: inherit;
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
}
.compact .trigger {
  height: 26px;
  font-size: 12px;
}
.trigger:hover {
  border-color: var(--ink-4);
}
.nm {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lang {
  font-weight: 400;
  color: var(--ink-3);
}
.chev {
  color: var(--ink-3);
  transition: transform 0.15s;
}
.open .chev {
  transform: rotate(180deg);
}
.panel {
  margin-top: 6px;
  border: 1px solid var(--line);
  border-radius: 14px;
  background: var(--surface-solid);
  box-shadow: var(--orbiq-shadow-md);
  overflow: hidden;
}
.search {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 12px;
  height: 36px;
  border-bottom: 1px solid var(--line);
  color: var(--ink-3);
}
.search input {
  flex: 1;
  border: 0;
  outline: 0;
  background: none;
  font: inherit;
  font-size: 13px;
  color: var(--ink);
}
.items {
  max-height: 220px;
  padding: 4px;
}
.item {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 6px 8px;
  border: 0;
  border-radius: 10px;
  background: none;
  color: var(--ink);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.item:hover,
.item.on {
  background: var(--surface-sunk);
}
.meta {
  display: grid;
  min-width: 0;
  flex: 1;
}
.n {
  font-size: 13px;
  font-weight: 600;
}
.d {
  font-size: 11.5px;
  color: var(--ink-3);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.empty {
  padding: 10px;
}
</style>
