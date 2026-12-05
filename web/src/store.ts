// App-wide reactive state: daemon status (kept live over SSE), voices, the editor draft,
// the current generation job and the bottom player.
import { reactive, watch } from 'vue'
import {
  api,
  subscribe,
  type HistoryItem,
  type JobUpdate,
  type ModelSpec,
  type SamplingSpec,
  type SpeechParams,
  type Status,
  type Voice,
} from './lib/api'
import { FALLBACK_SAMPLING, defaultParamsFrom, normalizeParams, normalizeSeed } from './lib/sampling'

export interface EditorBlock {
  key: number
  voice_id: string
  text: string
}

interface Toast {
  id: number
  kind: 'info' | 'error' | 'ok'
  text: string
}

const DRAFT_KEY = 'orbiq.draft.v1'

interface Draft {
  blocks: EditorBlock[]
  params: SpeechParams
  randomSeed: boolean
}

function loadDraft(): Draft {
  try {
    const d = JSON.parse(localStorage.getItem(DRAFT_KEY) ?? '') as Draft
    if (Array.isArray(d.blocks) && d.blocks.length && d.params) {
      return { ...d, params: normalizeParams(d.params, FALLBACK_SAMPLING) }
    }
  } catch {
    /* first run */
  }
  return {
    blocks: [
      {
        key: 1,
        voice_id: '',
        text: '[warmly] Welcome to Orbiq. Everything you hear is generated on your own GPU — [short pause] no cloud, no queue, no meter running. <emphasis>Try a tag</emphasis>, or add a second speaker for dialogue.',
      },
    ],
    params: defaultParamsFrom(FALLBACK_SAMPLING),
    randomSeed: true,
  }
}

const draft = loadDraft()
let nextKey = Math.max(...draft.blocks.map((b) => b.key)) + 1

export const store = reactive({
  status: null as Status | null,
  connected: false,
  voices: [] as Voice[],
  voicesLoaded: false,
  historyVersion: 0,

  blocks: draft.blocks,
  params: draft.params,
  randomSeed: draft.randomSeed,

  job: null as (JobUpdate & { started: number }) | null,
  generating: false,

  player: { item: null as HistoryItem | null, autoplay: false, nonce: 0 },
  toasts: [] as Toast[],
  theme: (localStorage.getItem('orbiq.theme') as 'light' | 'dark' | null) ?? 'light',
})

watch(
  () => [store.blocks, store.params, store.randomSeed],
  () => {
    const d: Draft = { blocks: store.blocks, params: store.params, randomSeed: store.randomSeed }
    localStorage.setItem(DRAFT_KEY, JSON.stringify(d))
  },
  { deep: true },
)

watch(
  () => store.theme,
  (t) => {
    document.documentElement.dataset.theme = t
    localStorage.setItem('orbiq.theme', t)
  },
  { immediate: true },
)

let toastId = 0
export function toast(text: string, kind: Toast['kind'] = 'info', ms = 4200) {
  const id = ++toastId
  store.toasts.push({ id, kind, text })
  window.setTimeout(() => dismissToast(id), ms)
}
export function dismissToast(id: number) {
  const i = store.toasts.findIndex((t) => t.id === id)
  if (i >= 0) store.toasts.splice(i, 1)
}

/** The configured model's catalog entry (null until the first status arrives). */
export function currentModel(): ModelSpec | null {
  return store.status?.readiness.model ?? null
}

/** The active model's sampling schema, falling back to Drama-3 defaults before status arrives. */
export function currentSampling(): SamplingSpec {
  const s = currentModel()?.sampling
  return s?.params?.length ? s : FALLBACK_SAMPLING
}

let activeAudio: HTMLAudioElement | null = null
/** Ensures only one audio element plays at a time across PlayerBar, VoicesView, and VoiceModal. */
export function claimPlayback(el: HTMLAudioElement | null) {
  if (activeAudio && activeAudio !== el) {
    activeAudio.pause()
  }
  activeAudio = el
}

/** Display name of the configured model, e.g. "Drama-3"; generic until status loads. */
export function modelName(): string {
  return currentModel()?.name ?? 'the model'
}

/** "Name · QUANT" for a history item's "<id>:<quant>" reference, falling back to the raw ref. */
export function modelLabel(ref?: string): string {
  if (!ref) return ''
  const [id, quant] = ref.split(':')
  const spec = store.status?.readiness.models?.find((m) => m.id === id)
  return spec ? (quant ? `${spec.name} · ${quant}` : spec.name) : ref
}

export function voiceById(id: string): Voice | undefined {
  return store.voices.find((v) => v.voice_id === id)
}

export function newBlock(voice_id = '', text = ''): EditorBlock {
  return { key: nextKey++, voice_id, text }
}

export async function refreshStatus() {
  try {
    const st = await api.status()
    store.status = st
    if (st.readiness.model?.sampling?.params?.length) {
      Object.assign(store.params, normalizeParams(store.params, st.readiness.model.sampling))
    }
  } catch {
    store.connected = false
  }
}

export async function loadVoices() {
  try {
    store.voices = (await api.voices()).voices ?? []
    store.voicesLoaded = true
    const first = (store.voices.find((v) => v.language.toLowerCase().startsWith('en')) ?? store.voices[0])?.voice_id ?? ''
    for (const b of store.blocks) {
      if (!b.voice_id || !voiceById(b.voice_id)) b.voice_id = first
    }
  } catch (e) {
    toast(`Could not load voices: ${(e as Error).message}`, 'error')
  }
}

export function play(item: HistoryItem, autoplay = true) {
  store.player.item = item
  store.player.autoplay = autoplay
  store.player.nonce++
}

let abort: AbortController | null = null
let activeClientJobId = ''

export async function generate() {
  if (store.generating) return
  const blocks = store.blocks
    .filter((b) => b.text.trim())
    .map((b) => ({ voice_id: b.voice_id, text: b.text.trim() }))
  if (!blocks.length) return toast('Write something first.', 'info')
  if (blocks.some((b) => !b.voice_id)) return toast('Pick a voice for every speaker.', 'info')
  const spec = currentSampling()
  const params = normalizeParams(store.params, spec)
  if (!store.randomSeed) params.seed = normalizeSeed(params.seed, spec)
  Object.assign(store.params, params)
  const clientJobId = 'pg_' + Date.now().toString(36) + '_' + Math.random().toString(36).slice(2, 7)
  activeClientJobId = clientJobId
  store.generating = true
  store.job = { job_id: '', client_job_id: clientJobId, state: 'queued', done: 0, total: 0, started: performance.now() }
  abort = new AbortController()
  try {
    const r = await api.tts({ blocks, params, random_seed: store.randomSeed, client_job_id: clientJobId }, abort.signal)
    if (store.randomSeed) store.params.seed = normalizeSeed(r.item.params.seed, spec)
    play(r.item)
    store.historyVersion++
  } catch (e) {
    if ((e as Error).name !== 'AbortError') toast((e as Error).message, 'error', 7000)
  } finally {
    store.generating = false
    store.job = null
    activeClientJobId = ''
    abort = null
  }
}

export function cancelGenerate() {
  abort?.abort()
}

let started = false
export function startLive() {
  if (started) return
  started = true
  void refreshStatus()
  void loadVoices()
  subscribe(
    (type, data) => {
      const st = store.status
      switch (type) {
        case 'engine':
          if (st) st.engine = data
          if (data.state === 'ready' || data.state === 'stopped') void refreshStatus()
          break
        case 'setup':
          if (st) st.setup = data
          if (!data.running) {
            void refreshStatus()
            void loadVoices()
          }
          break
        case 'job': {
          const u = data as JobUpdate
          if (store.generating && store.job && activeClientJobId && u.client_job_id === activeClientJobId) {
            Object.assign(store.job, u)
          }
          break
        }
        case 'history':
          store.historyVersion++
          break
        case 'voices':
          void loadVoices()
          break
      }
    },
    (open) => {
      store.connected = open
      if (open) void refreshStatus()
    },
  )
  // GPU memory/utilisation are not pushed; poll lightly while the tab is visible.
  window.setInterval(() => {
    if (document.visibilityState === 'visible') void refreshStatus()
  }, 5000)
}
