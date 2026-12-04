// Dev-only MCP Apps host harness: drives player.html the way Claude would, with the latest
// history item from the local daemon. Open http://127.0.0.1:5173/dev/host.html under `vite`.
import { AppBridge, PostMessageTransport } from '@modelcontextprotocol/ext-apps/app-bridge'

const iframe = document.getElementById('app') as HTMLIFrameElement
const log = document.getElementById('log')!
let theme: 'light' | 'dark' = 'light'

async function latest() {
  const r = await fetch('/api/history?limit=1').then((r) => r.json())
  return r.items[0]
}

async function b64(url: string) {
  const buf = new Uint8Array(await fetch(url).then((r) => r.arrayBuffer()))
  let s = ''
  for (let i = 0; i < buf.length; i += 0x8000) s += String.fromCharCode(...buf.subarray(i, i + 0x8000))
  return btoa(s)
}

void (async () => {
  const bridge = new AppBridge(
    null,
    { name: 'harness', version: '0' },
    { openLinks: {}, serverTools: {} } as any,
    { hostContext: { theme, toolInfo: { tool: { name: 'text_to_dialogue', inputSchema: { type: 'object' } } } } as any },
  )
  bridge.onopenlink = async ({ url }) => {
    window.open(url, '_blank')
    return {}
  }
  bridge.oncalltool = async (p) => {
    log.textContent = `tools/call ${p.name}`
    if (p.name === 'get_audio_clip') {
      const id = (p.arguments as any).history_id
      return {
        content: [{ type: 'text', text: 'ok' }],
        structuredContent: { history_id: id, mime_type: 'audio/wav', data: await b64(`/api/history/${id}/audio`) },
      }
    }
    return { isError: true, content: [{ type: 'text', text: `${p.name} is not wired in the harness` }] }
  }
  ;(bridge as any).onsizechange = ({ height }: { height?: number }) => {
    if (height) iframe.style.height = `${height}px`
  }
  bridge.oninitialized = async () => {
    const it = await latest()
    const args = { inputs: it.segments.map((s: any) => ({ voice_name: s.voice_name, text: s.text })) }
    await bridge.sendToolInput({ arguments: args })
    await new Promise((r) => setTimeout(r, 900))
    await bridge.sendToolResult({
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
        playground_url: `${location.origin}/#/history?id=${it.id}`,
        peaks: it.peaks,
        turns: it.segments.map((s: any) => ({ voice: s.voice_name, voice_id: s.voice_id, text: s.text })),
      },
    } as any)
  }
  document.getElementById('theme')!.onclick = () => {
    theme = theme === 'light' ? 'dark' : 'light'
    document.body.classList.toggle('dark', theme === 'dark')
    bridge.setHostContext({ theme } as any)
    void bridge.sendHostContextChange({ theme } as any)
  }
  await bridge.connect(new PostMessageTransport(iframe.contentWindow!, iframe.contentWindow!))
  iframe.src = '/player.html'
})()
