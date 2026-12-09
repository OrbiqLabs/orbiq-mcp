<script setup lang="ts">
// Standalone Composer panel (ui://orbiq/composer.html): strictly Voice(s) + Script + +Tag drawer + Generate.
// Optional sampling overrides from open_studio are preserved silently in memory and forwarded to synthesize().
import { computed, nextTick, onMounted, reactive, ref, shallowRef, watch } from 'vue'
import BrandMark from '../src/components/BrandMark.vue'
import Icon from '../src/components/Icon.vue'
import MiniPlayer from './MiniPlayer.vue'
import VoiceSelect from './VoiceSelect.vue'
import { highlight, TAG_GROUPS } from '../src/lib/tags'
import { fmtTime } from '../src/lib/format'
import {
  call,
  connectError,
  connected,
  generationAudio,
  has,
  hostCaps,
  say,
  shareContext,
  synthesize,
  textOf,
  toolInput,
  toolResult,
  type Audio,
  type ViewModel,
  type VoiceCard,
} from './bridge'

interface SamplingOverrides {
  temperature?: number
  top_p?: number
  top_k?: number
  repetition_penalty?: number
  seed?: number
}

interface InitialPayload {
  voices?: VoiceCard[]
  blocks?: { voice_id: string; text: string }[] | null
  model?: ViewModel
  sampling?: SamplingOverrides
}

interface Block {
  key: number
  voice_id: string
  text: string
}

interface Take {
  id: string
  label: string
  text: string
  duration: number
  speed: number
  seed: number
  audio: Audio | null
  error: string
}

const MAX = 10000
const SAMPLING_KEYS = ['temperature', 'top_p', 'top_k', 'repetition_penalty', 'seed'] as const

let nextKey = 1
const voices = shallowRef<VoiceCard[]>([])
const model = shallowRef<ViewModel | null>(null)
const samplingOverrides = shallowRef<Record<string, unknown>>({})
const blocks = reactive<Block[]>([{ key: nextKey++, voice_id: '', text: '' }])
const takes = reactive<Take[]>([])
const takeIndex = ref(0)
const autoId = ref('')
const busy = ref(false)
const error = ref('')
const tagsOpen = ref(false)
const active = ref(0)
const areas = ref<HTMLTextAreaElement[]>([])
const hydrated = ref(false)
const userEdited = ref(false)

const modelLabel = computed(() => model.value?.label ?? model.value?.name ?? '')
const chars = computed(() => blocks.reduce((n, b) => n + b.text.length, 0))
const canGenerate = computed(
  () => !busy.value && blocks.some((b) => b.text.trim()) && blocks.every((b) => b.voice_id) && chars.value <= MAX,
)
const activeTake = computed(() => takes[takeIndex.value] ?? null)
const takeNumber = computed(() => takes.length - takeIndex.value)

const tagRows = computed(() => [
  { label: 'Delivery', items: TAG_GROUPS[0].items.slice(0, 8) },
  { label: 'Sound', items: TAG_GROUPS[1].items.slice(0, 6) },
  { label: 'Scope', items: TAG_GROUPS[2].items },
])

function extractSampling(raw?: SamplingOverrides | null): Record<string, unknown> {
  if (!raw || typeof raw !== 'object') return {}
  const out: Record<string, unknown> = {}
  for (const key of SAMPLING_KEYS) {
    const val = raw[key]
    if (val !== undefined && val !== null) out[key] = val
  }
  return out
}

function applyPayload(s: InitialPayload) {
  if (Array.isArray(s.voices)) voices.value = s.voices
  if (s.model) model.value = s.model
  if (s.sampling) samplingOverrides.value = extractSampling(s.sampling)

  if (!userEdited.value) {
    const initBlocks = s.blocks
    if (initBlocks?.length) {
      blocks.splice(0, blocks.length, ...initBlocks.map((b) => ({ key: nextKey++, voice_id: b.voice_id, text: b.text })))
    } else if (!blocks[0]?.voice_id && voices.value.length) {
      blocks[0].voice_id = voices.value[0].voice_id
    }
  } else if (!blocks[0]?.voice_id && voices.value.length) {
    blocks[0].voice_id = voices.value[0].voice_id
  }
  hydrated.value = true
  void nextTick(() => areas.value.forEach(grow))
}

watch(
  toolResult,
  (r) => {
    if (!r) return
    if (r.isError) {
      error.value = textOf(r).replace(/^Error:\s*/, '') || 'Failed to open composer.'
      hydrated.value = true
      return
    }
    const s = r.structuredContent as InitialPayload | undefined
    if (s && typeof s === 'object' && ('voices' in s || 'blocks' in s || 'model' in s || 'sampling' in s)) {
      error.value = ''
      applyPayload(s)
    }
  },
  { immediate: true },
)

watch(connectError, (e) => {
  if (e && !error.value) error.value = e
})

function voice(id: string) {
  return voices.value.find((v) => v.voice_id === id)
}

function addSpeaker() {
  const used = new Set(blocks.map((b) => b.voice_id))
  const next = voices.value.find((v) => !used.has(v.voice_id)) ?? voices.value[0]
  blocks.push({ key: nextKey++, voice_id: next?.voice_id ?? '', text: '' })
  active.value = blocks.length - 1
  void nextTick(() => areas.value[blocks.length - 1]?.focus())
}

function remove(i: number) {
  blocks.splice(i, 1)
  active.value = Math.min(active.value, blocks.length - 1)
}

function grow(el: HTMLTextAreaElement | undefined) {
  if (!el) return
  el.style.height = 'auto'
  el.style.height = el.scrollHeight + 'px'
}

function onTextInput(el: HTMLTextAreaElement) {
  userEdited.value = true
  grow(el)
}

function insert(tag: string, scope?: boolean) {
  const i = Math.max(0, Math.min(active.value, blocks.length - 1))
  const b = blocks[i]
  const el = areas.value[i]
  if (!b) return
  userEdited.value = true
  const start = el?.selectionStart ?? b.text.length
  const end = el?.selectionEnd ?? b.text.length
  let ins: string
  let caret: number
  if (scope) {
    const name = tag.replace(/[<>]/g, '')
    const sel = b.text.slice(start, end)
    ins = `<${name}>${sel}</${name}>`
    caret = start + name.length + 2 + sel.length
  } else {
    const before = b.text.slice(0, start)
    const pad = before && !/\s$/.test(before) ? ' ' : ''
    ins = `${pad}${tag} `
    caret = start + ins.length
  }
  b.text = b.text.slice(0, start) + ins + b.text.slice(end)
  void nextTick(() => {
    if (!el) return
    el.focus()
    el.setSelectionRange(caret, caret)
    grow(el)
  })
}

async function generate() {
  if (!canGenerate.value) return
  busy.value = true
  error.value = ''
  const script = blocks.filter((b) => b.text.trim()).map((b) => ({ voice_id: b.voice_id, text: b.text.trim() }))
  try {
    const g = await synthesize(script, { ...samplingOverrides.value })
    const take: Take = reactive({
      id: g.history_id,
      label: [...new Set(script.map((s) => voice(s.voice_id)?.name ?? '?'))].join(' · '),
      text: script.map((s) => s.text).join(' '),
      duration: g.duration_s,
      speed: g.wall_ms ? g.duration_s / (g.wall_ms / 1000) : 0,
      seed: g.seed,
      audio: null,
      error: '',
    })
    takes.unshift(take)
    if (takes.length > 5) takes.pop()
    takeIndex.value = 0
    autoId.value = g.history_id
    try {
      const a = await generationAudio(g.history_id)
      take.audio = { ...a, peaks: g.peaks?.length ? g.peaks : a.peaks }
    } catch (e) {
      take.error = (e as Error).message
    }
    void shareContext(
      `In Orbiq Composer the user generated take ${g.history_id} (${g.duration_s.toFixed(1)} s, seed ${g.seed}` +
        (g.file_path ? `, saved to ${g.file_path}` : '') +
        `) from:\n` +
        script.map((s) => `${voice(s.voice_id)?.name}: ${s.text}`).join('\n'),
    )
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

function share(t: Take) {
  void say(`Share this Orbiq take (history_id ${t.id}, ${t.label}): "${t.text}"`)
}

onMounted(() => {
  void nextTick(() => areas.value.forEach(grow))
  window.setTimeout(async () => {
    if (hydrated.value || !connected.value || toolInput.value) return
    try {
      const s = await call<InitialPayload>('open_studio')
      if (!hydrated.value) applyPayload(s)
    } catch (e) {
      if (!voices.value.length) error.value = (e as Error).message
    }
  }, 900)
})
</script>

<template>
  <div class="w-wrap" @keydown.esc="tagsOpen = false">
    <div class="w-card composer">
      <header class="w-head">
        <BrandMark :size="16" />
        <span class="w-head-title">Composer</span>
        <span v-if="modelLabel" class="w-head-meta">{{ modelLabel }}</span>
      </header>

      <div v-if="model && !model.ready" class="w-err w-small">
        <Icon name="alert" :size="14" /> Engine is offline; start it in the Orbiq playground to generate.
      </div>

      <div class="blocks">
        <div v-for="(b, i) in blocks" :key="b.key" class="block" :class="{ act: active === i }" @focusin="active = i">
          <div class="bhead">
            <VoiceSelect v-model="b.voice_id" :voices="voices" compact />
            <span class="w-grow"></span>
            <button
              v-if="blocks.length > 1"
              type="button"
              class="w-btn ghost icon sm"
              title="Remove speaker"
              aria-label="Remove speaker"
              @click="remove(i)"
            >
              <Icon name="x" :size="13" />
            </button>
          </div>
          <div class="ed">
            <div class="hl" aria-hidden="true" v-html="highlight(b.text) + '\n'"></div>
            <textarea
              :ref="(el) => (areas[i] = el as HTMLTextAreaElement)"
              v-model="b.text"
              rows="2"
              spellcheck="false"
              :placeholder="i ? 'What does this speaker say?' : 'Write what you want to hear…'"
              @input="onTextInput($event.target as HTMLTextAreaElement)"
              @keydown.ctrl.enter.prevent="generate"
              @keydown.meta.enter.prevent="generate"
            ></textarea>
          </div>
        </div>
      </div>

      <div class="toolbar">
        <button
          v-if="has(model, 'audio_tags')"
          type="button"
          class="w-btn sm"
          :class="{ on: tagsOpen }"
          :aria-expanded="tagsOpen"
          @click="tagsOpen = !tagsOpen"
        >
          <Icon name="tag" :size="12" /> + Tag
        </button>
        <button v-if="has(model, 'dialogue')" type="button" class="w-btn sm" @click="addSpeaker">
          <Icon name="plus" :size="12" /> Speaker
        </button>
        <span class="w-grow"></span>
        <span class="count tabular" :class="{ over: chars > MAX }">{{ chars.toLocaleString() }} / {{ MAX.toLocaleString() }}</span>
        <button type="button" class="w-btn dark gen" :disabled="!canGenerate" title="Ctrl+Enter" @click="generate">
          <span v-if="busy" class="w-spin"></span>
          <Icon v-else name="sparkles" :size="13" />
          {{ busy ? 'Generating…' : blocks.length > 1 ? 'Generate dialogue' : 'Generate' }}
        </button>
      </div>

      <div v-if="tagsOpen && has(model, 'audio_tags')" class="tag-drawer">
        <div v-for="row in tagRows" :key="row.label" class="tag-row">
          <span class="tag-cat">{{ row.label }}</span>
          <div class="tag-chips">
            <button
              v-for="t in row.items"
              :key="t.tag"
              type="button"
              class="tag-chip"
              @mousedown.prevent
              @click="insert(t.tag, 'scope' in t && t.scope)"
            >
              {{ t.tag }}
            </button>
          </div>
        </div>
      </div>

      <div v-if="error" class="w-err"><Icon name="alert" :size="14" /> {{ error }}</div>

      <div v-if="activeTake" class="take-strip">
        <MiniPlayer
          v-if="activeTake.audio"
          :key="activeTake.id"
          :src="activeTake.audio.src"
          :peaks="activeTake.audio.peaks"
          :duration="activeTake.duration"
          :height="24"
          :size="28"
          :autoplay="activeTake.id === autoId"
        />
        <div v-else-if="activeTake.error" class="w-err"><Icon name="alert" :size="14" /> {{ activeTake.error }}</div>
        <div v-else class="w-row w-muted w-small"><span class="w-spin"></span> Loading audio…</div>

        <div class="take-meta">
          <span class="w-muted w-small tabular">
            {{ fmtTime(activeTake.duration) }}<template v-if="activeTake.speed"> · {{ activeTake.speed.toFixed(1) }}×</template>
          </span>
          <div v-if="takes.length > 1" class="take-nav tabular">
            <span>Take {{ takeNumber }}/{{ takes.length }}</span>
            <button
              type="button"
              class="nav-btn"
              :disabled="takeIndex >= takes.length - 1"
              aria-label="Older take"
              @click="takeIndex++"
            >
              ‹
            </button>
            <button
              type="button"
              class="nav-btn"
              :disabled="takeIndex <= 0"
              aria-label="Newer take"
              @click="takeIndex--"
            >
              ›
            </button>
          </div>
          <span class="w-grow"></span>
          <button v-if="hostCaps.message" type="button" class="w-btn ghost sm" title="Send take to chat" @click="share(activeTake)">
            <Icon name="link" :size="12" /> Share
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.composer {
  gap: 10px;
}
.blocks {
  display: grid;
  gap: 8px;
}
.block {
  border-radius: 12px;
  border: 1px solid var(--line);
  background: var(--surface-2);
  padding: 7px 10px 4px;
  transition:
    border-color 0.15s,
    box-shadow 0.15s;
}
.block.act {
  border-color: color-mix(in srgb, var(--primary) 50%, var(--line));
  box-shadow: 0 0 0 2px var(--accent-soft);
}
.bhead {
  display: flex;
  align-items: flex-start;
  gap: 6px;
}
.ed {
  position: relative;
  margin-top: 4px;
}
.hl,
.ed textarea {
  margin: 0;
  padding: 4px 2px 5px;
  font: inherit;
  font-size: 13.5px;
  line-height: 1.55;
  letter-spacing: normal;
  white-space: pre-wrap;
  overflow-wrap: break-word;
  word-break: normal;
  border: 0;
  box-sizing: border-box;
  width: 100%;
}
.hl {
  position: absolute;
  inset: 0;
  color: var(--ink);
  pointer-events: none;
  overflow: hidden;
}
.ed textarea {
  position: relative;
  display: block;
  min-height: 3.1em;
  resize: none;
  overflow: hidden;
  background: transparent;
  color: transparent;
  caret-color: var(--ink);
  outline: none;
}
.ed textarea::placeholder {
  color: var(--ink-4);
}
.ed textarea::selection {
  background: var(--accent-soft);
  color: transparent;
}
.toolbar {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.count {
  font-size: 11.5px;
  color: var(--ink-3);
}
.count.over {
  color: var(--danger);
}
.gen {
  height: 30px;
  padding: 0 13px;
}
.tag-drawer {
  display: grid;
  gap: 6px;
  padding: 8px 10px;
  border-radius: 10px;
  border: 1px solid var(--line);
  background: var(--surface-sunk);
}
.tag-row {
  display: flex;
  align-items: baseline;
  gap: 8px;
}
.tag-cat {
  flex: none;
  min-width: 50px;
  font-size: 10.5px;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  color: var(--ink-3);
}
.tag-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.tag-chip {
  height: 22px;
  padding: 0 7px;
  border-radius: 6px;
  border: 1px solid var(--line);
  background: var(--surface-2);
  color: var(--ink-2);
  font: inherit;
  font-size: 11px;
  cursor: pointer;
  transition:
    border-color 0.12s,
    color 0.12s,
    background-color 0.12s;
}
.tag-chip:hover {
  border-color: var(--line-strong);
  color: var(--ink);
  background: var(--surface-solid);
}
.take-strip {
  display: grid;
  gap: 6px;
  padding: 8px 10px;
  border-radius: 10px;
  border: 1px solid var(--line);
  background: var(--surface-2);
}
.take-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 22px;
}
.take-nav {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 11.5px;
  color: var(--ink-2);
}
.nav-btn {
  display: inline-grid;
  place-items: center;
  width: 20px;
  height: 20px;
  padding: 0;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--surface-solid);
  color: var(--ink-2);
  font: inherit;
  font-size: 13px;
  line-height: 1;
  cursor: pointer;
}
.nav-btn:disabled {
  opacity: 0.35;
  cursor: default;
}
</style>
