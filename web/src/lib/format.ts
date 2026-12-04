export function fmtTime(sec: number): string {
  if (!isFinite(sec) || sec < 0) sec = 0
  const m = Math.floor(sec / 60)
  const s = Math.floor(sec % 60)
  return `${m}:${s.toString().padStart(2, '0')}`
}

export function fmtBytes(n: number): string {
  if (n >= 1e9) return `${(n / 1e9).toFixed(2)} GB`
  if (n >= 1e6) return `${(n / 1e6).toFixed(1)} MB`
  if (n >= 1e3) return `${(n / 1e3).toFixed(0)} KB`
  return `${n} B`
}

export function fmtAgo(iso: string): string {
  const t = new Date(iso).getTime()
  if (!t) return ''
  const d = (Date.now() - t) / 1000
  if (d < 45) return 'just now'
  if (d < 3600) return `${Math.round(d / 60)}m ago`
  if (d < 86400) return `${Math.round(d / 3600)}h ago`
  if (d < 86400 * 7) return `${Math.round(d / 86400)}d ago`
  return new Date(iso).toLocaleDateString(undefined, { month: 'short', day: 'numeric' })
}

export function fmtDate(iso: string): string {
  const d = new Date(iso)
  return d.toLocaleString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })
}

export const LANGUAGES: { code: string; name: string }[] = [
  { code: 'en', name: 'English' },
  { code: 'vi', name: 'Vietnamese' },
  { code: 'zh', name: 'Chinese' },
  { code: 'ja', name: 'Japanese' },
  { code: 'ko', name: 'Korean' },
  { code: 'es', name: 'Spanish' },
  { code: 'fr', name: 'French' },
  { code: 'de', name: 'German' },
  { code: 'it', name: 'Italian' },
  { code: 'pt', name: 'Portuguese' },
  { code: 'ru', name: 'Russian' },
  { code: 'th', name: 'Thai' },
  { code: 'id', name: 'Indonesian' },
  { code: 'ar', name: 'Arabic' },
  { code: 'hi', name: 'Hindi' },
]

/** Accepts a code ("vi") or a name ("Vietnamese"); voices store either. */
export function langName(code: string): string {
  if (!code) return '—'
  const c = code.trim().toLowerCase()
  const hit = LANGUAGES.find((l) => l.code === c || l.name.toLowerCase() === c)
  if (hit) return hit.name
  return c.length <= 3 ? code.toUpperCase() : code.charAt(0).toUpperCase() + code.slice(1)
}

export function langCode(v: string): string {
  const c = v.trim().toLowerCase()
  return LANGUAGES.find((l) => l.code === c || l.name.toLowerCase() === c)?.code ?? c
}

export const TIERS: Record<number, string> = { 1: 'S', 2: 'M', 3: 'H' }
