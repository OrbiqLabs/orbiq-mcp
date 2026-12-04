<script setup lang="ts">
// MCP App view for text_to_speech / text_to_dialogue: shows the take inline in the chat with a
// waveform player, the transcript (tags highlighted), regenerate and a link to the playground.
import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { App, applyHostFonts } from '@modelcontextprotocol/ext-apps'
import Waveform from '../src/components/Waveform.vue'
import VoiceOrb from '../src/components/VoiceOrb.vue'
import Icon from '../src/components/Icon.vue'
import { highlight } from '../src/lib/tags'
import { fmtTime } from '../src/lib/format'

interface Turn {
  voice: string
  voice_id: string
  text: string
}
interface GenResult {
  history_id: string
  kind: 'tts' | 'dialogue'
  voices: string[]
  text: string
  duration_s: number
  wall_ms: number
  rtf: number
  seed: number
  model?: string // display label of the model that rendered it
  file_path?: string
  playground_url: string
  peaks: number[]
  turns?: Turn[]
}

type Phase = 'waiting' | 'generating' | 'loading' | 'ready' | 'error'

const app = new App({ name: 'orbiq-player', version: '0.1.0' }, {}, { autoResize: true })
const phase = ref<Phase>('waiting')
const error = ref('')
const res = shallowRef<GenResult | null>(null)
const args = shallowRef<Record<string, any> | null>(null)
const toolName = ref('text_to_speech')
const src = ref('')
const audio = ref<HTMLAudioElement>()
const playing = ref(false)
const time = ref(0)
const expanded = ref(false)
const regenerating = ref(false)
let raf = 0

const turns = computed<Turn[]>(() => {
  if (res.value?.turns?.length) return res.value.turns
  const a = args.value
  if (!a) return []
  if (Array.isArray(a.inputs)) return a.inputs.map((t: any) => ({ voice: t.voice_name ?? t.voice_id ?? '', voice_id: t.voice_id ?? t.voice_name ?? '', text: t.text ?? '' }))
  return [{ voice: a.voice_name ?? a.voice_id ?? '', voice_id: a.voice_id ?? a.voice_name ?? '', text: a.text ?? '' }]
})
const voices = computed(() => {
  const m = new Map<string, string>()
  turns.value.forEach((t) => m.set(t.voice_id || t.voice, t.voice))
  return [...m]
})
const duration = computed(() => res.value?.duration_s ?? 0)
const speed = computed(() => (res.value && res.value.wall_ms ? res.value.duration_s / (res.value.wall_ms / 1000) : 0))
const progress = computed(() => (duration.value ? time.value / duration.value : 0))
const longText = computed(() => turns.value.reduce((n, t) => n + t.text.length, 0) > 240 || turns.value.length > 3)

function setTheme(t?: string) {
  if (t === 'dark' || t === 'light') document.documentElement.dataset.theme = t
}

async function loadAudio(id: string) {
  phase.value = 'loading'
  try {
    const r = await app.callServerTool({ name: 'get_audio_clip', arguments: { history_id: id } })
    const sc = r.structuredContent as { mime_type: string; data: string } | undefined
    if (r.isError || !sc?.data) throw new Error(textOf(r) || 'audio unavailable')
    src.value = `data:${sc.mime_type || 'audio/wav'};base64,${sc.data}`
    phase.value = 'ready'
  } catch (e) {
    // The take exists even if the audio cannot be streamed into the view (e.g. host blocks the call).
    error.value = (e as Error).message
    phase.value = 'ready'
  }
}

function textOf(r: { content?: { type: string; text?: string }[] }) {
  return (r.content ?? [])
    .filter((c) => c.type === 'text')
    .map((c) => c.text)
    .join('\n')
}

function onResult(r: { isError?: boolean; structuredContent?: unknown; content?: any[] }) {
  if (r.isError) {
    error.value = textOf(r) || 'Generation failed.'
    phase.value = 'error'
    return
  }
  const g = r.structuredContent as GenResult | undefined
  if (!g?.history_id) {
    error.value = textOf(r) || 'No audio in the result.'
    phase.value = 'error'
    return
  }
  error.value = ''
  res.value = g
  time.value = 0
  src.value = ''
  void loadAudio(g.history_id)
}

app.ontoolinput = (p) => {
  args.value = (p.arguments ?? null) as Record<string, any> | null
  if (phase.value === 'waiting') phase.value = 'generating'
}
app.ontoolresult = (p) => onResult(p as any)
app.ontoolcancelled = () => {
  if (phase.value === 'generating') {
    error.value = 'Cancelled.'
    phase.value = 'error'
  }
}
app.onhostcontextchanged = (ctx) => {
  setTheme(ctx.theme)
  const fonts = (ctx.styles as any)?.css?.fonts
  if (typeof fonts === 'string') applyHostFonts(fonts)
}

function tick() {
  if (audio.value) time.value = audio.value.currentTime
  raf = playing.value ? requestAnimationFrame(tick) : 0
}
function onPlay() {
  playing.value = true
  if (!raf) raf = requestAnimationFrame(tick)
}
function toggle() {
  const a = audio.value
  if (!a || !src.value) return
  if (a.paused) void a.play()
  else a.pause()
}
function seek(f: number) {
  const a = audio.value
  if (!a || !duration.value) return
  a.currentTime = f * duration.value
  time.value = a.currentTime
}

async function regenerate() {
  if (!args.value || regenerating.value) return
  regenerating.value = true
  audio.value?.pause()
  const a = { ...args.value }
  delete a.seed
  try {
    const r = await app.callServerTool({ name: toolName.value, arguments: a })
    onResult(r as any)
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    regenerating.value = false
  }
}

function openPlayground() {
  if (res.value?.playground_url) void app.openLink({ url: res.value.playground_url })
}

onMounted(async () => {
  try {
    await app.connect()
    const ctx = app.getHostContext()
    setTheme(ctx?.theme)
    const name = ctx?.toolInfo?.tool?.name
    if (name) toolName.value = name
    const fonts = (ctx?.styles as any)?.css?.fonts
    if (typeof fonts === 'string') applyHostFonts(fonts)
  } catch (e) {
    error.value = `Could not connect to the host: ${(e as Error).message}`
    phase.value = 'error'
  }
})
onBeforeUnmount(() => cancelAnimationFrame(raf))
</script>

<template>
  <div class="wrap">
    <div class="card">
      <header class="head">
        <div class="orbs">
          <VoiceOrb v-for="[id] in voices.slice(0, 3)" :key="id" :id="id" :size="30" :playing="playing" />
          <span v-if="!voices.length" class="orb-ph"></span>
        </div>
        <div class="who">
          <div class="names">{{ voices.map(([, n]) => n).join(' · ') || 'Orbiq' }}</div>
          <div class="sub">
            {{ res?.model ?? 'Orbiq' }} · local GPU
            <template v-if="res && speed"> · {{ speed.toFixed(1) }}× realtime</template>
          </div>
        </div>
        <span class="grow"></span>
        <span v-if="phase === 'ready' || phase === 'loading'" class="dur tabular">{{ fmtTime(duration) }}</span>
      </header>

      <div class="player">
        <button class="play" :disabled="phase !== 'ready' || !src" :aria-label="playing ? 'Pause' : 'Play'" @click="toggle">
          <span v-if="phase === 'generating' || phase === 'loading' || regenerating" class="spin"></span>
          <Icon v-else :name="playing ? 'pause' : 'play'" :size="17" />
        </button>
        <div class="wave-box">
          <Waveform v-if="res" :peaks="res.peaks" :progress="progress" :height="40" :interactive="!!src" @seek="seek" />
          <div v-else class="wave-ph" :class="{ live: phase === 'generating' }">
            <span v-for="i in 48" :key="i" :style="{ animationDelay: (i % 12) * 0.08 + 's', height: 18 + ((i * 37) % 60) + '%' }"></span>
          </div>
        </div>
        <span class="t tabular">{{ phase === 'generating' ? 'Generating…' : fmtTime(time) }}</span>
      </div>

      <div v-if="phase === 'error'" class="err"><Icon name="alert" :size="15" /> {{ error }}</div>

      <div v-if="turns.length" class="script" :class="{ clamp: longText && !expanded }">
        <p v-for="(t, i) in turns" :key="i">
          <strong v-if="turns.length > 1">{{ t.voice }}</strong>
          <span v-html="highlight(t.text)"></span>
        </p>
      </div>
      <button v-if="longText" class="more" @click="expanded = !expanded">{{ expanded ? 'Show less' : 'Show full script' }}</button>

      <footer v-if="res" class="foot">
        <button class="btn" :disabled="regenerating || !args" title="New take with a fresh seed" @click="regenerate">
          <Icon name="refresh" :size="14" /> {{ regenerating ? 'Generating…' : 'Regenerate' }}
        </button>
        <button class="btn" title="Open this take in the Orbiq playground" @click="openPlayground">
          <Icon name="external" :size="14" /> Playground
        </button>
        <span class="grow"></span>
        <span class="meta tabular" :title="res.file_path">seed {{ res.seed }}<template v-if="res.file_path"> · saved</template></span>
      </footer>
      <audio
        ref="audio"
        :src="src || undefined"
        preload="auto"
        @play="onPlay"
        @pause="playing = false"
        @ended="playing = false"
      ></audio>
    </div>
  </div>
</template>

<style>
html,
body {
  background: transparent !important;
  font-size: 14px;
}
</style>

<style scoped>
.wrap {
  padding: 2px;
}
.card {
  position: relative;
  isolation: isolate;
  overflow: hidden;
  border-radius: 18px;
  border: 1px solid var(--line);
  padding: 14px 16px 12px;
  display: grid;
  gap: 12px;
  background: var(--mesh), var(--surface-solid);
  box-shadow: var(--shadow-sm);
}
.card::before {
  content: '';
  position: absolute;
  inset: 0;
  z-index: -1;
  background-image: var(--grain);
  opacity: 0.45;
  mix-blend-mode: multiply;
  pointer-events: none;
}
:root[data-theme='dark'] .card::before {
  mix-blend-mode: soft-light;
  opacity: 0.8;
}
.head {
  display: flex;
  align-items: center;
  gap: 10px;
}
.orbs {
  display: flex;
}
.orbs > * + * {
  margin-left: -10px;
}
.orb-ph {
  width: 30px;
  height: 30px;
  border-radius: 50%;
  background: var(--surface-sunk);
}
.names {
  font-weight: 600;
  font-size: 13.5px;
}
.sub {
  font-size: 11.5px;
  color: var(--ink-3);
}
.grow {
  flex: 1;
}
.dur {
  font-size: 12px;
  color: var(--ink-3);
}
.player {
  display: flex;
  align-items: center;
  gap: 12px;
}
.play {
  display: grid;
  place-items: center;
  width: 42px;
  height: 42px;
  flex: none;
  border-radius: 50%;
  border: 0;
  background: var(--btn-dark);
  color: var(--btn-dark-ink);
  cursor: pointer;
  box-shadow: var(--shadow-sm);
  transition: transform 0.12s;
}
.play:active:not(:disabled) {
  transform: scale(0.94);
}
.play:disabled {
  cursor: default;
}
.spin {
  width: 16px;
  height: 16px;
  border-radius: 50%;
  border: 2px solid currentColor;
  border-right-color: transparent;
  animation: spin 0.8s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
.wave-box {
  flex: 1;
  min-width: 0;
}
.wave-ph {
  height: 40px;
  display: flex;
  align-items: center;
  gap: 2px;
}
.wave-ph span {
  flex: 1;
  border-radius: 2px;
  background: var(--line-strong);
}
.wave-ph.live span {
  animation: bob 1s ease-in-out infinite;
  background: color-mix(in srgb, var(--primary) 45%, transparent);
}
@keyframes bob {
  50% {
    transform: scaleY(0.35);
  }
}
.t {
  font-size: 12px;
  color: var(--ink-2);
  min-width: 40px;
  text-align: right;
}
.err {
  display: flex;
  gap: 8px;
  align-items: center;
  font-size: 13px;
  color: var(--danger);
}
.script {
  font-size: 14px;
  line-height: 1.6;
  color: var(--ink);
}
.script p {
  margin: 0;
}
.script p + p {
  margin-top: 6px;
}
.script strong {
  font-weight: 600;
  margin-right: 6px;
  color: var(--ink-2);
}
.script.clamp {
  max-height: 4.8em;
  overflow: hidden;
  mask-image: linear-gradient(180deg, #000 55%, transparent);
}
.more {
  justify-self: start;
  margin-top: -6px;
  border: 0;
  background: none;
  padding: 0;
  font-size: 12px;
  color: var(--primary);
  cursor: pointer;
}
.foot {
  display: flex;
  align-items: center;
  gap: 6px;
  padding-top: 10px;
  border-top: 1px solid var(--line);
}
.btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 12px;
  border-radius: 999px;
  border: 1px solid var(--line-strong);
  background: var(--surface-2);
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
}
.btn:hover:not(:disabled) {
  border-color: var(--ink-4);
}
.btn:disabled {
  opacity: 0.5;
  cursor: default;
}
.meta {
  font-size: 11.5px;
  color: var(--ink-3);
}
</style>
