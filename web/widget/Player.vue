<script setup lang="ts">
// Standalone Player panel (ui://orbiq/player.html) for text_to_speech and text_to_dialogue.
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import Waveform from '../src/components/Waveform.vue'
import VoiceOrb from '../src/components/VoiceOrb.vue'
import Icon from '../src/components/Icon.vue'
import { highlight } from '../src/lib/tags'
import { fmtTime } from '../src/lib/format'
import {
  app,
  canCallTools,
  cancelled,
  claimPlayback,
  connectError,
  generationAudio,
  hostCaps,
  inlineAudio,
  shareContext,
  textOf,
  toolsBlocked,
  toolInput,
  toolName,
  toolResult,
  type GenResult,
  type ToolResult,
  type Turn,
} from './bridge'

type Phase = 'waiting' | 'generating' | 'loading' | 'ready' | 'error'

const phase = ref<Phase>('waiting')
const error = ref('')
const res = shallowRef<GenResult | null>(null)
const args = shallowRef<Record<string, any> | null>(null)
const tool = ref('text_to_speech')
const src = ref('')
const audio = ref<HTMLAudioElement>()
const playing = ref(false)
const time = ref(0)
const expanded = ref(false)
const busy = ref(false)
// The host refused the view's tool call (e.g. Claude Code): offer links instead of a broken player.
const blocked = ref(false)
let raf = 0

function modelText(id?: string): string {
  if (!id) return ''
  const [m, q] = id.split(':')
  const name = m.replace(/(^|-)([a-z])/g, (_, s, c) => s + c.toUpperCase())
  return q ? `${name} · ${q}` : name
}

const turns = computed<Turn[]>(() => {
  if (res.value?.turns?.length) return res.value.turns
  const a = args.value
  if (!a) return []
  if (Array.isArray(a.inputs)) {
    return a.inputs.map((t: any) => ({
      voice: t.voice_name ?? t.voice_id ?? '',
      voice_id: t.voice_id ?? t.voice_name ?? '',
      text: t.text ?? '',
    }))
  }
  return [{ voice: a.voice_name ?? a.voice_id ?? '', voice_id: a.voice_id ?? a.voice_name ?? '', text: a.text ?? '' }]
})

const speakers = computed(() => {
  const m = new Map<string, string>()
  turns.value.forEach((t) => m.set(t.voice_id || t.voice, t.voice))
  return [...m]
})

const duration = computed(() => res.value?.duration_s ?? 0)
const speed = computed(() => (res.value && res.value.wall_ms ? res.value.duration_s / (res.value.wall_ms / 1000) : 0))
const progress = computed(() => (duration.value ? time.value / duration.value : 0))
const totalChars = computed(() => turns.value.reduce((n, t) => n + t.text.length, 0))
const collapsible = computed(() => turns.value.length > 1 || totalChars.value > 140)

const telemetry = computed(() => {
  if (phase.value === 'generating') return 'Generating…'
  if (!res.value) return ''
  const parts = [`${duration.value.toFixed(1)} s`]
  if (speed.value) parts.push(`${speed.value.toFixed(1)}×`)
  const m = modelText(res.value.model)
  if (m) parts.push(m)
  return parts.join(' · ')
})

const toggleLabel = computed(() => {
  if (turns.value.length > 1) {
    return expanded.value ? 'Hide transcript' : `Show transcript (${turns.value.length} turns)`
  }
  return expanded.value ? 'Show less' : 'Show full transcript'
})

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

// Where the current src came from, so a failed URL load can fall back to the next source.
let source: 'url' | 'inline' | 'tool' = 'tool'
let lastResult: ToolResult | null = null

async function loadAudio(id: string, r: ToolResult, skipUrl = false) {
  lastResult = r
  const url = (r.structuredContent as GenResult | undefined)?.audio_url
  if (url && !skipUrl) {
    // Play straight from the playground's HTTP server: no view-initiated tool call needed.
    source = 'url'
    src.value = url
    phase.value = 'ready'
    return
  }
  const inline = inlineAudio(r)
  if (inline) {
    source = 'inline'
    src.value = inline.src
    phase.value = 'ready'
    return
  }
  source = 'tool'
  phase.value = 'loading'
  try {
    src.value = (await generationAudio(id)).src
  } catch (e) {
    if (toolsBlocked.value) blocked.value = true
    else error.value = (e as Error).message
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
  blocked.value = false
  void loadAudio(g.history_id, r)
}

function onAudioError() {
  if (source !== 'url' || !res.value || !lastResult) return
  const code = audio.value?.error?.code ?? 0
  void shareContext(`Orbiq player: could not load audio from ${src.value} (MediaError ${code}); falling back.`)
  void loadAudio(res.value.history_id, lastResult, true)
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

async function regenerate() {
  if (busy.value || !args.value) return
  busy.value = true
  audio.value?.pause()
  phase.value = 'generating'
  const next = { ...args.value }
  delete next.seed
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

// Opens a link through the host when it can, else as a plain new-tab link.
async function openUrl(url?: string) {
  if (!url) return
  if (hostCaps.value.openLinks) {
    try {
      const r = await app.openLink({ url })
      if (!r?.isError) return
    } catch {
      /* fall through to window.open */
    }
  }
  window.open(url, '_blank', 'noopener')
}

function openPlayground() {
  void openUrl(res.value?.playground_url)
}

onBeforeUnmount(() => cancelAnimationFrame(raf))
</script>

<template>
  <div class="w-wrap">
    <div class="w-card player-card">
      <div class="meta-row">
        <div class="orbs">
          <VoiceOrb v-for="[id, name] in speakers.slice(0, 3)" :key="id" :id="id" :name="name" :size="24" :playing="playing" />
          <span v-if="!speakers.length" class="orb-ph"></span>
        </div>
        <span class="names">{{ speakers.map(([, n]) => n).join(' · ') || 'Orbiq' }}</span>
        <span v-if="telemetry" class="telemetry tabular">{{ telemetry }}</span>
        <span class="w-grow"></span>
        <div v-if="res" class="actions">
          <button
            v-if="canCallTools()"
            type="button"
            class="w-btn ghost icon sm"
            :disabled="busy || !args"
            title="Regenerate"
            aria-label="Regenerate"
            @click="regenerate"
          >
            <Icon name="refresh" :size="14" />
          </button>
          <button
            v-if="res.playground_url"
            type="button"
            class="w-btn ghost icon sm"
            title="Open in Playground"
            aria-label="Open in Playground"
            @click="openPlayground"
          >
            <Icon name="external" :size="14" />
          </button>
        </div>
      </div>

      <div class="audio-row">
        <button
          type="button"
          class="play"
          :disabled="phase !== 'ready' || !src"
          :aria-label="playing ? 'Pause' : 'Play'"
          @click="toggle"
        >
          <span v-if="phase === 'generating' || phase === 'loading'" class="w-spin"></span>
          <Icon v-else :name="playing ? 'pause' : 'play'" :size="15" />
        </button>
        <div class="wave-box">
          <Waveform
            v-if="res && phase !== 'generating'"
            :peaks="res.peaks"
            :progress="progress"
            :height="34"
            :interactive="!!src"
            @seek="seek"
          />
          <div v-else class="wave-ph" :class="{ live: phase === 'generating' }">
            <span v-for="i in 44" :key="i" :style="{ animationDelay: (i % 12) * 0.08 + 's', height: 18 + ((i * 37) % 60) + '%' }"></span>
          </div>
        </div>
        <span class="clock tabular">
          <template v-if="phase === 'generating'">…</template>
          <template v-else-if="res">{{ fmtTime(time) }} / {{ fmtTime(duration) }}</template>
          <template v-else>0:00</template>
        </span>
      </div>

      <div v-if="blocked && res" class="blocked-note">
        <span>Playback isn't available inside this app.</span>
        <span class="links">
          <a v-if="res.playground_url" :href="res.playground_url" target="_blank" rel="noopener" @click.prevent="openUrl(res.playground_url)">
            Open in Playground <Icon name="external" :size="11" />
          </a>
          <a v-if="res.audio_url" :href="res.audio_url" target="_blank" rel="noopener" @click.prevent="openUrl(res.audio_url)">
            Open audio <Icon name="external" :size="11" />
          </a>
        </span>
        <code v-if="res.file_path" class="path" :title="res.file_path">{{ res.file_path }}</code>
      </div>

      <div v-if="phase === 'error' || (error && phase === 'ready')" class="w-err">
        <Icon name="alert" :size="15" /> {{ error }}
      </div>

      <template v-if="turns.length && turns.some((t) => t.text)">
        <div class="transcript" :class="{ clamp: collapsible && !expanded }">
          <p v-for="(t, i) in turns" :key="i">
            <strong v-if="turns.length > 1">{{ t.voice }}:</strong>
            <span v-html="highlight(t.text)"></span>
          </p>
        </div>
        <button v-if="collapsible" type="button" class="toggle-btn" @click="expanded = !expanded">
          {{ toggleLabel }}
        </button>
      </template>

      <audio ref="audio" :src="src || undefined" preload="auto" @play="onPlay" @pause="playing = false" @ended="playing = false" @error="onAudioError"></audio>
    </div>
  </div>
</template>

<style scoped>
.player-card {
  gap: 8px;
}
.blocked-note {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 4px 12px;
  font-size: 12px;
  color: var(--color-text-secondary, rgba(0, 0, 0, 0.55));
}
.blocked-note .links {
  display: inline-flex;
  gap: 12px;
}
.blocked-note a {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: inherit;
  font-weight: 500;
  text-decoration: underline;
  text-underline-offset: 2px;
  cursor: pointer;
}
.blocked-note .path {
  flex-basis: 100%;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11px;
  opacity: 0.8;
}
.meta-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  min-height: 26px;
}
.orbs {
  display: flex;
  flex: none;
}
.orbs > * + * {
  margin-left: -7px;
}
.orb-ph {
  width: 24px;
  height: 24px;
  border-radius: 50%;
  background: var(--surface-sunk);
}
.names {
  font-weight: 600;
  font-size: 13px;
  color: var(--ink);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.telemetry {
  font-size: 11.5px;
  color: var(--ink-3);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.actions {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  flex: none;
  color: var(--ink-2);
}
.audio-row {
  display: flex;
  align-items: center;
  gap: 10px;
}
.play {
  display: grid;
  place-items: center;
  width: 36px;
  height: 36px;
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
  opacity: 0.6;
  cursor: default;
}
.wave-box {
  flex: 1;
  min-width: 0;
}
.wave-ph {
  height: 34px;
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
.clock {
  font-size: 11.5px;
  color: var(--ink-3);
  white-space: nowrap;
  flex: none;
}
.transcript {
  font-size: 12.5px;
  line-height: 1.5;
  color: var(--ink-2);
}
.transcript p {
  margin: 0;
}
.transcript p + p {
  margin-top: 3px;
}
.transcript strong {
  font-weight: 600;
  margin-right: 5px;
  color: var(--ink);
}
.transcript.clamp {
  max-height: 3em;
  overflow: hidden;
  mask-image: linear-gradient(180deg, #000 55%, transparent);
}
.toggle-btn {
  justify-self: start;
  margin-top: -2px;
  border: 0;
  background: none;
  padding: 0;
  font: inherit;
  font-size: 11.5px;
  font-weight: 500;
  color: var(--ink-3);
  cursor: pointer;
}
.toggle-btn:hover {
  color: var(--primary);
}
</style>
