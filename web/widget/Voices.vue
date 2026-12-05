<script setup lang="ts">
// Voice browser: search and filter the library, listen to each reference, try a line in
// any voice, then use it in the chat or take it to the studio.
import { computed, onActivated, onMounted, reactive, ref, shallowRef } from 'vue'
import VoiceOrb from '../src/components/VoiceOrb.vue'
import Icon from '../src/components/Icon.vue'
import MiniPlayer from './MiniPlayer.vue'
import { langName } from '../src/lib/format'
import { highlight } from '../src/lib/tags'
import { tryLine } from '../src/lib/samples'
import { call, say, shareContext, synthesize, generationAudio, voiceSample, type Audio, type VoiceCard } from './bridge'

const props = defineProps<{ initial?: { voices?: VoiceCard[]; search?: string; focus?: string } | null }>()
const emit = defineEmits<{ studio: [voiceId: string]; lab: [] }>()

const all = shallowRef<VoiceCard[]>(props.initial?.voices ?? [])
const loading = ref(!props.initial?.voices)
const error = ref('')
const q = ref(props.initial?.search ?? '')
const lang = ref('')
const open = ref<string | null>(props.initial?.focus ?? null)
const playingId = ref('')
const used = ref('')

interface Trial {
  text: string
  busy: boolean
  error: string
  take: (Audio & { speed: number }) | null
}
const trials = reactive<Record<string, Trial>>({})
function trial(v: VoiceCard): Trial {
  return (trials[v.voice_id] ??= { text: tryLine(v.language), busy: false, error: '', take: null })
}

const langs = computed(() => {
  const m = new Map<string, number>()
  all.value.forEach((v) => m.set(langName(v.language), (m.get(langName(v.language)) ?? 0) + 1))
  return [...m].sort((a, b) => b[1] - a[1]).map(([l]) => l)
})
const list = computed(() => {
  const s = q.value.trim().toLowerCase()
  return all.value.filter(
    (v) =>
      (!lang.value || langName(v.language) === lang.value) &&
      (!s || [v.name, v.language, langName(v.language), v.description, ...(v.tags ?? [])].join(' ').toLowerCase().includes(s)),
  )
})

async function loadAll() {
  try {
    all.value = (await call<{ voices: VoiceCard[] }>('search_voices')).voices
  } catch (e) {
    if (!all.value.length) error.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

async function tryIt(v: VoiceCard) {
  const t = trial(v)
  if (!t.text.trim() || t.busy) return
  t.busy = true
  t.error = ''
  try {
    const g = await synthesize([{ voice_id: v.voice_id, text: t.text }])
    const a = await generationAudio(g.history_id)
    t.take = { ...a, peaks: g.peaks?.length ? g.peaks : a.peaks, speed: g.wall_ms ? g.duration_s / (g.wall_ms / 1000) : 0 }
  } catch (e) {
    t.error = (e as Error).message
  } finally {
    t.busy = false
  }
}

async function use(v: VoiceCard) {
  used.value = v.voice_id
  await shareContext(`The user picked the voice "${v.name}" (voice_id ${v.voice_id}, ${langName(v.language)}) in the Orbiq voice browser.`)
  await say(`Use the voice "${v.name}" (voice_id ${v.voice_id}) for what we generate next.`)
}

let activatedOnce = false
onMounted(() => {
  // The tool result may be filtered by the model's search; load the whole library for browsing.
  void loadAll()
})
onActivated(() => {
  if (!activatedOnce) {
    activatedOnce = true
    return
  }
  void loadAll()
})
</script>

<template>
  <div class="voices">
    <div class="bar">
      <div class="search">
        <Icon name="search" :size="15" />
        <input v-model="q" placeholder="Search by name, accent, mood…" />
        <button v-if="q" class="x" aria-label="Clear" @click="q = ''"><Icon name="x" :size="13" /></button>
      </div>
      <button class="w-btn" @click="emit('lab')"><Icon name="plus" :size="14" /> Clone a voice</button>
    </div>
    <div v-if="langs.length > 1" class="chips">
      <button class="w-chip" :class="{ on: !lang }" @click="lang = ''">All · {{ all.length }}</button>
      <button v-for="l in langs" :key="l" class="w-chip" :class="{ on: lang === l }" @click="lang = lang === l ? '' : l">{{ l }}</button>
    </div>

    <div v-if="error" class="w-err"><Icon name="alert" :size="15" /> {{ error }}</div>
    <div v-else-if="loading && !all.length" class="sk">
      <div v-for="i in 3" :key="i" class="sk-row"></div>
    </div>

    <ul class="list">
      <li v-for="v in list" :key="v.voice_id" class="row" :class="{ open: open === v.voice_id, playing: playingId === v.voice_id }">
        <div class="main" @click="open = open === v.voice_id ? null : v.voice_id">
          <VoiceOrb :id="v.voice_id" :name="v.name" :size="38" :playing="playingId === v.voice_id" />
          <div class="info">
            <div class="nm">
              {{ v.name }}
              <span class="lang">{{ langName(v.language) }}</span>
              <span v-if="used === v.voice_id" class="w-chip on sm-chip"><Icon name="check" :size="11" /> in use</span>
            </div>
            <div class="desc">{{ v.description || (v.preset ? 'Sample voice' : 'Cloned voice') }}</div>
          </div>
          <div class="ref" @click.stop>
            <MiniPlayer :peaks="v.peaks ?? []" :duration="v.reference_seconds" :load="() => voiceSample(v.voice_id)" :height="24" :size="30" @playing="(p) => (playingId = p ? v.voice_id : playingId === v.voice_id ? '' : playingId)" />
          </div>
          <Icon name="chevron" :size="14" class="chev" />
        </div>

        <div v-if="open === v.voice_id" class="detail">
          <div v-if="v.tags?.length" class="tags">
            <span v-for="t in v.tags" :key="t" class="w-chip">{{ t }}</span>
          </div>
          <p v-if="v.ref_text" class="reftext">“{{ v.ref_text.normalize('NFC') }}”</p>
          <label class="w-label">Try a line</label>
          <div class="try">
            <textarea v-model="trial(v).text" class="w-input" rows="2" @keydown.ctrl.enter="tryIt(v)" @keydown.meta.enter="tryIt(v)"></textarea>
            <button class="w-btn dark" :disabled="trial(v).busy || !trial(v).text.trim()" @click="tryIt(v)">
              <span v-if="trial(v).busy" class="w-spin"></span><Icon v-else name="sparkles" :size="14" />
              {{ trial(v).busy ? 'Generating' : 'Generate' }}
            </button>
          </div>
          <div v-if="trial(v).error" class="w-err"><Icon name="alert" :size="14" /> {{ trial(v).error }}</div>
          <div v-if="trial(v).take" class="take">
            <MiniPlayer :src="trial(v).take!.src" :peaks="trial(v).take!.peaks" :duration="trial(v).take!.duration" autoplay />
            <span class="w-muted w-small" v-html="highlight(trial(v).text)"></span>
          </div>
          <div class="acts">
            <button class="w-btn primary" @click="use(v)"><Icon name="check" :size="14" /> Use in chat</button>
            <button class="w-btn" @click="emit('studio', v.voice_id)"><Icon name="speech" :size="14" /> Open in studio</button>
            <span class="w-grow"></span>
            <span class="w-muted w-small tabular">{{ v.reference_seconds.toFixed(1) }} s reference</span>
          </div>
        </div>
      </li>
    </ul>
    <p v-if="!loading && !list.length && !error" class="w-muted w-small empty">
      No voices match. <button class="link" @click="emit('lab')">Clone one</button>
    </p>
  </div>
</template>

<style scoped>
.voices {
  display: grid;
  gap: 10px;
}
.bar {
  display: flex;
  gap: 8px;
  align-items: center;
}
.search {
  flex: 1;
  display: flex;
  align-items: center;
  gap: 8px;
  height: 34px;
  padding: 0 12px;
  border-radius: 999px;
  border: 1px solid var(--line-strong);
  background: var(--surface-2);
  color: var(--ink-3);
}
.search:focus-within {
  border-color: var(--primary);
  box-shadow: 0 0 0 3px var(--accent-soft);
}
.search input {
  flex: 1;
  min-width: 0;
  border: 0;
  outline: 0;
  background: none;
  font: inherit;
  font-size: 13px;
  color: var(--ink);
}
.x {
  display: grid;
  place-items: center;
  border: 0;
  background: none;
  color: var(--ink-3);
  cursor: pointer;
}
.chips {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}
.list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: 6px;
}
.row {
  border-radius: 14px;
  border: 1px solid var(--line);
  background: var(--surface-2);
  transition:
    border-color 0.15s,
    box-shadow 0.15s;
}
.row:hover,
.row.open {
  border-color: var(--line-strong);
}
.row.open {
  box-shadow: var(--orbiq-shadow-sm);
}
.main {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 9px 12px;
  cursor: pointer;
}
.info {
  flex: 1 1 40%;
  min-width: 0;
}
.nm {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13.5px;
  font-weight: 600;
}
.lang {
  font-size: 11.5px;
  font-weight: 500;
  color: var(--ink-3);
}
.sm-chip {
  height: 19px;
  font-size: 10.5px;
}
.desc {
  font-size: 12px;
  color: var(--ink-3);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.ref {
  flex: 0 1 38%;
  min-width: 120px;
}
.chev {
  color: var(--ink-3);
  transition: transform 0.15s;
}
.open .chev {
  transform: rotate(180deg);
}
.detail {
  display: grid;
  gap: 8px;
  padding: 2px 12px 12px 62px;
}
.tags {
  display: flex;
  gap: 5px;
  flex-wrap: wrap;
}
.reftext {
  margin: 0;
  font-size: 13px;
  font-style: italic;
  line-height: 1.55;
  color: var(--ink-2);
}
.try {
  display: flex;
  gap: 8px;
  align-items: flex-end;
}
.try textarea {
  flex: 1;
}
.take {
  display: grid;
  gap: 4px;
  padding: 10px;
  border-radius: 12px;
  background: var(--surface-sunk);
}
.acts {
  display: flex;
  gap: 6px;
  align-items: center;
  flex-wrap: wrap;
  padding-top: 2px;
}
.sk {
  display: grid;
  gap: 6px;
}
.sk-row {
  height: 56px;
  border-radius: 14px;
  background: var(--surface-sunk);
  animation: pulse 1.2s ease-in-out infinite;
}
@keyframes pulse {
  50% {
    opacity: 0.5;
  }
}
.empty {
  margin: 4px 2px;
}
.link {
  border: 0;
  background: none;
  padding: 0;
  font: inherit;
  color: var(--primary);
  cursor: pointer;
}
@media (max-width: 520px) {
  .ref {
    display: none;
  }
  .detail {
    padding-left: 12px;
  }
}
</style>
