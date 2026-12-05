<script setup lang="ts">
// View for text_to_speech / text_to_dialogue: the take inline in the chat with a waveform
// player, the transcript (tags highlighted), regenerate, try another voice, and the playground.
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import Waveform from '../src/components/Waveform.vue'
import VoiceOrb from '../src/components/VoiceOrb.vue'
import Icon from '../src/components/Icon.vue'
import VoiceSelect from './VoiceSelect.vue'
import { highlight } from '../src/lib/tags'
import { fmtTime } from '../src/lib/format'
import {
  app,
  call,
  cancelled,
  claimPlayback,
  connectError,
  generationAudio,
  textOf,
  toolInput,
  toolName,
  toolResult,
  type GenResult,
  type ToolResult,
  type Turn,
  type VoiceCard,
} from './bridge'

type Phase = 'waiting' | 'generating' | 'loading' | 'ready' | 'error'

const phase = ref<Phase>('waiting')
const error = ref('')
const res = shallowRef<GenResult | null>(null)

// "drama-3:OQ2_M" -> "Drama-3 · OQ2_M"
function modelText(id?: string): string {
  if (!id) return 'Orbiq'
  const [m, q] = id.split(':')
  const name = m.replace(/(^|-)([a-z])/g, (_, s, c) => s + c.toUpperCase())
  return q ? `${name} · ${q}` : name
}
const args = shallowRef<Record<string, any> | null>(null)
const tool = ref('text_to_speech')
const src = ref('')
const audio = ref<HTMLAudioElement>()
const playing = ref(false)
const time = ref(0)
const expanded = ref(false)
const busy = ref(false)
const swapOpen = ref(false)
const voices = shallowRef<VoiceCard[]>([])
const swapVoice = ref('')
let raf = 0

const turns = computed<Turn[]>(() => {
  if (res.value?.turns?.length) return res.value.turns
  const a = args.value
  if (!a) return []
  if (Array.isArray(a.inputs)) return a.inputs.map((t: any) => ({ voice: t.voice_name ?? t.voice_id ?? '', voice_id: t.voice_id ?? t.voice_name ?? '', text: t.text ?? '' }))
  return [{ voice: a.voice_name ?? a.voice_id ?? '', voice_id: a.voice_id ?? a.voice_name ?? '', text: a.text ?? '' }]
})
const speakers = computed(() => {
  const m = new Map<string, string>()
  turns.value.forEach((t) => m.set(t.voice_id || t.voice, t.voice))
  return [...m]
})
const single = computed(() => tool.value === 'text_to_speech' && turns.value.length === 1)
const duration = computed(() => res.value?.duration_s ?? 0)
const speed = computed(() => (res.value && res.value.wall_ms ? res.value.duration_s / (res.value.wall_ms / 1000) : 0))
const progress = computed(() => (duration.value ? time.value / duration.value : 0))
const longText = computed(() => turns.value.reduce((n, t) => n + t.text.length, 0) > 240 || turns.value.length > 3)

watch(toolName, (n) => n && (tool.value = n), { immediate: true })
watch(
  toolInput,
  (a) => {
    if (!a) return
    args.value = a
    if (phase.value === 'waiting') phase.value = 'generating'
  },
  { immediate: true },
)
watch(toolResult, (r) => r && onResult(r), { immediate: true })
watch(cancelled, (c) => {
  if (c && phase.value === 'generating') {
    error.value = 'Cancelled.'
    phase.value = 'error'
  }
})
watch(connectError, (e) => {
  if (e) {
    error.value = e
    phase.value = 'error'
  }
})

async function loadAudio(id: string) {
  phase.value = 'loading'
  try {
    src.value = (await generationAudio(id)).src
  } catch (e) {
    // The take exists even if the host will not stream its audio into the view.
    error.value = (e as Error).message
  }
  phase.value = 'ready'
}

function onResult(r: ToolResult) {
  if (r.isError) {
    error.value = textOf(r).replace(/^Error:\s*/, '') || 'Generation failed.'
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

function tick() {
  if (audio.value) time.value = audio.value.currentTime
  raf = playing.value ? requestAnimationFrame(tick) : 0
}
function onPlay() {
  if (audio.value) claimPlayback(audio.value)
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

async function rerun(next: Record<string, any>) {
  if (busy.value) return
  busy.value = true
  audio.value?.pause()
  phase.value = 'generating'
  try {
    const r = (await app.callServerTool({ name: tool.value, arguments: next })) as ToolResult
    args.value = next
    onResult(r)
    if (!r.isError) audio.value?.addEventListener('canplay', () => void audio.value?.play(), { once: true })
  } catch (e) {
    error.value = (e as Error).message
    phase.value = 'error'
  } finally {
    busy.value = false
  }
}

function regenerate() {
  if (!args.value) return
  const a = { ...args.value }
  delete a.seed
  void rerun(a)
}

async function openSwap() {
  swapOpen.value = !swapOpen.value
  if (swapOpen.value && !voices.value.length) {
    try {
      voices.value = (await call<{ voices: VoiceCard[] }>('search_voices')).voices
    } catch (e) {
      error.value = (e as Error).message
    }
  }
  swapVoice.value = res.value?.turns?.[0]?.voice_id ?? ''
}
function trySwap() {
  if (!args.value || !swapVoice.value) return
  const a: Record<string, any> = { ...args.value, voice_id: swapVoice.value }
  delete a.voice_name
  delete a.seed
  swapOpen.value = false
  void rerun(a)
}

function openPlayground() {
  if (res.value?.playground_url) void app.openLink({ url: res.value.playground_url })
}

onBeforeUnmount(() => cancelAnimationFrame(raf))
</script>

<template>
  <div class="w-wrap">
    <div class="w-card">
      <header class="head">
        <div class="orbs">
          <VoiceOrb v-for="[id, name] in speakers.slice(0, 3)" :key="id" :id="id" :name="name" :size="30" :playing="playing" />
          <span v-if="!speakers.length" class="orb-ph"></span>
        </div>
        <div class="who">
          <div class="names">{{ speakers.map(([, n]) => n).join(' · ') || 'Orbiq' }}</div>
          <div class="sub">
            {{ modelText(res?.model) }} · local GPU
            <template v-if="res && speed"> · {{ speed.toFixed(1) }}× realtime</template>
          </div>
        </div>
        <span class="w-grow"></span>
        <span v-if="phase === 'ready' || phase === 'loading'" class="dur tabular">{{ fmtTime(duration) }}</span>
      </header>

      <div class="player">
        <button class="play" :disabled="phase !== 'ready' || !src" :aria-label="playing ? 'Pause' : 'Play'" @click="toggle">
          <span v-if="phase === 'generating' || phase === 'loading'" class="w-spin"></span>
          <Icon v-else :name="playing ? 'pause' : 'play'" :size="17" />
        </button>
        <div class="wave-box">
          <Waveform v-if="res && phase !== 'generating'" :peaks="res.peaks" :progress="progress" :height="40" :interactive="!!src" @seek="seek" />
          <div v-else class="wave-ph" :class="{ live: phase === 'generating' }">
            <span v-for="i in 48" :key="i" :style="{ animationDelay: (i % 12) * 0.08 + 's', height: 18 + ((i * 37) % 60) + '%' }"></span>
          </div>
        </div>
        <span class="t tabular">{{ phase === 'generating' ? 'Generating…' : fmtTime(time) }}</span>
      </div>

      <div v-if="phase === 'error' || (error && phase === 'ready')" class="w-err"><Icon name="alert" :size="15" /> {{ error }}</div>

      <div v-if="turns.length" class="script" :class="{ clamp: longText && !expanded }">
        <p v-for="(t, i) in turns" :key="i">
          <strong v-if="turns.length > 1">{{ t.voice }}</strong>
          <span v-html="highlight(t.text)"></span>
        </p>
      </div>
      <button v-if="longText" class="more" @click="expanded = !expanded">{{ expanded ? 'Show less' : 'Show full script' }}</button>

      <div v-if="swapOpen" class="swap">
        <span class="w-label">Try this line with another voice</span>
        <div class="w-row">
          <VoiceSelect v-model="swapVoice" :voices="voices" />
          <span class="w-grow"></span>
          <button class="w-btn dark" :disabled="!swapVoice || busy" @click="trySwap"><Icon name="sparkles" :size="14" /> Generate</button>
        </div>
      </div>

      <footer v-if="res" class="foot">
        <button class="w-btn" :disabled="busy || !args" title="New take with a fresh seed" @click="regenerate">
          <Icon name="refresh" :size="14" /> {{ busy ? 'Generating…' : 'Regenerate' }}
        </button>
        <button v-if="single" class="w-btn" :class="{ on: swapOpen }" :disabled="busy" @click="openSwap">
          <Icon name="voices" :size="14" /> Change voice
        </button>
        <button class="w-btn ghost" title="Open this take in the Orbiq playground" @click="openPlayground">
          <Icon name="external" :size="14" /> Playground
        </button>
        <span class="w-grow"></span>
        <span class="meta tabular" :title="res.file_path">seed {{ res.seed }}<template v-if="res.file_path"> · saved</template></span>
      </footer>
      <audio ref="audio" :src="src || undefined" preload="auto" @play="onPlay" @pause="playing = false" @ended="playing = false"></audio>
    </div>
  </div>
</template>

<style scoped>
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
  box-shadow: var(--orbiq-shadow-sm);
  transition: transform 0.12s;
}
.play:active:not(:disabled) {
  transform: scale(0.94);
}
.play:disabled {
  cursor: default;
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
.swap {
  display: grid;
  gap: 8px;
  padding: 12px;
  border-radius: 14px;
  background: var(--surface-sunk);
}
.foot {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  padding-top: 10px;
  border-top: 1px solid var(--line);
}
.w-btn.on {
  border-color: var(--primary);
}
.meta {
  font-size: 11.5px;
  color: var(--ink-3);
}
</style>
