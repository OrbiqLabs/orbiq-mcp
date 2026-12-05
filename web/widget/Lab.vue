<script setup lang="ts">
// Voice lab: upload or record a reference, listen back, name it and create the voice,
// then audition it on a line and hand it to the chat or the studio.
import { computed, onBeforeUnmount, ref } from 'vue'
import Icon from '../src/components/Icon.vue'
import VoiceOrb from '../src/components/VoiceOrb.vue'
import MiniPlayer from './MiniPlayer.vue'
import { prepareReference, MicRecorder, REF_MIN_S, REF_MAX_S, type PreparedClip } from '../src/lib/audio'
import { LANGUAGES, fmtTime, langName } from '../src/lib/format'
import { readingScript, tryLine } from '../src/lib/samples'
import { call, generationAudio, say, shareContext, synthesize, type Audio, type VoiceCard } from './bridge'

const emit = defineEmits<{ studio: [voiceId: string]; voices: [] }>()

const source = ref<'upload' | 'record'>('upload')
const clip = ref<PreparedClip | null>(null)
const clipData = ref('') // base64 WAV, also used as the preview's data: URL
const preparing = ref(false)
const dragOver = ref(false)
const error = ref('')

const name = ref('')
const language = ref('en')
const refText = ref('')
const description = ref('')
const creating = ref(false)
const created = ref<VoiceCard | null>(null)

const script = computed(() => readingScript(language.value))
const quality = computed(() => {
  const d = clip.value?.duration ?? 0
  if (!d) return null
  if (d < 5) return { tone: 'warn', text: 'Short: 8–15 s gives a closer match.' }
  if (d > 20) return { tone: 'warn', text: 'Long: the first 15–20 s matter most.' }
  return { tone: 'ok', text: 'Good length.' }
})
const canCreate = computed(() => !!clip.value && !!name.value.trim() && !!refText.value.trim() && !creating.value)

// ---------------------------------------------------------------- recording
const rec = ref<MicRecorder | null>(null)
const recSecs = ref(0)
const level = ref(0)
let timer = 0
let raf = 0

async function startRec() {
  error.value = ''
  try {
    const r = new MicRecorder()
    await r.start()
    rec.value = r
    recSecs.value = 0
    const t0 = performance.now()
    timer = window.setInterval(() => {
      recSecs.value = (performance.now() - t0) / 1000
      if (recSecs.value >= REF_MAX_S) void stopRec()
    }, 100)
    const loop = () => {
      level.value = r.level()
      raf = requestAnimationFrame(loop)
    }
    loop()
  } catch (e) {
    error.value = `The microphone is not available here (${(e as Error).message}). Upload a recording instead, or record in the Orbiq playground.`
  }
}
async function stopRec() {
  const r = rec.value
  if (!r) return
  clearInterval(timer)
  cancelAnimationFrame(raf)
  rec.value = null
  const blob = await r.stop()
  if (!refText.value.trim()) refText.value = script.value
  await useBlob(blob)
}

// ---------------------------------------------------------------- clip
function toBase64(b: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const fr = new FileReader()
    fr.onload = () => resolve(String(fr.result).split(',')[1] ?? '')
    fr.onerror = () => reject(fr.error)
    fr.readAsDataURL(b)
  })
}

async function useBlob(b: Blob) {
  preparing.value = true
  error.value = ''
  try {
    const c = await prepareReference(b)
    if (c.duration < REF_MIN_S) {
      error.value = `That clip has only ${c.duration.toFixed(1)} s of speech; use at least ${REF_MIN_S} s (8–15 s is ideal).`
      return
    }
    clip.value = c
    clipData.value = await toBase64(c.wav)
  } catch {
    error.value = 'Could not decode that file. Try WAV, MP3, M4A, OGG or FLAC.'
  } finally {
    preparing.value = false
  }
}
function takeFile(f?: File | null) {
  if (!f) return
  if (!name.value) name.value = f.name.replace(/\.[^.]+$/, '').replace(/[_-]+/g, ' ').slice(0, 40)
  void useBlob(f)
}
function clearClip() {
  clip.value = null
  clipData.value = ''
}

async function create() {
  if (!canCreate.value) return
  creating.value = true
  error.value = ''
  try {
    const r = await call<{ voice: VoiceCard }>('create_voice', {
      name: name.value.trim(),
      language: langName(language.value),
      ref_text: refText.value.trim(),
      description: description.value.trim(),
      audio_base64: clipData.value,
    })
    created.value = r.voice
    tryText.value = tryLine(language.value)
    void shareContext(`The user cloned a new voice in the Orbiq voice lab: "${r.voice.name}" (voice_id ${r.voice.voice_id}, ${langName(language.value)}).`)
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    creating.value = false
  }
}

// ---------------------------------------------------------------- try the new voice
const tryText = ref('')
const trying = ref(false)
const take = ref<Audio | null>(null)
async function tryIt() {
  if (!created.value || trying.value || !tryText.value.trim()) return
  trying.value = true
  error.value = ''
  try {
    const g = await synthesize([{ voice_id: created.value.voice_id, text: tryText.value }])
    const a = await generationAudio(g.history_id)
    take.value = { ...a, peaks: g.peaks?.length ? g.peaks : a.peaks }
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    trying.value = false
  }
}
function useInChat() {
  if (created.value) void say(`I just cloned the voice "${created.value.name}" (voice_id ${created.value.voice_id}). Use it for what we generate next.`)
}
function again() {
  created.value = null
  take.value = null
  clearClip()
  name.value = ''
  refText.value = ''
  description.value = ''
}

onBeforeUnmount(() => {
  rec.value?.cancel()
  clearInterval(timer)
  cancelAnimationFrame(raf)
})
</script>

<template>
  <div class="lab">
    <!-- created -->
    <template v-if="created">
      <div class="done">
        <VoiceOrb :id="created.voice_id" :name="created.name" :size="44" />
        <div>
          <div class="dn">{{ created.name }} <span class="w-chip on"><Icon name="check" :size="11" /> created</span></div>
          <div class="w-muted w-small">{{ langName(created.language) }} · {{ created.reference_seconds.toFixed(1) }} s reference</div>
        </div>
      </div>
      <label class="w-label">Hear it on a new line</label>
      <div class="try">
        <textarea v-model="tryText" class="w-input" rows="2" @keydown.ctrl.enter="tryIt"></textarea>
        <button class="w-btn dark" :disabled="trying || !tryText.trim()" @click="tryIt">
          <span v-if="trying" class="w-spin"></span><Icon v-else name="sparkles" :size="14" /> {{ trying ? 'Generating' : 'Generate' }}
        </button>
      </div>
      <MiniPlayer v-if="take" :src="take.src" :peaks="take.peaks" :duration="take.duration" autoplay />
      <div v-if="error" class="w-err"><Icon name="alert" :size="15" /> {{ error }}</div>
      <div class="acts">
        <button class="w-btn primary" @click="useInChat"><Icon name="check" :size="14" /> Use in chat</button>
        <button class="w-btn" @click="emit('studio', created.voice_id)"><Icon name="speech" :size="14" /> Open in studio</button>
        <span class="w-grow"></span>
        <button class="w-btn ghost" @click="again"><Icon name="plus" :size="14" /> Clone another</button>
      </div>
    </template>

    <!-- create -->
    <template v-else>
      <div class="src">
        <div class="seg">
          <button :class="{ on: source === 'upload' }" @click="source = 'upload'"><Icon name="upload" :size="14" /> Upload</button>
          <button :class="{ on: source === 'record' }" @click="source = 'record'"><Icon name="mic" :size="14" /> Record</button>
        </div>
        <span class="w-muted w-small">5–15 s of one person speaking clearly, no music.</span>
      </div>

      <div v-if="clip" class="clip">
        <MiniPlayer :src="`data:audio/wav;base64,${clipData}`" :peaks="clip.peaks" :duration="clip.duration" :height="34" :size="36" />
        <div class="w-row">
          <span class="q" :class="quality?.tone">{{ fmtTime(clip.duration) }} · {{ quality?.text }}</span>
          <span v-if="clip.trimmed" class="w-muted w-small">Trimmed to {{ REF_MAX_S }} s.</span>
          <span class="w-grow"></span>
          <button class="w-btn ghost sm" @click="clearClip"><Icon name="undo" :size="13" /> Replace</button>
        </div>
      </div>

      <label
        v-else-if="source === 'upload'"
        class="drop"
        :class="{ over: dragOver }"
        @dragover.prevent="dragOver = true"
        @dragleave="dragOver = false"
        @drop.prevent="((dragOver = false), takeFile($event.dataTransfer?.files?.[0]))"
      >
        <input type="file" accept="audio/*,.wav,.mp3,.m4a,.ogg,.flac" hidden @change="takeFile(($event.target as HTMLInputElement).files?.[0])" />
        <span v-if="preparing" class="w-spin"></span>
        <Icon v-else name="upload" :size="20" />
        <strong>{{ preparing ? 'Preparing…' : 'Drop a recording or choose a file' }}</strong>
        <span class="w-muted w-small">WAV, MP3, M4A, OGG or FLAC · converted to 44.1 kHz mono in your browser</span>
      </label>

      <div v-else class="record">
        <div class="w-row">
          <span class="w-label">Read this aloud</span>
          <span class="w-grow"></span>
          <select v-model="language" class="w-input lang-sel">
            <option v-for="l in LANGUAGES" :key="l.code" :value="l.code">{{ l.name }}</option>
          </select>
        </div>
        <p class="script">“{{ script }}”</p>
        <div class="w-row">
          <button v-if="!rec" class="w-btn dark" :disabled="preparing" @click="startRec"><span class="rec-dot"></span> Start recording</button>
          <button v-else class="w-btn dark" @click="stopRec"><Icon name="stop" :size="13" /> Stop · {{ fmtTime(recSecs) }}</button>
          <div v-if="rec" class="meter"><span :style="{ width: Math.round(level * 100) + '%' }"></span></div>
          <span v-if="preparing" class="w-spin"></span>
        </div>
      </div>

      <div class="fields">
        <label>
          <span class="w-label">Name</span>
          <input v-model="name" class="w-input" placeholder="e.g. Linh — warm narrator" maxlength="60" />
        </label>
        <label>
          <span class="w-label">Language</span>
          <select v-model="language" class="w-input">
            <option v-for="l in LANGUAGES" :key="l.code" :value="l.code">{{ l.name }}</option>
          </select>
        </label>
        <label class="full">
          <span class="w-label">Transcript <span class="w-muted">· exactly what is said in the clip</span></span>
          <textarea v-model="refText" class="w-input" rows="2" placeholder="Type the words spoken in the recording"></textarea>
        </label>
        <label class="full">
          <span class="w-label">Description <span class="w-muted">· optional</span></span>
          <input v-model="description" class="w-input" placeholder="Calm, low, late-night radio" />
        </label>
      </div>

      <div v-if="error" class="w-err"><Icon name="alert" :size="15" /> {{ error }}</div>
      <div class="acts">
        <button class="w-btn ghost" @click="emit('voices')"><Icon name="voices" :size="14" /> Browse voices</button>
        <span class="w-grow"></span>
        <button class="w-btn dark create" :disabled="!canCreate" @click="create">
          <span v-if="creating" class="w-spin"></span><Icon v-else name="sparkles" :size="14" /> {{ creating ? 'Creating…' : 'Create voice' }}
        </button>
      </div>
    </template>
  </div>
</template>

<style scoped>
.lab {
  display: grid;
  gap: 12px;
}
.src {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.seg {
  display: inline-flex;
  padding: 3px;
  border-radius: 999px;
  background: var(--surface-sunk);
}
.seg button {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 28px;
  padding: 0 12px;
  border: 0;
  border-radius: 999px;
  background: none;
  color: var(--ink-2);
  font: inherit;
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
}
.seg button.on {
  background: var(--surface-2);
  color: var(--ink);
  box-shadow: var(--orbiq-shadow-sm);
}
.drop {
  display: grid;
  justify-items: center;
  gap: 6px;
  padding: 22px 16px;
  border-radius: 16px;
  border: 1.5px dashed var(--line-strong);
  background: var(--surface-2);
  text-align: center;
  cursor: pointer;
  color: var(--ink-2);
  transition:
    border-color 0.15s,
    background-color 0.15s;
}
.drop:hover,
.drop.over {
  border-color: var(--primary);
  background: var(--accent-soft);
}
.drop strong {
  font-size: 13.5px;
  color: var(--ink);
}
.record {
  display: grid;
  gap: 10px;
  padding: 12px 14px;
  border-radius: 16px;
  background: var(--surface-2);
  border: 1px solid var(--line);
}
.lang-sel {
  width: auto;
  height: 28px;
  font-size: 12px;
}
.script {
  margin: 0;
  font-size: 14.5px;
  line-height: 1.6;
  color: var(--ink);
}
.rec-dot {
  width: 9px;
  height: 9px;
  border-radius: 50%;
  background: #e0533d;
}
.meter {
  flex: 1;
  height: 6px;
  border-radius: 99px;
  background: var(--surface-sunk);
  overflow: hidden;
}
.meter span {
  display: block;
  height: 100%;
  background: linear-gradient(90deg, var(--av-400), var(--av-600));
  transition: width 0.08s;
}
.clip {
  display: grid;
  gap: 8px;
  padding: 12px 14px;
  border-radius: 16px;
  background: var(--surface-2);
  border: 1px solid var(--line);
}
.q {
  font-size: 12px;
  font-weight: 500;
}
.q.ok {
  color: var(--primary);
}
.q.warn {
  color: var(--warn);
}
.fields {
  display: grid;
  grid-template-columns: 1fr 160px;
  gap: 10px;
}
.fields label {
  display: grid;
  gap: 5px;
}
.fields .full {
  grid-column: 1 / -1;
}
.acts {
  display: flex;
  gap: 6px;
  align-items: center;
  flex-wrap: wrap;
}
.create {
  height: 34px;
  padding: 0 16px;
}
.done {
  display: flex;
  align-items: center;
  gap: 12px;
}
.dn {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
  font-weight: 600;
}
.try {
  display: flex;
  gap: 8px;
  align-items: flex-end;
}
.try textarea {
  flex: 1;
}
@media (max-width: 520px) {
  .fields {
    grid-template-columns: 1fr;
  }
}
</style>
