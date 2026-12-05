<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import Icon from './Icon.vue'
import VoiceOrb from './VoiceOrb.vue'
import Waveform from './Waveform.vue'
import { claimPlayback, store } from '../store'
import { api } from '../lib/api'
import { fmtTime } from '../lib/format'

const audio = ref<HTMLAudioElement>()
const playing = ref(false)
const time = ref(0)
const duration = ref(0)
const rate = ref(1)
let raf = 0

const item = computed(() => store.player.item)
const voices = computed(() => {
  const seen = new Map<string, string>()
  for (const s of item.value?.segments ?? []) if (!seen.has(s.voice_id)) seen.set(s.voice_id, s.voice_name)
  return [...seen].map(([id, name]) => ({ id, name }))
})
const title = computed(() => {
  const t = item.value?.segments.map((s) => s.text).join(' ') ?? ''
  return t.replace(/\[[^\]]*\]|<[^>]+>/g, '').replace(/\s+/g, ' ').trim()
})
const progress = computed(() => (duration.value ? time.value / duration.value : 0))

watch(
  () => store.player.nonce,
  () => {
    const a = audio.value
    if (!a || !item.value) return
    a.src = api.audioURL(item.value.id)
    a.playbackRate = rate.value
    time.value = 0
    duration.value = item.value.duration
    if (store.player.autoplay) void a.play().catch(() => {})
  },
)

function tick() {
  if (audio.value) time.value = audio.value.currentTime
  raf = playing.value ? requestAnimationFrame(tick) : 0
}
function onPlay() {
  if (audio.value) claimPlayback(audio.value)
  playing.value = true
  if (!raf) raf = requestAnimationFrame(tick)
}
function onPause() {
  playing.value = false
}
function toggle() {
  const a = audio.value
  if (!a || !item.value) return
  if (a.paused) void a.play()
  else a.pause()
}
function seek(f: number) {
  const a = audio.value
  if (!a || !duration.value) return
  a.currentTime = f * duration.value
  time.value = a.currentTime
}
function skip(d: number) {
  const a = audio.value
  if (!a) return
  a.currentTime = Math.max(0, Math.min(duration.value, a.currentTime + d))
  time.value = a.currentTime
}
function cycleRate() {
  const rates = [1, 1.25, 1.5, 0.75]
  rate.value = rates[(rates.indexOf(rate.value) + 1) % rates.length]
  if (audio.value) audio.value.playbackRate = rate.value
}

function onKey(e: KeyboardEvent) {
  const t = e.target as HTMLElement
  if (t.closest('input, textarea, select, [contenteditable]')) return
  if (e.code === 'Space' && item.value) {
    e.preventDefault()
    toggle()
  }
}
onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKey)
  cancelAnimationFrame(raf)
})
</script>

<template>
  <Transition name="slide">
    <div v-show="item" class="player matte">
      <audio
        ref="audio"
        preload="auto"
        @play="onPlay"
        @pause="onPause"
        @ended="onPause"
        @loadedmetadata="duration = audio!.duration || duration"
      ></audio>
      <div class="who">
        <div class="orbs">
          <VoiceOrb v-for="v in voices.slice(0, 3)" :key="v.id" :id="v.id" :name="v.name" :size="34" :playing="playing" />
        </div>
        <div class="meta">
          <div class="title" :title="title">{{ title || 'Untitled' }}</div>
          <div class="sub">{{ voices.map((v) => v.name).join(' · ') }}</div>
        </div>
      </div>

      <div class="controls">
        <button class="icon-btn" title="Back 5 s" @click="skip(-5)"><Icon name="undo" :size="16" /></button>
        <button class="play" :title="playing ? 'Pause (Space)' : 'Play (Space)'" @click="toggle">
          <Icon :name="playing ? 'pause' : 'play'" :size="18" />
        </button>
        <span class="t tabular">{{ fmtTime(time) }}</span>
        <Waveform class="wf" :peaks="item?.peaks ?? []" :progress="progress" :height="36" @seek="seek" />
        <span class="t tabular muted">{{ fmtTime(duration) }}</span>
      </div>

      <div class="actions">
        <button class="btn ghost sm rate tabular" title="Playback speed" @click="cycleRate">{{ rate }}×</button>
        <a v-if="item" class="icon-btn" :href="api.downloadURL(item.id)" title="Download WAV"><Icon name="download" /></a>
        <button class="icon-btn" title="Close" @click="(audio?.pause(), (store.player.item = null))"><Icon name="x" /></button>
      </div>
    </div>
  </Transition>
</template>

<style scoped>
.player {
  display: grid;
  grid-template-columns: minmax(180px, 280px) minmax(0, 1fr) auto;
  align-items: center;
  gap: 18px;
  padding: 10px 14px 10px 12px;
  border-radius: var(--radius-lg);
  box-shadow: var(--orbiq-shadow-md);
}
.who {
  display: flex;
  align-items: center;
  gap: 11px;
  min-width: 0;
}
.orbs {
  display: flex;
}
.orbs > * + * {
  margin-left: -12px;
}
.meta {
  min-width: 0;
}
.title {
  font-size: 13px;
  font-weight: 500;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.sub {
  font-size: 12px;
  color: var(--ink-3);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.controls {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.play {
  display: grid;
  place-items: center;
  width: 38px;
  height: 38px;
  flex: none;
  border-radius: 50%;
  border: 0;
  background: var(--btn-dark);
  color: var(--btn-dark-ink);
  cursor: pointer;
  box-shadow: var(--orbiq-shadow-sm);
  transition: transform 0.12s;
}
.play:active {
  transform: scale(0.94);
}
.t {
  font-size: 12px;
  width: 34px;
  text-align: center;
  flex: none;
}
.wf {
  flex: 1;
  min-width: 80px;
}
.actions {
  display: flex;
  align-items: center;
  gap: 2px;
}
.rate {
  min-width: 46px;
}
.slide-enter-active,
.slide-leave-active {
  transition:
    transform 0.22s cubic-bezier(0.2, 0.8, 0.3, 1),
    opacity 0.18s;
}
.slide-enter-from,
.slide-leave-to {
  transform: translateY(12px);
  opacity: 0;
}
@media (max-width: 1000px) {
  .player {
    grid-template-columns: minmax(0, 1fr) auto;
  }
  .who {
    display: none;
  }
}
</style>
