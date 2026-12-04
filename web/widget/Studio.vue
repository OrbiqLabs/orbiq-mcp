<script setup lang="ts">
// Inline studio: a multi-speaker script with highlighted audio tags, a voice per block,
// a tag palette, expressiveness/seed controls, and a stack of takes to compare.
import { computed, nextTick, onMounted, reactive, ref, shallowRef } from 'vue'
import Icon from '../src/components/Icon.vue'
import VoiceOrb from '../src/components/VoiceOrb.vue'
import MiniPlayer from './MiniPlayer.vue'
import VoiceSelect from './VoiceSelect.vue'
import { highlight, TAG_GROUPS } from '../src/lib/tags'
import { tryLine } from '../src/lib/samples'
import { fmtTime } from '../src/lib/format'
import { call, generationAudio, has, say, shareContext, synthesize, type Audio, type ViewModel, type VoiceCard } from './bridge'

interface Initial {
  voices?: VoiceCard[]
  blocks?: { voice_id: string; text: string }[] | null
  model?: ViewModel
  defaults?: { temperature: number }
}
const props = defineProps<{ initial?: Initial | null; voiceId?: string }>()
const emit = defineEmits<{ voices: []; lab: [] }>()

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

let nextKey = 1
const voices = shallowRef<VoiceCard[]>(props.initial?.voices ?? [])
const model = shallowRef<ViewModel | null>(props.initial?.model ?? null)
const blocks = reactive<Block[]>([])
const takes = reactive<Take[]>([])
const busy = ref(false)
const error = ref('')
const showSettings = ref(false)
const temperature = ref(props.initial?.defaults?.temperature ?? 0.7)
const randomSeed = ref(true)
const seed = ref(42)
const active = ref(0)
const areas = ref<HTMLTextAreaElement[]>([])
const MAX = 5000

const chars = computed(() => blocks.reduce((n, b) => n + b.text.length, 0))
const canGenerate = computed(() => !busy.value && blocks.some((b) => b.text.trim()) && blocks.every((b) => b.voice_id) && chars.value <= MAX)
const palette = computed(() => TAG_GROUPS.map((g) => ({ ...g, items: g.items.slice(0, g.label === 'Delivery' ? 8 : 6) })))

function voice(id: string) {
  return voices.value.find((v) => v.voice_id === id)
}

function addBlock(voice_id = '', text = '') {
  blocks.push({ key: nextKey++, voice_id, text })
}

function seedBlocks() {
  const init = props.initial?.blocks
  if (init?.length) {
    init.forEach((b) => addBlock(b.voice_id, b.text))
    return
  }
  const v = (props.voiceId && voice(props.voiceId)) || voices.value[0]
  addBlock(v?.voice_id ?? '', v ? tryLine(v.language) : '')
}

function addSpeaker() {
  const used = new Set(blocks.map((b) => b.voice_id))
  const next = voices.value.find((v) => !used.has(v.voice_id)) ?? voices.value[0]
  addBlock(next?.voice_id ?? '')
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

function insert(tag: string, scope?: boolean) {
  const i = Math.max(0, Math.min(active.value, blocks.length - 1))
  const b = blocks[i]
  const el = areas.value[i]
  if (!b) return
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
  const extra: Record<string, unknown> = { temperature: temperature.value }
  if (!randomSeed.value) extra.seed = seed.value
  try {
    const g = await synthesize(script, extra)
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
    if (takes.length > 6) takes.pop()
    seed.value = g.seed
    try {
      const a = await generationAudio(g.history_id)
      take.audio = { ...a, peaks: g.peaks?.length ? g.peaks : a.peaks }
    } catch (e) {
      take.error = (e as Error).message
    }
    void shareContext(
      `In the Orbiq studio the user generated take ${g.history_id} (${g.duration_s.toFixed(1)} s, seed ${g.seed}` +
        (g.file_path ? `, saved to ${g.file_path}` : '') +
        `) from this script:\n` +
        script.map((s) => `${voice(s.voice_id)?.name}: ${s.text}`).join('\n'),
    )
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    busy.value = false
  }
}

function share(t: Take) {
  void say(`I made this take in the Orbiq studio (history_id ${t.id}, ${t.label}): "${t.text}"`)
}

onMounted(async () => {
  if (!voices.value.length || !model.value) {
    try {
      const r = await call<Initial>('open_studio')
      voices.value = r.voices ?? []
      model.value = r.model ?? null
    } catch (e) {
      error.value = (e as Error).message
    }
  }
  seedBlocks()
  await nextTick()
  areas.value.forEach(grow)
})
</script>

<template>
  <div class="studio">
    <div v-if="model && !model.ready" class="w-err"><Icon name="alert" :size="15" /> The engine is not running yet; open the playground's Engine page.</div>

    <div class="blocks">
      <div v-for="(b, i) in blocks" :key="b.key" class="block" :class="{ act: active === i }" @focusin="active = i">
        <div class="bhead">
          <VoiceSelect v-model="b.voice_id" :voices="voices" compact />
          <span class="w-grow"></span>
          <button v-if="blocks.length > 1" class="w-btn ghost icon sm" title="Remove block" @click="remove(i)"><Icon name="x" :size="13" /></button>
        </div>
        <div class="ed">
          <div class="hl" aria-hidden="true" v-html="highlight(b.text) + '\n'"></div>
          <textarea
            :ref="(el) => (areas[i] = el as HTMLTextAreaElement)"
            v-model="b.text"
            rows="2"
            spellcheck="false"
            :placeholder="i ? 'What does this speaker say?' : 'Write what you want to hear…'"
            @input="grow($event.target as HTMLTextAreaElement)"
            @keydown.ctrl.enter.prevent="generate"
            @keydown.meta.enter.prevent="generate"
          ></textarea>
        </div>
      </div>
    </div>

    <div v-if="has(model, 'audio_tags')" class="palette">
      <template v-for="g in palette" :key="g.label">
        <button v-for="t in g.items" :key="t.tag" class="tag" :class="t.scope ? 'tk-scope' : g.label === 'Sounds' ? 'tk-sfx' : 'tk-dir'" :title="g.hint" @mousedown.prevent @click="insert(t.tag, t.scope)">
          {{ t.tag }}
        </button>
      </template>
    </div>

    <div class="tools">
      <button v-if="has(model, 'dialogue')" class="w-btn sm" @click="addSpeaker"><Icon name="plus" :size="13" /> Add speaker</button>
      <button class="w-btn sm" :class="{ on: showSettings }" @click="showSettings = !showSettings"><Icon name="sliders" :size="13" /> Settings</button>
      <span class="w-grow"></span>
      <span class="count tabular" :class="{ over: chars > MAX }">{{ chars.toLocaleString() }} / {{ MAX.toLocaleString() }}</span>
      <button class="w-btn dark gen" :disabled="!canGenerate" title="Ctrl+Enter" @click="generate">
        <span v-if="busy" class="w-spin"></span><Icon v-else name="sparkles" :size="14" />
        {{ busy ? 'Generating…' : blocks.length > 1 ? 'Generate dialogue' : 'Generate' }}
      </button>
    </div>

    <div v-if="showSettings" class="settings">
      <label class="set">
        <span class="w-label">Expressiveness <span class="w-muted tabular">{{ temperature.toFixed(2) }}</span></span>
        <input v-model.number="temperature" type="range" min="0.1" max="1.2" step="0.05" />
        <span class="ends w-muted"><span>Steady</span><span>Dramatic</span></span>
      </label>
      <div class="set">
        <span class="w-label">Seed</span>
        <div class="w-row">
          <label class="rnd"><input v-model="randomSeed" type="checkbox" /> Random</label>
          <input v-model.number="seed" class="w-input tabular" type="number" min="0" :disabled="randomSeed" style="width: 120px; height: 28px" />
        </div>
      </div>
    </div>

    <div v-if="error" class="w-err"><Icon name="alert" :size="15" /> {{ error }}</div>

    <div v-if="takes.length" class="takes">
      <div class="w-label">Takes</div>
      <div v-for="(t, i) in takes" :key="t.id" class="take" :class="{ latest: i === 0 }">
        <div class="thead">
          <span class="num tabular">#{{ takes.length - i }}</span>
          <span class="tl">{{ t.label }}</span>
          <span class="w-muted w-small tabular">{{ fmtTime(t.duration) }}<template v-if="t.speed"> · {{ t.speed.toFixed(1) }}×</template> · seed {{ t.seed }}</span>
          <span class="w-grow"></span>
          <button class="w-btn ghost sm" title="Send to the chat" @click="share(t)"><Icon name="link" :size="13" /> Share</button>
        </div>
        <MiniPlayer v-if="t.audio" :src="t.audio.src" :peaks="t.audio.peaks" :duration="t.duration" :autoplay="i === 0" />
        <div v-else-if="t.error" class="w-err"><Icon name="alert" :size="14" /> {{ t.error }}</div>
        <div v-else class="w-muted w-small"><span class="w-spin"></span></div>
      </div>
    </div>
    <div v-else-if="!busy" class="hint w-muted w-small">
      <VoiceOrb :id="blocks[0]?.voice_id || 'none'" :size="16" />
      Takes appear here. Compare a few, then share the one you like.
      <button class="link" @click="emit('voices')">Browse voices</button> ·
      <button class="link" @click="emit('lab')">Clone a voice</button>
    </div>
  </div>
</template>

<style scoped>
.studio {
  display: grid;
  gap: 10px;
}
.blocks {
  display: grid;
  gap: 8px;
}
.block {
  border-radius: 14px;
  border: 1px solid var(--line);
  background: var(--surface-2);
  padding: 8px 10px 4px;
  transition:
    border-color 0.15s,
    box-shadow 0.15s;
}
.block.act {
  border-color: color-mix(in srgb, var(--primary) 55%, var(--line));
  box-shadow: 0 0 0 3px var(--accent-soft);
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
  padding: 4px 2px 6px;
  font: inherit;
  font-size: 14.5px;
  line-height: 1.6;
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
  min-height: 3.4em;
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
.palette {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}
.tag {
  height: 24px;
  padding: 0 8px;
  border-radius: 8px;
  border: 1px solid var(--line);
  background: var(--surface-2);
  font: inherit;
  font-size: 11.5px;
  cursor: pointer;
}
.tag:hover {
  border-color: var(--line-strong);
}
.tools {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.w-btn.on {
  border-color: var(--primary);
}
.count {
  font-size: 11.5px;
  color: var(--ink-3);
}
.count.over {
  color: var(--danger);
}
.gen {
  height: 34px;
  padding: 0 16px;
}
.settings {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 16px;
  padding: 12px;
  border-radius: 14px;
  background: var(--surface-sunk);
}
.set {
  display: grid;
  gap: 6px;
}
.set input[type='range'] {
  width: 100%;
  accent-color: var(--primary);
}
.ends {
  display: flex;
  justify-content: space-between;
  font-size: 11px;
}
.rnd {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 12.5px;
}
.rnd input {
  accent-color: var(--primary);
}
.takes {
  display: grid;
  gap: 6px;
}
.take {
  display: grid;
  gap: 6px;
  padding: 10px 12px;
  border-radius: 14px;
  border: 1px solid var(--line);
  background: var(--surface-2);
}
.take.latest {
  border-color: color-mix(in srgb, var(--primary) 40%, var(--line));
}
.thead {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.num {
  font-size: 11px;
  font-weight: 600;
  color: var(--ink-3);
}
.tl {
  font-size: 13px;
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.hint {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.link {
  border: 0;
  background: none;
  padding: 0;
  font: inherit;
  color: var(--primary);
  cursor: pointer;
}
@media (max-width: 520px) {
  .settings {
    grid-template-columns: 1fr;
  }
}
</style>
