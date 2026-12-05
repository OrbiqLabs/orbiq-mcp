// Deterministic botanical mesh-gradient avatar & initials for voices.

const PALETTE = [
  ['#dbeea4', '#6f9b32', '#263a11'],
  ['#f7dfbc', '#d48d4e', '#4f5f1e'],
  ['#d4ecd9', '#4f9975', '#1d4030'],
  ['#d7e5f2', '#5c84aa', '#233b56'],
  ['#f2d8d0', '#c46c59', '#4a261f'],
  ['#e8ecbc', '#9eb144', '#394a17'],
  ['#e4ddf2', '#8274b8', '#332b54'],
  ['#f6e7b8', '#c59d3a', '#4d4117'],
  ['#d6ecea', '#4c9492', '#1d4144'],
  ['#ebd9c8', '#9e7556', '#3a2d1b'],
]

function hash(s: string): number {
  let h = 2166136261
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i)
    h = Math.imul(h, 16777619)
  }
  return h >>> 0
}

function rng(seed: number) {
  let a = seed || 1
  return () => {
    a |= 0
    a = (a + 0x6d2b79f5) | 0
    let t = Math.imul(a ^ (a >>> 15), 1 | a)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

const cache = new Map<string, string>()

export function orbBackground(id: string): string {
  const hit = cache.get(id)
  if (hit) return hit
  const r = rng(hash(id))
  const [light, mid, deep] = PALETTE[Math.floor(r() * PALETTE.length)]
  const p = () => `${Math.round(18 + r() * 64)}% ${Math.round(18 + r() * 64)}%`
  const angle = Math.round(r() * 360)
  const bg = [
    `radial-gradient(circle at ${p()}, ${light} 0%, transparent 48%)`,
    `radial-gradient(circle at ${p()}, ${deep} 0%, transparent 60%)`,
    `linear-gradient(${angle}deg, ${mid} 0%, ${light} 44%, ${deep} 100%)`,
  ].join(',')
  cache.set(id, bg)
  return bg
}

/** 1-2 crisp uppercase initials from a voice display name (Unicode / Vietnamese / CJK safe). */
export function voiceInitials(name?: string): string {
  if (!name) return ''
  const tokens = name
    .normalize('NFC')
    .trim()
    .split(/\s+/)
    .map((tok) => tok.replace(/^[^\p{L}\p{N}]+|[^\p{L}\p{N}]+$/gu, ''))
    .filter((tok) => /[\p{L}\p{N}]/u.test(tok))
  if (!tokens.length) return ''
  const picks = tokens.slice(0, 2).map((tok) => Array.from(tok)[0] ?? '')
  return picks.join('').toLocaleUpperCase()
}
