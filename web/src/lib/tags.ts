// Audio-tag syntax shared by Orbiq models: [free-form direction], [sound], <scope>…</scope>, <|speaker:N|>.
// highlight() returns HTML that keeps every source character in place, so it can sit under a
// transparent <textarea> and line up glyph for glyph.

const SOUNDS = new Set([
  'laughs', 'laugh', 'laughing', 'chuckles', 'chuckle', 'giggles', 'giggle', 'snickers', 'sighs', 'sigh',
  'gasps', 'gasp', 'coughs', 'cough', 'clears throat', 'sniffs', 'sniffles', 'sobs', 'cries', 'crying',
  'breathes', 'breath', 'shaky breath', 'deep breath', 'inhales', 'exhales', 'yawns', 'groans', 'groan',
  'screams', 'whistles', 'hums', 'humming', 'gulps', 'scoffs', 'snorts', 'tsk', 'hmm', 'short pause',
  'long pause', 'pause', 'applause', 'claps', 'kisses', 'panting', 'moans', 'grunts',
])

export const SCOPES = ['whisper', 'emphasis', 'soft', 'fast', 'slow'] as const

const RE = /(<\|speaker:\d+\|>)|(\[[^\[\]\n]{1,80}\])|(<\/?[a-z][a-z_-]{0,20}>)/g

const esc = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')

export function tagKind(tag: string): 'dir' | 'sfx' {
  const inner = tag.slice(1, -1).trim().toLowerCase()
  return SOUNDS.has(inner) ? 'sfx' : 'dir'
}

export function highlight(text: string): string {
  let out = ''
  let last = 0
  let depth = 0
  const plain = (s: string) => {
    if (!s) return
    out += depth > 0 ? `<span class="tk-scoped">${esc(s)}</span>` : esc(s)
  }
  for (const m of text.matchAll(RE)) {
    plain(text.slice(last, m.index))
    const t = m[0]
    if (m[1]) out += `<span class="tk-spk">${esc(t)}</span>`
    else if (m[2]) out += `<span class="tk-${tagKind(t)}">${esc(t)}</span>`
    else {
      const closing = t.startsWith('</')
      if (closing) depth = Math.max(0, depth - 1)
      out += `<span class="tk-scope">${esc(t)}</span>`
      if (!closing) depth++
    }
    last = (m.index ?? 0) + t.length
  }
  plain(text.slice(last))
  return out
}

/** Characters that are actually spoken (tags stripped, whitespace collapsed). */
export function spokenLength(text: string): number {
  return text.replace(RE, '').replace(/\s+/g, ' ').trim().length
}

export interface TagGroup {
  label: string
  hint: string
  items: { tag: string; scope?: boolean }[]
}

export const TAG_GROUPS: TagGroup[] = [
  {
    label: 'Delivery',
    hint: 'Free-form, any wording works',
    items: ['[excited]', '[warmly]', '[whispers]', '[sarcastic]', '[nervous]', '[sad]', '[angry]', '[curious]', '[calm]', '[dramatically]', '[playfully]', '[tired]'].map((tag) => ({ tag })),
  },
  {
    label: 'Sounds',
    hint: 'Placed where they happen',
    items: ['[laughs]', '[chuckles]', '[sighs]', '[gasps]', '[clears throat]', '[sniffs]', '[shaky breath]', '[short pause]'].map((tag) => ({ tag })),
  },
  {
    label: 'Scoped',
    hint: 'Wraps the selected words',
    items: SCOPES.map((s) => ({ tag: `<${s}>`, scope: true })),
  },
]
