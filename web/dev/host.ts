// Dev-only MCP Apps host harness: routes each tool to its standalone HTML panel
// (player.html, composer.html, voices.html, clone.html), proxies /mcp when available,
// and falls back cleanly to realistic mock data when running without a live GPU/history.
import { AppBridge, PostMessageTransport } from '@modelcontextprotocol/ext-apps/app-bridge'

const params = new URLSearchParams(location.search)
const iframe = document.getElementById('app') as HTMLIFrameElement
const log = document.getElementById('log')!
const themeBtn = document.getElementById('theme') as HTMLButtonElement
const capsBtn = document.getElementById('caps') as HTMLButtonElement
const promptEl = document.getElementById('prompt')!

const tool = params.get('tool') ?? 'text_to_dialogue'
let theme: 'light' | 'dark' = params.get('theme') === 'dark' ? 'dark' : 'light'
let capsMode: 'full' | 'limited' = params.get('caps') === 'limited' ? 'limited' : 'full'
const forceMock = params.get('mock') === '1'
let mockMode = forceMock

const TOOL_ENTRIES: Record<string, string> = {
  text_to_speech: '/player.html',
  text_to_dialogue: '/player.html',
  open_studio: '/composer.html',
  search_voices: '/voices.html',
  open_voice_lab: '/clone.html',
}

const TOOL_LABELS: Record<string, string> = {
  text_to_speech: 'text_to_speech → player.html',
  text_to_dialogue: 'text_to_dialogue → player.html',
  open_studio: 'open_studio → composer.html',
  search_voices: 'search_voices → voices.html',
  open_voice_lab: 'open_voice_lab → clone.html',
}

// ---------------------------------------------------------------- mock data & wav generator

function makePeaks(n: number, seed = 1): number[] {
  const out: number[] = []
  let s = seed
  for (let i = 0; i < n; i++) {
    s = (s * 1664525 + 1013904223) >>> 0
    const env = Math.sin(((i + 0.5) / n) * Math.PI)
    out.push(Number((0.18 + 0.78 * env * ((s & 0xff) / 255)).toFixed(3)))
  }
  return out
}

function makeToneWavBase64(durationSec = 2.4, freq = 330): string {
  const rate = 22050
  const count = Math.floor(rate * durationSec)
  const buf = new ArrayBuffer(44 + count * 2)
  const dv = new DataView(buf)
  const str = (o: number, s: string) => {
    for (let i = 0; i < s.length; i++) dv.setUint8(o + i, s.charCodeAt(i))
  }
  str(0, 'RIFF')
  dv.setUint32(4, 36 + count * 2, true)
  str(8, 'WAVE')
  str(12, 'fmt ')
  dv.setUint32(16, 16, true)
  dv.setUint16(20, 1, true)
  dv.setUint16(22, 1, true)
  dv.setUint32(24, rate, true)
  dv.setUint32(28, rate * 2, true)
  dv.setUint16(32, 2, true)
  dv.setUint16(34, 16, true)
  str(36, 'data')
  dv.setUint32(40, count * 2, true)
  for (let i = 0; i < count; i++) {
    const t = i / rate
    const env = Math.min(1, t * 14) * Math.min(1, (durationSec - t) * 10)
    const sample = env * 0.18 * (Math.sin(2 * Math.PI * freq * t) + 0.45 * Math.sin(2 * Math.PI * (freq * 1.5) * t))
    dv.setInt16(44 + i * 2, Math.round(sample * 0x7fff), true)
  }
  const bytes = new Uint8Array(buf)
  let bin = ''
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i])
  return btoa(bin)
}

const MOCK_VOICES = [
  {
    voice_id: 'sunny',
    name: 'Sunny',
    language: 'English',
    description: 'Warm, clear studio narrator with natural phrasing',
    tags: ['warm', 'narration', 'clear'],
    reference_seconds: 8.4,
    preset: true,
    ref_text: 'The morning light spilled across the kitchen table, and for a moment everything felt possible.',
    peaks: makePeaks(48, 11),
  },
  {
    voice_id: 'bao',
    name: 'Bảo',
    language: 'Vietnamese',
    description: 'Calm northern-accent storyteller, crisp consonants',
    tags: ['calm', 'storytelling', 'vietnamese'],
    reference_seconds: 9.2,
    preset: true,
    ref_text: 'Ánh nắng buổi sáng tràn qua khung cửa sổ, và trong một khoảnh khắc mọi thứ dường như đều có thể.',
    peaks: makePeaks(48, 22),
  },
  {
    voice_id: 'lan',
    name: 'Lan',
    language: 'Chinese',
    description: 'Gentle Mandarin conversational voice',
    tags: ['gentle', 'conversational'],
    reference_seconds: 7.6,
    preset: true,
    ref_text: '清晨的阳光洒在厨房的餐桌上，那一刻，一切仿佛都有可能。',
    peaks: makePeaks(48, 33),
  },
  {
    voice_id: 'hana',
    name: 'Hana',
    language: 'Japanese',
    description: 'Bright, expressive Tokyo cadence',
    tags: ['bright', 'expressive'],
    reference_seconds: 8.1,
    preset: true,
    ref_text: '朝の光が台所のテーブルに差し込み、一瞬、何でもできるような気がした。',
    peaks: makePeaks(48, 44),
  },
  {
    voice_id: 'mateo',
    name: 'Mateo',
    language: 'Spanish',
    description: 'Deep, unhurried documentary baritone',
    tags: ['deep', 'baritone', 'calm'],
    reference_seconds: 10.5,
    preset: false,
    ref_text: 'La luz de la mañana se derramaba sobre la mesa de la cocina, y por un momento todo parecía posible.',
    peaks: makePeaks(48, 55),
  },
]

const MOCK_MODEL = {
  name: 'Drama-3',
  label: 'Drama-3 · OQ2_M',
  features: ['audio_tags', 'dialogue', 'voice_cloning'],
  ready: true,
}

const mockClips = new Map<string, { data: string; duration_s: number; peaks: number[] }>()

function ensureMockTake(name: string, args: any) {
  const id = `mock_${Date.now().toString(36)}`
  const isDialogue = name === 'text_to_dialogue'
  const turns = isDialogue
    ? (args.inputs ?? [
        { voice_id: 'sunny', text: '[warmly] Welcome to Orbiq v0.2.0. Everything renders locally on your GPU.' },
        { voice_id: 'bao', text: '[curious] Wait — even long Vietnamese passages without breaking prosody?' },
        { voice_id: 'sunny', text: '[chuckles] <emphasis>Especially</emphasis> long passages, with rolling reference context.' },
      ]).map((t: any) => {
        const v = MOCK_VOICES.find((x) => x.voice_id === t.voice_id || x.name === t.voice_name) ?? MOCK_VOICES[0]
        return { voice: v.name, voice_id: v.voice_id, text: t.text }
      })
    : (() => {
        const v = MOCK_VOICES.find((x) => x.voice_id === args.voice_id || x.name === args.voice_name) ?? MOCK_VOICES[0]
        return [{ voice: v.name, voice_id: v.voice_id, text: args.text ?? '[warmly] Welcome to Orbiq. <emphasis>Your local studio</emphasis> is ready.' }]
      })()
  const duration_s = isDialogue ? 6.4 : 4.2
  const wall_ms = Math.round((duration_s / 3.3) * 1000)
  const peaks = makePeaks(80, id.length * 17)
  mockClips.set(id, { data: makeToneWavBase64(duration_s, isDialogue ? 330 : 392), duration_s, peaks })
  return {
    args,
    result: {
      content: [{ type: 'text', text: 'Success (mock).' }],
      structuredContent: {
        history_id: id,
        kind: isDialogue ? 'dialogue' : 'tts',
        voices: [...new Set(turns.map((t: any) => t.voice))],
        text: turns.map((t: any) => t.text).join('\n'),
        duration_s,
        wall_ms,
        rtf: Number((wall_ms / 1000 / duration_s).toFixed(2)),
        seed: args.seed ?? 42,
        model: 'drama-3:OQ2_M',
        playground_url: `${location.origin}/#/history?id=${id}`,
        peaks,
        turns,
      },
    },
  }
}

function mockCall(name: string, args: any): any {
  if (name === 'open_studio') {
    return {
      content: [{ type: 'text', text: 'Opened composer (mock).' }],
      structuredContent: {
        voices: MOCK_VOICES,
        blocks: [{ voice_id: 'sunny', text: '[warmly] Welcome to Orbiq. [short pause] <emphasis>Try an audio tag</emphasis>, or add another speaker.' }],
        model: MOCK_MODEL,
        sampling: { temperature: 0.65 },
      },
    }
  }
  if (name === 'search_voices') {
    return {
      content: [{ type: 'text', text: 'Voices (mock).' }],
      structuredContent: { voices: MOCK_VOICES, model: MOCK_MODEL },
    }
  }
  if (name === 'open_voice_lab') {
    return {
      content: [{ type: 'text', text: 'Voice clone ready (mock).' }],
      structuredContent: { model: MOCK_MODEL },
    }
  }
  if (name === 'get_voice_sample') {
    const v = MOCK_VOICES.find((x) => x.voice_id === args?.voice_id) ?? MOCK_VOICES[0]
    return {
      content: [{ type: 'text', text: 'sample' }],
      structuredContent: {
        voice_id: v.voice_id,
        mime_type: 'audio/wav',
        data: makeToneWavBase64(2.1, 340 + (v.voice_id.charCodeAt(0) % 5) * 40),
        duration_s: 2.1,
        peaks: v.peaks,
      },
    }
  }
  if (name === 'get_audio_clip') {
    const clip = mockClips.get(args?.history_id) ?? { data: makeToneWavBase64(3.2, 370), duration_s: 3.2, peaks: makePeaks(80, 99) }
    return {
      content: [{ type: 'text', text: 'clip' }],
      structuredContent: { history_id: args?.history_id, mime_type: 'audio/wav', ...clip },
    }
  }
  if (name === 'text_to_speech' || name === 'text_to_dialogue') {
    return ensureMockTake(name, args ?? {}).result
  }
  if (name === 'create_voice') {
    const id = `cloned_${Date.now().toString(36)}`
    const voice = {
      voice_id: id,
      name: args?.name ?? 'Cloned voice',
      language: args?.language ?? 'English',
      description: args?.description ?? '',
      tags: null,
      reference_seconds: 8.6,
      preset: false,
      ref_text: args?.ref_text ?? '',
      peaks: makePeaks(48, 77),
    }
    MOCK_VOICES.unshift(voice)
    return { content: [{ type: 'text', text: 'Voice created (mock).' }], structuredContent: { voice } }
  }
  throw new Error(`Unsupported mock tool: ${name}`)
}

// ---------------------------------------------------------------- minimal MCP client
let session = ''
let seq = 0
let mcpReady = false

async function rpc(method: string, reqParams?: unknown, notify = false): Promise<any> {
  const body: any = { jsonrpc: '2.0', method, params: reqParams }
  if (!notify) body.id = ++seq
  const r = await fetch('/mcp', {
    method: 'POST',
    headers: {
      'content-type': 'application/json',
      accept: 'application/json, text/event-stream',
      ...(session ? { 'mcp-session-id': session } : {}),
    },
    body: JSON.stringify(body),
  })
  if (!r.ok) throw new Error(`HTTP ${r.status}`)
  session = r.headers.get('mcp-session-id') ?? session
  if (notify) return null
  const text = await r.text()
  const json = r.headers.get('content-type')?.includes('event-stream')
    ? text
        .split('\n')
        .filter((l) => l.startsWith('data:'))
        .map((l) => JSON.parse(l.slice(5)))
        .find((m) => m.id === body.id)
    : JSON.parse(text)
  if (json?.error) throw new Error(json.error.message)
  return json?.result
}

async function tryInitMCP() {
  if (forceMock) return
  try {
    await rpc('initialize', { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 'harness', version: '0' } })
    await rpc('notifications/initialized', {}, true)
    mcpReady = true
  } catch {
    mockMode = true
  }
}

async function callTool(name: string, args: unknown): Promise<any> {
  if (mockMode || !mcpReady) return mockCall(name, args)
  try {
    const res = await rpc('tools/call', { name, arguments: args ?? {} })
    const sc = res?.structuredContent
    if (res?.isError && (name === 'text_to_speech' || name === 'text_to_dialogue' || name === 'create_voice')) {
      mockMode = true
      return mockCall(name, args)
    }
    if ((name === 'search_voices' || name === 'open_studio') && (!sc?.voices || !sc.voices.length)) {
      mockMode = true
      return mockCall(name, args)
    }
    return res
  } catch {
    mockMode = true
    return mockCall(name, args)
  }
}

async function replayLatest(targetTool: string) {
  if (!forceMock) {
    try {
      const r = await fetch('/api/history?limit=1').then((res) => res.json())
      const it = r?.items?.[0]
      if (it) {
        const args =
          it.segments?.length > 1
            ? { inputs: it.segments.map((s: any) => ({ voice_name: s.voice_name, text: s.text })) }
            : { voice_name: it.segments?.[0]?.voice_name, text: it.segments?.[0]?.text }
        const result = {
          content: [{ type: 'text', text: 'Success.' }],
          structuredContent: {
            history_id: it.id,
            kind: it.kind,
            voices: [...new Set(it.segments.map((s: any) => s.voice_name))],
            text: it.segments.map((s: any) => s.text).join('\n'),
            duration_s: it.duration,
            wall_ms: it.wall_ms,
            rtf: it.rtf,
            seed: it.params.seed,
            model: it.model,
            playground_url: `${location.origin}/#/history?id=${it.id}`,
            peaks: it.peaks,
            turns: it.segments.map((s: any) => ({ voice: s.voice_name, voice_id: s.voice_id, text: s.text })),
          },
        }
        return { args, result }
      }
    } catch {
      /* fall through to mock */
    }
  }
  mockMode = true
  return ensureMockTake(targetTool, {})
}

function syncHeader() {
  document.body.classList.toggle('dark', theme === 'dark')
  themeBtn.textContent = `Theme: ${theme}`
  capsBtn.textContent = `Caps: ${capsMode}`
  promptEl.textContent = `${TOOL_LABELS[tool] ?? tool}${mockMode ? ' (mock)' : ''}`
}

void (async () => {
  await tryInitMCP()
  syncHeader()

  const hostCaps =
    capsMode === 'limited'
      ? { serverTools: {} }
      : { openLinks: {}, serverTools: {}, updateModelContext: {}, message: {} }

  const bridge = new AppBridge(
    null,
    { name: 'harness', version: '0.2.0' },
    hostCaps as any,
    { hostContext: { theme, toolInfo: { tool: { name: tool, inputSchema: { type: 'object' } } } } as any },
  )
  bridge.onopenlink = async ({ url }) => {
    window.open(url, '_blank')
    return {}
  }
  bridge.oncalltool = async (p) => {
    log.textContent = `tools/call ${p.name}`
    return callTool(p.name, p.arguments)
  }
  ;(bridge as any).onmessage = async (p: any) => {
    log.textContent = `ui/message: ${p.content?.[0]?.text ?? ''}`
    return {}
  }
  ;(bridge as any).onupdatemodelcontext = async (p: any) => {
    log.textContent = `context: ${p.content?.[0]?.text ?? ''}`
    return {}
  }
  ;(bridge as any).onsizechange = ({ height }: { height?: number }) => {
    if (height) iframe.style.height = `${Math.ceil(height)}px`
  }
  bridge.oninitialized = async () => {
    if (tool === 'text_to_dialogue' || tool === 'text_to_speech') {
      const { args, result } = await replayLatest(tool)
      syncHeader()
      await bridge.sendToolInput({ arguments: args })
      await bridge.sendToolResult(result as any)
      return
    }
    await bridge.sendToolInput({ arguments: {} })
    const res = await callTool(tool, {})
    syncHeader()
    await bridge.sendToolResult(res)
  }

  themeBtn.onclick = () => {
    theme = theme === 'light' ? 'dark' : 'light'
    syncHeader()
    bridge.setHostContext({ theme } as any)
    void bridge.sendHostContextChange({ theme } as any)
  }
  capsBtn.onclick = () => {
    const next = new URLSearchParams(location.search)
    next.set('caps', capsMode === 'full' ? 'limited' : 'full')
    location.search = next.toString()
  }
  document.querySelectorAll<HTMLAnchorElement>('[data-tool]').forEach((a) => {
    a.classList.toggle('on', a.dataset.tool === tool)
    a.onclick = (e) => {
      e.preventDefault()
      const next = new URLSearchParams(location.search)
      next.set('tool', a.dataset.tool!)
      location.search = next.toString()
    }
  })

  await bridge.connect(new PostMessageTransport(iframe.contentWindow!, iframe.contentWindow!))
  iframe.src = TOOL_ENTRIES[tool] ?? '/player.html'
})()
