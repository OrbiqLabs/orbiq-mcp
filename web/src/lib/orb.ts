// Deterministic mesh-gradient "orb" for a voice: every id gets its own blend of avocado,
// sage, cream, apricot and pit tones, positioned by a small hash-seeded PRNG.

const PALETTE = [
  ['#eef5c4', '#8db04a', '#2f4313'],
  ['#fbe7c6', '#e0a868', '#52731f'],
  ['#f3f0dc', '#b7cf7a', '#8b5d36'],
  ['#dff0e4', '#6fae8c', '#24452f'],
  ['#f6dcc8', '#c98f6b', '#3f5719'],
  ['#e9f0c0', '#c9c25a', '#5e4a1f'],
  ['#e6e9f2', '#9fb3a0', '#3a4f2a'],
  ['#fff1cf', '#d6b04a', '#6a9029'],
  ['#e3f1cf', '#a3c45a', '#7a3f22'],
  ['#efe3d2', '#a8916b', '#2e3a1a'],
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
  const p = () => `${Math.round(15 + r() * 70)}% ${Math.round(15 + r() * 70)}%`
  const angle = Math.round(r() * 360)
  const bg = [
    `radial-gradient(circle at ${p()}, ${light} 0%, transparent 46%)`,
    `radial-gradient(circle at ${p()}, ${deep} 0%, transparent 58%)`,
    `linear-gradient(${angle}deg, ${mid} 0%, ${light} 48%, ${deep} 100%)`,
  ].join(',')
  cache.set(id, bg)
  return bg
}
