// One MCP App connection shared by every view. Host notifications are mirrored into
// reactive refs, so views just watch them; helpers wrap the app-only tools.
import { ref, shallowRef } from 'vue'
import { App, applyDocumentTheme, applyHostFonts, applyHostStyleVariables } from '@modelcontextprotocol/ext-apps'
import type { SamplingSpec } from '../src/lib/api'
import { filterHostStyleVariables } from './hostStyles'

export type View = 'player' | 'voices' | 'studio' | 'lab'

export interface VoiceCard {
  voice_id: string
  name: string
  language: string
  description: string
  tags: string[] | null
  reference_seconds: number
  preset: boolean
  ref_text?: string
  peaks?: number[]
}

export interface ViewModel {
  name: string
  label: string
  features: string[] | null
  ready: boolean
  sampling?: SamplingSpec
}

export interface Turn {
  voice: string
  voice_id: string
  text: string
}

export interface GenResult {
  history_id: string
  kind: 'tts' | 'dialogue'
  voices: string[]
  text: string
  duration_s: number
  wall_ms: number
  rtf: number
  seed: number
  model?: string
  file_path?: string
  playground_url: string
  peaks: number[]
  turns?: Turn[]
}

export interface ToolResult {
  isError?: boolean
  structuredContent?: unknown
  content?: { type: string; text?: string }[]
}

export const app = new App({ name: 'orbiq', version: '0.2.0' }, {}, { autoResize: true })

export const connected = ref(false)
export const connectError = ref('')
export const toolName = ref('')
export const toolInput = shallowRef<Record<string, any> | null>(null)
export const toolResult = shallowRef<ToolResult | null>(null)
export const cancelled = ref(false)

const TOOL_VIEWS: Record<string, View> = {
  text_to_speech: 'player',
  text_to_dialogue: 'player',
  search_voices: 'voices',
  get_voice: 'voices',
  open_studio: 'studio',
  open_voice_lab: 'lab',
}

/** The view this resource was served for (data-view on <html>), else inferred from the tool. */
export function initialView(): View {
  const v = document.documentElement.dataset.view as View | undefined
  if (v && v !== 'player') return v
  return TOOL_VIEWS[toolName.value] ?? v ?? 'player'
}

function setTheme(t?: string) {
  if (t === 'dark' || t === 'light') {
    applyDocumentTheme(t)
    document.documentElement.dataset.theme = t
  }
}
function setStyles(styles: unknown) {
  const s = styles as { css?: { fonts?: string }; variables?: Record<string, string | undefined> } | undefined
  if (typeof s?.css?.fonts === 'string') applyHostFonts(s.css.fonts)
  const filtered = filterHostStyleVariables(s?.variables)
  if (Object.keys(filtered).length) applyHostStyleVariables(filtered as Parameters<typeof applyHostStyleVariables>[0])
}

app.ontoolinput = (p) => {
  toolInput.value = (p.arguments ?? null) as Record<string, any> | null
}
app.ontoolresult = (p) => {
  toolResult.value = p as ToolResult
}
app.ontoolcancelled = () => {
  cancelled.value = true
}
app.onhostcontextchanged = (ctx) => {
  setTheme(ctx.theme)
  setStyles(ctx.styles)
}

export async function connect(): Promise<void> {
  try {
    await app.connect()
    const ctx = app.getHostContext()
    setTheme(ctx?.theme)
    setStyles(ctx?.styles)
    toolName.value = ctx?.toolInfo?.tool?.name ?? ''
    connected.value = true
  } catch (e) {
    connectError.value = `Could not connect to the host: ${(e as Error).message}`
  }
}

export function textOf(r: ToolResult | null | undefined): string {
  return (r?.content ?? [])
    .filter((c) => c.type === 'text')
    .map((c) => c.text)
    .join('\n')
}

/** Calls a server tool and returns its structured content, throwing on tool errors. */
export async function call<T>(name: string, args: Record<string, unknown> = {}): Promise<T> {
  const r = (await app.callServerTool({ name, arguments: args })) as ToolResult
  if (r.isError) throw new Error(textOf(r).replace(/^Error:\s*/, '') || `${name} failed`)
  return r.structuredContent as T
}

// ---------------------------------------------------------------- audio helpers

interface Clip {
  mime_type: string
  data: string
  duration_s: number
  peaks: number[]
}

export interface Audio {
  src: string
  duration: number
  peaks: number[]
}

const sampleCache = new Map<string, Promise<Audio>>()

/** A voice's reference recording, fetched once per view. */
export function voiceSample(voiceId: string): Promise<Audio> {
  let p = sampleCache.get(voiceId)
  if (!p) {
    p = call<Clip>('get_voice_sample', { voice_id: voiceId }).then(toAudio)
    p.catch(() => sampleCache.delete(voiceId))
    sampleCache.set(voiceId, p)
  }
  return p
}

/** The audio of a generation. */
export function generationAudio(historyId: string): Promise<Audio> {
  return call<Clip>('get_audio_clip', { history_id: historyId }).then(toAudio)
}

function toAudio(c: Clip): Audio {
  return { src: `data:${c.mime_type || 'audio/wav'};base64,${c.data}`, duration: c.duration_s, peaks: c.peaks ?? [] }
}

/** Generates speech: one block uses text_to_speech, several use text_to_dialogue. */
export function synthesize(blocks: { voice_id: string; text: string }[], extra: Record<string, unknown> = {}): Promise<GenResult> {
  if (blocks.length === 1) return call<GenResult>('text_to_speech', { text: blocks[0].text, voice_id: blocks[0].voice_id, ...extra })
  return call<GenResult>('text_to_dialogue', { inputs: blocks.map((b) => ({ text: b.text, voice_id: b.voice_id })), ...extra })
}

/** Posts a user message into the conversation (falls back silently when the host refuses). */
export async function say(text: string): Promise<boolean> {
  try {
    const r = await app.sendMessage({ role: 'user', content: [{ type: 'text', text }] })
    return !r.isError
  } catch {
    return false
  }
}

/** Shares view state with the model for its next turn, without sending a message. */
export async function shareContext(text: string): Promise<void> {
  try {
    await app.updateModelContext({ content: [{ type: 'text', text }] })
  } catch {
    /* optional host capability */
  }
}

export function has(model: ViewModel | null | undefined, feature: string): boolean {
  const f = model?.features
  return !f || f.includes(feature)
}

// Only one clip plays at a time across the whole view.
let current: HTMLAudioElement | null = null
export function claimPlayback(el: HTMLAudioElement) {
  if (current && current !== el) current.pause()
  current = el
}
