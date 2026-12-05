<script setup lang="ts">
// Shared history list: compact (right panel) and full (History page with search + paging).
import { computed, ref, watch } from 'vue'
import Icon from './Icon.vue'
import VoiceOrb from './VoiceOrb.vue'
import { api, type HistoryItem } from '../lib/api'
import { fmtAgo, fmtTime } from '../lib/format'
import { highlight } from '../lib/tags'
import { normalizeParams } from '../lib/sampling'
import { currentSampling, play, store, toast, newBlock, modelLabel } from '../store'
import { useRouter } from 'vue-router'

const props = withDefaults(defineProps<{ compact?: boolean; search?: string; highlightId?: string }>(), { compact: false, search: '' })
const emit = defineEmits<{ reused: [] }>()
const router = useRouter()
const items = ref<HistoryItem[]>([])
const total = ref(0)
const loading = ref(true)
const confirmDel = ref('')
const limit = computed(() => (props.compact ? 20 : 40))

async function load(reset = true) {
  try {
    const r = await api.history(props.search, reset ? 0 : items.value.length, limit.value)
    items.value = reset ? (r.items ?? []) : [...items.value, ...(r.items ?? [])]
    total.value = r.total
  } catch (e) {
    toast((e as Error).message, 'error')
  } finally {
    loading.value = false
  }
}

let timer = 0
watch(
  () => props.search,
  () => {
    clearTimeout(timer)
    timer = window.setTimeout(() => load(), 200)
  },
)
watch(() => store.historyVersion, () => load(), { immediate: true })

function text(it: HistoryItem) {
  return it.segments.map((s) => s.text).join(' ').replace(/\s+/g, ' ')
}
function voices(it: HistoryItem) {
  const m = new Map<string, string>()
  it.segments.forEach((s) => m.set(s.voice_id, s.voice_name))
  return [...m]
}
async function remove(it: HistoryItem) {
  if (confirmDel.value !== it.id) {
    confirmDel.value = it.id
    window.setTimeout(() => confirmDel.value === it.id && (confirmDel.value = ''), 3000)
    return
  }
  confirmDel.value = ''
  try {
    await api.deleteHistory(it.id)
    items.value = items.value.filter((x) => x.id !== it.id)
    total.value--
    if (store.player.item?.id === it.id) store.player.item = null
  } catch (e) {
    toast((e as Error).message, 'error')
  }
}
function reuse(it: HistoryItem) {
  store.blocks.splice(0, store.blocks.length, ...it.segments.map((s) => newBlock(s.voice_id, s.text)))
  Object.assign(store.params, normalizeParams(it.params, currentSampling()))
  store.randomSeed = false
  emit('reused')
  void router.push('/')
  toast('Loaded into the editor with the same seed.', 'ok')
}
</script>

<template>
  <div class="hist" :class="{ compact }">
    <template v-if="loading">
      <div v-for="i in 4" :key="i" class="skeleton sk"></div>
    </template>
    <div v-else-if="!items.length" class="empty">
      <Icon name="history" :size="22" />
      <p>{{ search ? 'Nothing matches.' : 'Your generations will appear here.' }}</p>
    </div>
    <article
      v-for="it in items"
      v-else
      :key="it.id"
      class="it"
      :class="{ on: store.player.item?.id === it.id, hi: highlightId === it.id }"
      @click="play(it)"
    >
      <div class="orbs">
        <VoiceOrb v-for="[id, name] in voices(it).slice(0, 2)" :key="id" :id="id" :name="name" :size="compact ? 26 : 32" />
      </div>
      <div class="body">
        <p class="txt" v-html="highlight(text(it))"></p>
        <div class="meta">
          <span>{{ voices(it).map(([, n]) => n).join(', ') }}</span>
          <span>·</span>
          <span class="tabular">{{ fmtTime(it.duration) }}</span>
          <span>·</span>
          <span>{{ fmtAgo(it.created_at) }}</span>
          <span v-if="!compact && it.model" class="muted">· {{ modelLabel(it.model) }}</span>
          <span v-if="!compact && it.source !== 'playground'" class="chip src">{{ it.source.toUpperCase() }}</span>
          <span v-if="!compact" class="muted tabular">· seed {{ it.params.seed }}</span>
        </div>
      </div>
      <div class="acts" @click.stop>
        <button type="button" class="icon-btn sm" title="Load into editor" @click="reuse(it)"><Icon name="edit" :size="15" /></button>
        <a class="icon-btn sm" :href="api.downloadURL(it.id)" title="Download"><Icon name="download" :size="15" /></a>
        <button
          type="button"
          class="icon-btn sm"
          :class="{ confirm: confirmDel === it.id }"
          :title="confirmDel === it.id ? 'Click again to delete' : 'Delete'"
          @click="remove(it)"
        >
          <Icon name="trash" :size="15" />
        </button>
      </div>
    </article>
    <button v-if="!loading && items.length < total" class="btn sm more" @click="load(false)">Load more</button>
  </div>
</template>

<style scoped>
.hist {
  display: grid;
  gap: 2px;
  align-content: start;
}
.sk {
  height: 58px;
  margin-bottom: 6px;
}
.empty {
  display: grid;
  justify-items: center;
  gap: 4px;
  padding: 36px 12px;
  color: var(--ink-3);
  font-size: 13px;
  text-align: center;
}
.empty p {
  margin: 0;
}
.it {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  gap: 12px;
  align-items: center;
  padding: 10px 10px;
  border-radius: 12px;
  cursor: pointer;
  transition: background-color 0.15s;
}
.it:hover {
  background: var(--surface-sunk);
}
.it.on {
  background: var(--accent-soft);
}
.it.hi {
  box-shadow: inset 0 0 0 1.5px var(--primary);
}
.orbs {
  display: flex;
}
.orbs > * + * {
  margin-left: -10px;
}
.body {
  min-width: 0;
}
.txt {
  margin: 0;
  font-size: 13.5px;
  line-height: 1.45;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
.compact .txt {
  font-size: 13px;
  -webkit-line-clamp: 1;
  line-clamp: 1;
}
.meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
  margin-top: 3px;
  font-size: 11.5px;
  color: var(--ink-3);
}
.src {
  height: 18px;
  font-size: 10px;
  padding: 0 6px;
}
.acts {
  display: flex;
  gap: 0;
  opacity: 0.62;
  transition: opacity 0.15s;
}
.it:hover .acts,
.it.on .acts,
.it:focus-within .acts {
  opacity: 1;
}
.confirm {
  background: rgb(181 70 47 / 0.14);
  color: var(--danger);
}
.more {
  justify-self: center;
  margin-top: 8px;
}
</style>
