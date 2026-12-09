// Typed client for the orbiq-mcp daemon REST API (/api) and its SSE event stream.

export interface SpeechParams {
  temperature: number
  top_p: number
  top_k: number
  repetition_penalty: number
  seed: number
}

export const DEFAULT_PARAMS: SpeechParams = {
  temperature: 0.7,
  top_p: 0.8,
  top_k: 30,
  repetition_penalty: 1.1,
  seed: 42,
}

export interface Voice {
  voice_id: string
  name: string
  language: string
  description: string
  tags: string[] | null
  ref_text: string
  duration: number
  preset: boolean
  peaks?: number[]
  created_at: string
}

export interface Segment {
  voice_id: string
  voice_name: string
  text: string
}

export interface HistoryItem {
  id: string
  created_at: string
  kind: 'tts' | 'dialogue'
  source: string
  model?: string // "<model id>:<quant>"
  segments: Segment[]
  params: SpeechParams
  duration: number
  wall_ms: number
  rtf: number
  chars: number
  peaks: number[]
}

export interface Health {
  status: string
  abi_version: number
  model: string
  architecture: string
  active_tier: number
  tensor_count: number
  vram_used_bytes: number
  vram_budget_bytes: number
}

export type EngineState = 'stopped' | 'starting' | 'ready' | 'error' | 'external'

export interface EngineStatus {
  state: EngineState
  url: string
  error?: string
  started_at?: string
  ready_at?: string
  health?: Health
  pid?: number
}

export interface SetupState {
  running: boolean
  phase: string
  file?: string
  index: number
  count: number
  done: number
  total: number
  bytes_per_s: number
  error?: string
}

export interface GPU {
  name: string
  driver: string
  mem_total_mib: number
  mem_used_mib: number
  temp_c: number
  utilization: number
}

export interface ModelQuant {
  id: string
  label: string
  gb: number
}

export type ParamKey = 'temperature' | 'top_p' | 'top_k' | 'repetition_penalty'

export interface ParamSpec {
  key: ParamKey
  label: string
  min: number
  max: number
  step: number
  default: number
  digits: number
  recommended_min: number
  recommended_max: number
  left_label?: string
  right_label?: string
  summary: string
  engine_note: string
  caution_low?: number
  caution_low_text?: string
  caution_high?: number
  caution_high_text?: string
}

export interface SamplingSpec {
  params: ParamSpec[]
  seed_min: number
  seed_note: string
}

/** A model family from the daemon's catalog (internal/models). */
export interface ModelSpec {
  id: string
  name: string
  vendor: string
  summary: string
  params: string
  languages: string
  features: string[]
  sample_rate: number
  repo: string
  default_quant: string
  quants: ModelQuant[]
  sampling?: SamplingSpec
}

export interface Readiness {
  external: boolean
  engine_dir: string
  engine_version?: string
  engine_ok: boolean
  model_dir: string
  model_ok: boolean
  model: ModelSpec
  models: ModelSpec[]
  voice_count: number
  quant: string
  data_dir: string
  output_dir: string
  listen: string
  version: string
  queue_length: number
  history_count: number
  executable?: string
}

export interface Status {
  readiness: Readiness
  engine: EngineStatus
  setup: SetupState
  gpu?: GPU
}

export interface Config {
  listen: string
  engine_port: number
  engine_url: string
  engine_dir: string
  engine_tag: string
  model: string
  model_dir: string
  model_repo: string
  quant: string
  cuda_device: number
  vram_budget_mb: number
  output_dir: string
  output_mode: 'files' | 'resources' | 'both'
  auto_start: boolean
}

export interface JobUpdate {
  job_id: string
  client_job_id?: string
  state: 'queued' | 'running' | 'done' | 'error' | 'cancelled'
  position?: number
  done: number
  total: number
  error?: string
  item?: HistoryItem
}

export interface TTSRequest {
  blocks: { voice_id: string; text: string }[]
  params: SpeechParams
  random_seed: boolean
  client_job_id?: string
}

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message)
  }
}

async function req<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const init: RequestInit = { method, signal, headers: {} }
  if (body instanceof FormData) init.body = body
  else if (body !== undefined) {
    init.body = JSON.stringify(body)
    ;(init.headers as Record<string, string>)['Content-Type'] = 'application/json'
  }
  const r = await fetch(path, init)
  if (r.status === 204) return undefined as T
  const text = await r.text()
  let data: any = undefined
  try {
    data = text ? JSON.parse(text) : undefined
  } catch {
    /* non-JSON error body */
  }
  if (!r.ok) throw new ApiError(data?.error ?? (text || r.statusText), r.status)
  return data as T
}

export const api = {
  status: () => req<Status>('GET', '/api/status'),
  setup: (upgradeEngine = false) => req<SetupState>('POST', '/api/setup', upgradeEngine ? { upgrade_engine: true } : undefined),
  cancelSetup: () => req<SetupState>('POST', '/api/setup/cancel'),
  latestEngine: () => req<{ installed: string; latest: string; update_available: boolean }>('GET', '/api/engine/latest'),
  startEngine: () => req<EngineStatus>('POST', '/api/engine/start'),
  stopEngine: () => req<EngineStatus>('POST', '/api/engine/stop'),
  logs: () => req<{ lines: string[] | null }>('GET', '/api/engine/logs'),
  config: () => req<Config>('GET', '/api/config'),
  patchConfig: (p: Partial<Config>) => req<Config>('PATCH', '/api/config', p),

  voices: (search = '') => req<{ voices: Voice[] | null }>('GET', `/api/voices?search=${encodeURIComponent(search)}`),
  createVoice: (fd: FormData) => req<Voice>('POST', '/api/voices', fd),
  patchVoice: (id: string, p: Partial<Pick<Voice, 'name' | 'language' | 'description' | 'ref_text' | 'tags'>>) =>
    req<Voice>('PATCH', `/api/voices/${id}`, p),
  deleteVoice: (id: string) => req<void>('DELETE', `/api/voices/${id}`),
  voiceAudioURL: (id: string) => `/api/voices/${id}/audio`,

  tts: (r: TTSRequest, signal?: AbortSignal) => req<{ job_id: string; item: HistoryItem }>('POST', '/api/tts', r, signal),
  history: (search = '', offset = 0, limit = 50) =>
    req<{ items: HistoryItem[] | null; total: number }>(
      'GET',
      `/api/history?search=${encodeURIComponent(search)}&offset=${offset}&limit=${limit}`,
    ),
  historyItem: (id: string) => req<HistoryItem>('GET', `/api/history/${id}`),
  deleteHistory: (id: string) => req<void>('DELETE', `/api/history/${id}`),
  audioURL: (id: string) => `/api/history/${id}/audio`,
  downloadURL: (id: string) => `/api/history/${id}/audio?download=1`,
}

export type EventHandler = (type: string, data: any) => void

/** SSE with automatic reconnect (EventSource handles retry; we re-attach typed listeners). */
export function subscribe(onEvent: EventHandler, onOpen?: (open: boolean) => void): () => void {
  let es: EventSource | null = null
  let closed = false
  let retry: number | undefined
  const types = ['engine', 'setup', 'job', 'history', 'voices']
  const connect = () => {
    es = new EventSource('/api/events')
    es.onopen = () => onOpen?.(true)
    es.onerror = () => {
      onOpen?.(false)
      if (es?.readyState === EventSource.CLOSED && !closed) {
        es.close()
        retry = window.setTimeout(connect, 2000)
      }
    }
    for (const t of types) {
      es.addEventListener(t, (e) => {
        try {
          onEvent(t, JSON.parse((e as MessageEvent).data))
        } catch {
          /* ignore malformed */
        }
      })
    }
  }
  connect()
  return () => {
    closed = true
    clearTimeout(retry)
    es?.close()
  }
}
