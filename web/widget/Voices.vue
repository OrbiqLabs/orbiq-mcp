<script setup lang="ts">
// Standalone Voices panel (ui://orbiq/voices.html) for search_voices:
// search/filter library, play/pause reference audio via VoiceOrb, read-only details, and Use action.
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import BrandMark from '../src/components/BrandMark.vue'
import VoiceOrb from '../src/components/VoiceOrb.vue'
import Icon from '../src/components/Icon.vue'
import { fmtTime, langName } from '../src/lib/format'
import { call, claimPlayback, connectError, connected, hostCaps, say, shareContext, textOf, toolInput, toolResult, voiceSample, type VoiceCard } from './bridge'

interface InitialPayload {
  voices?: VoiceCard[]
  search?: string
  focus?: string
}

const all = shallowRef<VoiceCard[]>([])
const loading = ref(true)
const error = ref('')
const playError = ref('')
const q = ref('')
const lang = ref('')
const open = ref<string | null>(null)
const playingId = ref('')
const loadingId = ref('')
const used = ref('')
const audioEl = ref<HTMLAudioElement>()
const audioSrc = ref('')
const hydrated = ref(false)

const langs = computed(() => {
  const m = new Map<string, number>()
  all.value.forEach((v) => {
    if (!v.language || !v.language.trim()) return
    const name = langName(v.language)
    if (name && name !== '—') m.set(name, (m.get(name) ?? 0) + 1)
  })
  return [...m].sort((a, b) => b[1] - a[1]).map(([l]) => l)
})

const list = computed(() => {
  const s = q.value.trim().toLowerCase()
  return all.value.filter(
    (v) =>
      (!lang.value || langName(v.language) === lang.value) &&
      (!s || [v.name, v.language, langName(v.language), v.description, ...(v.tags ?? [])].join(' ').toLowerCase().includes(s)),
  )
})

function applyPayload(s: InitialPayload) {
  if (Array.isArray(s.voices)) all.value = s.voices
  if (!hydrated.value) {
    if (s.search) q.value = s.search
    if (s.focus) open.value = s.focus
  }
  loading.value = false
  hydrated.value = true
}

watch(
  toolResult,
  (r) => {
    if (!r) return
    if (r.isError) {
      error.value = textOf(r).replace(/^Error:\s*/, '') || 'Failed to load voices.'
      loading.value = false
      hydrated.value = true
      return
    }
    const s = r.structuredContent as InitialPayload | undefined
    if (s && typeof s === 'object' && Array.isArray(s.voices)) {
      error.value = ''
      const hadSearch = Boolean(s.search)
      applyPayload(s)
      if (hadSearch && connected.value) {
        void loadAll(true)
      }
    }
  },
  { immediate: true },
)

watch(connectError, (e) => {
  if (e) {
    error.value = e
    loading.value = false
  }
})

async function loadAll(preserveFilter = false) {
  try {
    const r = await call<{ voices: VoiceCard[] }>('search_voices')
    if (Array.isArray(r?.voices)) {
      if (!preserveFilter || r.voices.length >= all.value.length) {
        all.value = r.voices
      }
    }
  } catch (e) {
    if (!all.value.length) error.value = (e as Error).message
  } finally {
    loading.value = false
    hydrated.value = true
  }
}

async function togglePlay(v: VoiceCard) {
  const el = audioEl.value
  if (!el) return
  if (playingId.value === v.voice_id) {
    el.pause()
    return
  }
  playError.value = ''
  loadingId.value = v.voice_id
  try {
    const clip = await voiceSample(v.voice_id)
    if (loadingId.value !== v.voice_id) return
    audioSrc.value = clip.src
    await nextTick()
    claimPlayback(el)
    el.currentTime = 0
    await el.play()
    playingId.value = v.voice_id
  } catch (e) {
    if (loadingId.value === v.voice_id) {
      playError.value = (e as Error).message
    }
  } finally {
    if (loadingId.value === v.voice_id) loadingId.value = ''
  }
}

function onAudioPlay() {
  if (audioEl.value) claimPlayback(audioEl.value)
}

function onAudioStop() {
  playingId.value = ''
}

async function useVoice(v: VoiceCard) {
  used.value = v.voice_id
  await shareContext(`The user selected voice "${v.name}" (voice_id ${v.voice_id}, ${langName(v.language)}) in Orbiq Voices.`)
  await say(`Use the voice "${v.name}" (voice_id ${v.voice_id}) for what we generate next.`)
}

onMounted(() => {
  window.setTimeout(() => {
    if (!hydrated.value && connected.value && !toolInput.value) {
      void loadAll()
    }
  }, 900)
})

onBeforeUnmount(() => {
  audioEl.value?.pause()
})
</script>

<template>
  <div class="w-wrap">
    <div class="w-card voices">
      <header class="w-head">
        <BrandMark :size="16" />
        <span class="w-head-title">Voices</span>
        <span class="w-head-meta tabular">{{ all.length }}</span>
      </header>

      <div class="filter-bar">
        <div class="search">
          <Icon name="search" :size="14" />
          <input v-model="q" placeholder="Search by name, accent, mood…" aria-label="Search voices" />
          <button v-if="q" type="button" class="clear-btn" aria-label="Clear search" @click="q = ''">
            <Icon name="x" :size="12" />
          </button>
        </div>
        <div v-if="langs.length > 1" class="chips">
          <button type="button" class="w-chip" :class="{ on: !lang }" @click="lang = ''">All</button>
          <button
            v-for="l in langs"
            :key="l"
            type="button"
            class="w-chip"
            :class="{ on: lang === l }"
            @click="lang = lang === l ? '' : l"
          >
            {{ l }}
          </button>
        </div>
      </div>

      <div v-if="error" class="w-err"><Icon name="alert" :size="14" /> {{ error }}</div>
      <div v-else-if="playError" class="w-err"><Icon name="alert" :size="14" /> {{ playError }}</div>
      <div v-else-if="loading && !all.length" class="sk">
        <div v-for="i in 3" :key="i" class="sk-row"></div>
      </div>

      <ul v-if="list.length" class="list w-scroll">
        <li
          v-for="v in list"
          :key="v.voice_id"
          class="row"
          :class="{ open: open === v.voice_id, playing: playingId === v.voice_id }"
        >
          <div class="main" @click="open = open === v.voice_id ? null : v.voice_id">
            <button
              type="button"
              class="orb-play"
              :aria-label="playingId === v.voice_id ? `Pause ${v.name}` : `Play ${v.name}`"
              :title="playingId === v.voice_id ? 'Pause reference' : 'Play reference'"
              @click.stop="togglePlay(v)"
            >
              <VoiceOrb :id="v.voice_id" :name="v.name" :size="34" :playing="playingId === v.voice_id" />
              <span class="orb-badge" :class="{ active: playingId === v.voice_id || loadingId === v.voice_id }">
                <span v-if="loadingId === v.voice_id" class="mini-spin"></span>
                <Icon v-else :name="playingId === v.voice_id ? 'pause' : 'play'" :size="9" />
              </span>
            </button>

            <div class="info">
              <div class="nm">
                <span class="name-text">{{ v.name }}</span>
                <span class="lang-pill">{{ langName(v.language) }}</span>
                <span v-if="used === v.voice_id" class="selected-badge">
                  <Icon name="check" :size="10" /> Selected
                </span>
              </div>
              <div class="desc">{{ v.description || (v.preset ? 'Preset voice' : 'Cloned voice') }}</div>
            </div>

            <span class="dur tabular">{{ fmtTime(v.reference_seconds) }}</span>

            <button
              v-if="hostCaps.message || hostCaps.updateModelContext"
              type="button"
              class="w-btn sm"
              :class="{ on: used === v.voice_id }"
              @click.stop="useVoice(v)"
            >
              Use
            </button>

            <Icon name="chevron" :size="13" class="chev" />
          </div>

          <div v-if="open === v.voice_id" class="detail">
            <div v-if="v.tags?.length" class="tags">
              <span v-for="t in v.tags" :key="t" class="tag-pill">{{ t }}</span>
            </div>
            <p v-if="v.ref_text" class="reftext">“{{ v.ref_text.normalize('NFC') }}”</p>
            <div class="ref-meta tabular">{{ v.reference_seconds.toFixed(1) }} s reference</div>
          </div>
        </li>
      </ul>

      <p v-else-if="!loading && !error" class="w-muted w-small empty">No voices match your filter.</p>

      <audio
        ref="audioEl"
        :src="audioSrc || undefined"
        preload="auto"
        @play="onAudioPlay"
        @pause="onAudioStop"
        @ended="onAudioStop"
      ></audio>
    </div>
  </div>
</template>

<style scoped>
.voices {
  gap: 10px;
}
.filter-bar {
  display: grid;
  gap: 7px;
}
.search {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 32px;
  padding: 0 11px;
  border-radius: 999px;
  border: 1px solid var(--line-strong);
  background: var(--surface-2);
  color: var(--ink-3);
}
.search:focus-within {
  border-color: var(--primary);
  box-shadow: 0 0 0 2px var(--accent-soft);
}
.search input {
  flex: 1;
  min-width: 0;
  border: 0;
  outline: 0;
  background: none;
  font: inherit;
  font-size: 12.5px;
  color: var(--ink);
}
.clear-btn {
  display: grid;
  place-items: center;
  border: 0;
  padding: 2px;
  background: none;
  color: var(--ink-3);
  cursor: pointer;
}
.chips {
  display: flex;
  gap: 5px;
  flex-wrap: wrap;
}
.list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: 6px;
  max-height: 310px;
}
.row {
  border-radius: 12px;
  border: 1px solid var(--line);
  background: var(--surface-2);
  transition: border-color 0.15s;
}
.row:hover,
.row.open {
  border-color: var(--line-strong);
}
.main {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 7px 10px;
  cursor: pointer;
}
.orb-play {
  position: relative;
  display: inline-grid;
  place-items: center;
  padding: 0;
  border: 0;
  background: none;
  cursor: pointer;
  flex: none;
  border-radius: 50%;
}
.orb-badge {
  position: absolute;
  right: -2px;
  bottom: -2px;
  width: 16px;
  height: 16px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  background: var(--btn-dark);
  color: var(--btn-dark-ink);
  border: 1.5px solid var(--surface-solid);
  box-shadow: 0 1px 2px rgb(0 0 0 / 0.18);
  transition: transform 0.12s;
}
.orb-play:hover .orb-badge,
.orb-badge.active {
  background: var(--primary);
  color: #fff;
  transform: scale(1.06);
}
.mini-spin {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  border: 1.5px solid currentColor;
  border-right-color: transparent;
  animation: spin 0.7s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
.info {
  flex: 1;
  min-width: 0;
}
.nm {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.name-text {
  font-size: 13px;
  font-weight: 600;
  color: var(--ink);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.lang-pill {
  font-size: 11px;
  font-weight: 500;
  color: var(--ink-3);
  background: var(--surface-sunk);
  border-radius: 999px;
  padding: 1px 7px;
  white-space: nowrap;
}
.selected-badge {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 10.5px;
  font-weight: 600;
  color: var(--primary);
  background: var(--accent-soft);
  border-radius: 999px;
  padding: 1px 7px;
  white-space: nowrap;
}
.desc {
  font-size: 11.5px;
  color: var(--ink-3);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.dur {
  font-size: 11.5px;
  color: var(--ink-3);
  flex: none;
}
.chev {
  color: var(--ink-3);
  flex: none;
  transition: transform 0.15s;
}
.open .chev {
  transform: rotate(180deg);
}
.detail {
  display: grid;
  gap: 6px;
  padding: 2px 10px 10px 54px;
  border-top: 1px solid var(--line);
  margin-top: 2px;
  padding-top: 8px;
}
.tags {
  display: flex;
  gap: 4px;
  flex-wrap: wrap;
}
.tag-pill {
  font-size: 11px;
  color: var(--ink-2);
  background: var(--surface-sunk);
  border: 1px solid var(--line);
  border-radius: 6px;
  padding: 1px 7px;
}
.reftext {
  margin: 0;
  font-size: 12px;
  font-style: italic;
  line-height: 1.5;
  color: var(--ink-2);
}
.ref-meta {
  font-size: 11px;
  color: var(--ink-3);
}
.sk {
  display: grid;
  gap: 6px;
}
.sk-row {
  height: 48px;
  border-radius: 12px;
  background: var(--surface-sunk);
  animation: pulse 1.2s ease-in-out infinite;
}
@keyframes pulse {
  50% {
    opacity: 0.5;
  }
}
.empty {
  margin: 2px;
}
@media (max-width: 480px) {
  .dur {
    display: none;
  }
  .detail {
    padding-left: 10px;
  }
}
</style>
