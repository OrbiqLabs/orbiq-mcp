// Dev-only MCP Apps host harness: drives the widget the way Claude would, with every tool
// call forwarded to the local daemon's MCP endpoint. Open under `vite`:
//   http://127.0.0.1:5173/dev/host.html?tool=open_studio   (or search_voices, open_voice_lab,
//   text_to_dialogue — the default, which replays the latest history item)
import { AppBridge, PostMessageTransport } from '@modelcontextprotocol/ext-apps/app-bridge'

const iframe = document.getElementById('app') as HTMLIFrameElement
const log = document.getElementById('log')!
const tool = new URLSearchParams(location.search).get('tool') ?? 'text_to_dialogue'
let theme: 'light' | 'dark' = 'light'

// ---------------------------------------------------------------- minimal MCP client
let session = ''
let seq = 0
async function rpc(method: string, params?: unknown, notify = false): Promise<any> {
  const body: any = { jsonrpc: '2.0', method, params }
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
async function mcpInit() {
  await rpc('initialize', { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 'harness', version: '0' } })
  await rpc('notifications/initialized', {}, true)
}
const callTool = (name: string, args: unknown) => rpc('tools/call', { name, arguments: args ?? {} })

// The player replays the latest generation instead of spending GPU time on a new one.
async function replayLatest() {
  const r = await fetch('/api/history?limit=1').then((r) => r.json())
  const it = r.items[0]
  const args = { inputs: it.segments.map((s: any) => ({ voice_name: s.voice_name, text: s.text })) }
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

void (async () => {
  await mcpInit()
  const bridge = new AppBridge(
    null,
    { name: 'harness', version: '0' },
    { openLinks: {}, serverTools: {}, updateModelContext: {}, message: {} } as any,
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
    if (height) iframe.style.height = `${height}px`
  }
  bridge.oninitialized = async () => {
    if (tool === 'text_to_dialogue') {
      const { args, result } = await replayLatest()
      await bridge.sendToolInput({ arguments: args })
      await bridge.sendToolResult(result as any)
      return
    }
    await bridge.sendToolInput({ arguments: {} })
    await bridge.sendToolResult(await callTool(tool, {}))
  }
  document.getElementById('theme')!.onclick = () => {
    theme = theme === 'light' ? 'dark' : 'light'
    document.body.classList.toggle('dark', theme === 'dark')
    bridge.setHostContext({ theme } as any)
    void bridge.sendHostContextChange({ theme } as any)
  }
  document.querySelectorAll<HTMLAnchorElement>('[data-tool]').forEach((a) => a.classList.toggle('on', a.dataset.tool === tool))
  await bridge.connect(new PostMessageTransport(iframe.contentWindow!, iframe.contentWindow!))
  iframe.src = '/player.html'
})()
