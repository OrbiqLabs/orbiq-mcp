// Browser-side preparation of voice references: decode anything the browser can play,
// downmix to mono, resample to 44.1 kHz, trim silence, and encode 16-bit PCM WAV.

export const REF_RATE = 44100
export const REF_MIN_S = 2
export const REF_MAX_S = 30

export interface PreparedClip {
  wav: Blob
  duration: number
  peaks: number[]
  trimmed: boolean
}

export async function prepareReference(input: Blob): Promise<PreparedClip> {
  const buf = await input.arrayBuffer()
  const ctx = new AudioContext()
  let decoded: AudioBuffer
  try {
    decoded = await ctx.decodeAudioData(buf)
  } finally {
    void ctx.close()
  }
  const frames = Math.ceil(decoded.duration * REF_RATE)
  const off = new OfflineAudioContext(1, Math.max(frames, 1), REF_RATE)
  const src = off.createBufferSource()
  src.buffer = decoded
  src.connect(off.destination) // the destination downmixes to mono with proper channel weighting
  src.start()
  const rendered = await off.startRendering()
  let pcm = trimSilence(rendered.getChannelData(0), REF_RATE)
  let trimmed = false
  if (pcm.length > REF_MAX_S * REF_RATE) {
    pcm = pcm.subarray(0, REF_MAX_S * REF_RATE)
    trimmed = true
  }
  return { wav: encodeWav(pcm, REF_RATE), duration: pcm.length / REF_RATE, peaks: peaks(pcm, 96), trimmed }
}

function trimSilence(x: Float32Array, rate: number): Float32Array {
  let max = 0
  for (let i = 0; i < x.length; i++) max = Math.max(max, Math.abs(x[i]))
  const th = Math.max(0.006, max * 0.02)
  const pad = Math.round(rate * 0.12)
  let a = 0
  while (a < x.length && Math.abs(x[a]) < th) a++
  let b = x.length - 1
  while (b > a && Math.abs(x[b]) < th) b--
  return x.subarray(Math.max(0, a - pad), Math.min(x.length, b + pad))
}

export function encodeWav(pcm: Float32Array, rate: number): Blob {
  const n = pcm.length
  const out = new DataView(new ArrayBuffer(44 + n * 2))
  const w = (o: number, s: string) => {
    for (let i = 0; i < s.length; i++) out.setUint8(o + i, s.charCodeAt(i))
  }
  w(0, 'RIFF')
  out.setUint32(4, 36 + n * 2, true)
  w(8, 'WAVE')
  w(12, 'fmt ')
  out.setUint32(16, 16, true)
  out.setUint16(20, 1, true)
  out.setUint16(22, 1, true)
  out.setUint32(24, rate, true)
  out.setUint32(28, rate * 2, true)
  out.setUint16(32, 2, true)
  out.setUint16(34, 16, true)
  w(36, 'data')
  out.setUint32(40, n * 2, true)
  for (let i = 0; i < n; i++) {
    const s = Math.max(-1, Math.min(1, pcm[i]))
    out.setInt16(44 + i * 2, s < 0 ? s * 0x8000 : s * 0x7fff, true)
  }
  return new Blob([out.buffer], { type: 'audio/wav' })
}

export function peaks(x: Float32Array, n: number): number[] {
  const out = new Array<number>(n).fill(0)
  const step = x.length / n
  let max = 1e-6
  for (let i = 0; i < n; i++) {
    let m = 0
    const a = Math.floor(i * step)
    const b = Math.min(x.length, Math.floor((i + 1) * step))
    for (let j = a; j < b; j++) m = Math.max(m, Math.abs(x[j]))
    out[i] = m
    max = Math.max(max, m)
  }
  return out.map((v) => v / max)
}

/** Microphone recorder producing a Blob the browser can decode. */
export class MicRecorder {
  private rec?: MediaRecorder
  private chunks: Blob[] = []
  private stream?: MediaStream
  analyser?: AnalyserNode
  private ctx?: AudioContext

  async start(): Promise<void> {
    this.stream = await navigator.mediaDevices.getUserMedia({
      audio: { echoCancellation: false, noiseSuppression: true, autoGainControl: true, channelCount: 1 },
    })
    this.ctx = new AudioContext()
    this.analyser = this.ctx.createAnalyser()
    this.analyser.fftSize = 512
    this.ctx.createMediaStreamSource(this.stream).connect(this.analyser)
    this.chunks = []
    this.rec = new MediaRecorder(this.stream)
    this.rec.ondataavailable = (e) => e.data.size && this.chunks.push(e.data)
    this.rec.start(250)
  }

  level(): number {
    if (!this.analyser) return 0
    const d = new Uint8Array(this.analyser.fftSize)
    this.analyser.getByteTimeDomainData(d)
    let s = 0
    for (const v of d) s += ((v - 128) / 128) ** 2
    return Math.min(1, Math.sqrt(s / d.length) * 4)
  }

  stop(): Promise<Blob> {
    return new Promise((resolve) => {
      if (!this.rec) return resolve(new Blob())
      this.rec.onstop = () => {
        this.stream?.getTracks().forEach((t) => t.stop())
        void this.ctx?.close()
        resolve(new Blob(this.chunks, { type: this.rec?.mimeType || 'audio/webm' }))
      }
      this.rec.stop()
    })
  }

  cancel(): void {
    try {
      this.rec?.stop()
    } catch {
      /* already stopped */
    }
    this.stream?.getTracks().forEach((t) => t.stop())
    void this.ctx?.close()
  }
}
