<script setup lang="ts">
// Standalone Voice clone panel (ui://orbiq/clone.html) for open_voice_lab:
// Upload or record 5–15 s speech, enter name/language/transcript, create, and audition.
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import BrandMark from '../src/components/BrandMark.vue'
import Icon from '../src/components/Icon.vue'
import VoiceOrb from '../src/components/VoiceOrb.vue'
import MiniPlayer from './MiniPlayer.vue'
import { prepareReference, MicRecorder, REF_MIN_S, REF_MAX_S, type PreparedClip } from '../src/lib/audio'
import { LANGUAGES, fmtTime, langName } from '../src/lib/format'
import { readingScript, tryLine } from '../src/lib/samples'
import { call, connectError, generationAudio, hostCaps, say, shareContext, synthesize, textOf, toolResult, type Audio, type VoiceCard } from './bridge'

const source = ref<'upload' | 'record'>('upload')
const clip = ref<PreparedClip | null>(null)
const clipData = ref('')
const preparing = ref(false)
const dragOver = ref(false)
const error = ref('')

const name = ref('')
const language = ref('en')
const refText = ref('')
const creating = ref(false)
const created = ref<VoiceCard | null>(null)

const script = computed(() => readingScript(language.value))
const quality = computed(() => {
  const d = clip.value?.duration ?? 0
  if (!d) return null
  if (d < 5) return { tone: 'warn', text: 'Short (8–15 s ideal)' }
  if (d > 20) return { tone: 'warn', text: 'Long (15–20 s used)' }
  return { tone: 'ok', text: 'Good length' }
})
const canCreate = computed(() => !!clip.value && !!name.value.trim() && !!refText.value.trim() && !creating.value)

watch(
  toolResult,
  (r) => {
    if (r?.isError) {
      error.value = textOf(r).replace(/^Error:\s*/, '') || 'Failed to open voice clone.'
    }
  },
  { immediate: true },
)

watch(connectError, (e) => {
  if (e && !error.value) error.value = e
})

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
    error.value = `Microphone unavailable (${(e as Error).message}). Upload an audio file instead.`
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
      error.value = `Clip has only ${c.duration.toFixed(1)} s of speech; use at least ${REF_MIN_S} s.`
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

async function createVoice() {
  if (!canCreate.value) return
  creating.value = true
  error.value = ''
  try {
    const r = await call<{ voice: VoiceCard }>('create_voice', {
      name: name.value.trim(),
      language: langName(language.value),
      ref_text: refText.value.trim(),
      description: '',
      audio_base64: clipData.value,
    })
    created.value = r.voice
    tryText.value = tryLine(language.value)
    void shareContext(
      `The user cloned a new voice in Orbiq: "${r.voice.name}" (voice_id ${r.voice.voice_id}, ${langName(language.value)}).`,
    )
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    creating.value = false
  }
}

// ---------------------------------------------------------------- quick audition
const tryText = ref('')
const trying = ref(false)
const take = ref<Audio | null>(null)

async function audition() {
  if (!created.value || trying.value || !tryText.value.trim()) return
  trying.value = true
  error.value = ''
  try {
    const g = await synthesize([{ voice_id: created.value.voice_id, text: tryText.value.trim() }])
    const a = await generationAudio(g.history_id)
    take.value = { ...a, peaks: g.peaks?.length ? g.peaks : a.peaks }
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    trying.value = false
  }
}

function useInChat() {
  if (created.value) {
    void say(`I just cloned "${created.value.name}" (voice_id ${created.value.voice_id}). Use it for what we generate next.`)
  }
}

function reset() {
  created.value = null
  take.value = null
  clearClip()
  name.value = ''
  refText.value = ''
  error.value = ''
}

onBeforeUnmount(() => {
  rec.value?.cancel()
  clearInterval(timer)
  cancelAnimationFrame(raf)
})
</script>

<template>
  <div class="w-wrap">
    <div class="w-card clone">
      <header class="w-head">
        <BrandMark :size="16" />
        <span class="w-head-title">Voice clone</span>
        <span class="w-head-meta">5–15 s clean speech</span>
      </header>

      <!-- created state -->
      <template v-if="created">
        <div class="done">
          <VoiceOrb :id="created.voice_id" :name="created.name" :size="38" />
          <div class="done-info">
            <div class="dn">
              <span>{{ created.name }}</span>
              <span class="created-pill"><Icon name="check" :size="10" /> Created</span>
            </div>
            <div class="w-muted w-small tabular">{{ langName(created.language) }} · {{ created.reference_seconds.toFixed(1) }} s reference</div>
          </div>
        </div>

        <div class="try-row">
          <input
            v-model="tryText"
            class="w-input"
            placeholder="Quick audition line…"
            aria-label="Audition line"
            @keydown.enter.prevent="audition"
          />
          <button type="button" class="w-btn dark" :disabled="trying || !tryText.trim()" @click="audition">
            <span v-if="trying" class="w-spin"></span>
            <Icon v-else name="play" :size="12" />
            {{ trying ? 'Testing…' : 'Test' }}
          </button>
        </div>

        <MiniPlayer v-if="take" :src="take.src" :peaks="take.peaks" :duration="take.duration" :height="24" :size="28" autoplay />
        <div v-if="error" class="w-err"><Icon name="alert" :size="14" /> {{ error }}</div>

        <div class="acts">
          <button v-if="hostCaps.message" type="button" class="w-btn primary" @click="useInChat">
            <Icon name="check" :size="13" /> Use in chat
          </button>
          <span class="w-grow"></span>
          <button type="button" class="w-btn ghost sm" @click="reset"><Icon name="plus" :size="13" /> Clone another</button>
        </div>
      </template>

      <!-- create form -->
      <template v-else>
        <div class="seg" role="tablist">
          <button type="button" role="tab" :aria-selected="source === 'upload'" :class="{ on: source === 'upload' }" @click="source = 'upload'">
            <Icon name="upload" :size="13" /> Upload
          </button>
          <button type="button" role="tab" :aria-selected="source === 'record'" :class="{ on: source === 'record' }" @click="source = 'record'">
            <Icon name="mic" :size="13" /> Record
          </button>
        </div>

        <div v-if="clip" class="clip">
          <MiniPlayer :src="`data:audio/wav;base64,${clipData}`" :peaks="clip.peaks" :duration="clip.duration" :height="26" :size="30" />
          <div class="w-row clip-meta">
            <span class="q tabular" :class="quality?.tone">{{ fmtTime(clip.duration) }} · {{ quality?.text }}</span>
            <span v-if="clip.trimmed" class="w-muted w-small">Trimmed to {{ REF_MAX_S }} s</span>
            <span class="w-grow"></span>
            <button type="button" class="w-btn ghost icon sm" title="Clear clip" aria-label="Clear clip" @click="clearClip">
              <Icon name="x" :size="13" />
            </button>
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
          <Icon v-else name="upload" :size="18" />
          <strong>{{ preparing ? 'Preparing clip…' : 'Drop audio or click to upload' }}</strong>
          <span class="w-muted drop-sub">WAV, MP3, M4A, OGG, FLAC — auto-trimmed &amp; normalized</span>
        </label>

        <div v-else class="record">
          <div class="w-row">
            <span class="w-label">Read aloud</span>
            <span class="w-grow"></span>
            <button v-if="!rec" type="button" class="w-btn dark sm" :disabled="preparing" @click="startRec">
              <span class="rec-dot"></span> Record
            </button>
            <button v-else type="button" class="w-btn dark sm" @click="stopRec">
              <Icon name="stop" :size="12" /> Stop · {{ fmtTime(recSecs) }}
            </button>
          </div>
          <p class="script">“{{ script }}”</p>
          <div v-if="rec || preparing" class="w-row">
            <div v-if="rec" class="meter"><span :style="{ width: Math.round(level * 100) + '%' }"></span></div>
            <span v-if="preparing" class="w-spin"></span>
          </div>
        </div>

        <div class="fields">
          <label>
            <span class="w-label">Name</span>
            <input v-model="name" class="w-input" placeholder="e.g. Linh" maxlength="60" />
          </label>
          <label>
            <span class="w-label">Language</span>
            <select v-model="language" class="w-input">
              <option v-for="l in LANGUAGES" :key="l.code" :value="l.code">{{ l.name }}</option>
            </select>
          </label>
          <label class="full">
            <span class="w-label">Transcript</span>
            <textarea v-model="refText" class="w-input" rows="2" placeholder="Exact words spoken in the clip"></textarea>
          </label>
        </div>

        <div v-if="error" class="w-err"><Icon name="alert" :size="14" /> {{ error }}</div>

        <div class="acts">
          <span class="w-grow"></span>
          <button type="button" class="w-btn dark create" :disabled="!canCreate" @click="createVoice">
            <span v-if="creating" class="w-spin"></span>
            <Icon v-else name="sparkles" :size="13" />
            {{ creating ? 'Creating…' : 'Create voice' }}
          </button>
        </div>
      </template>
    </div>
  </div>
</template>

<style scoped>
.clone {
  gap: 10px;
}
.seg {
  justify-self: start;
  display: inline-flex;
  padding: 2px;
  border-radius: 999px;
  background: var(--surface-sunk);
  border: 1px solid var(--line);
}
.seg button {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 26px;
  padding: 0 11px;
  border: 0;
  border-radius: 999px;
  background: none;
  color: var(--ink-2);
  font: inherit;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
}
.seg button.on {
  background: var(--surface-solid);
  color: var(--ink);
  box-shadow: var(--orbiq-shadow-sm);
}
.drop {
  display: grid;
  justify-items: center;
  gap: 4px;
  padding: 14px 12px;
  border-radius: 12px;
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
  font-size: 12.5px;
  color: var(--ink);
}
.drop-sub {
  font-size: 11px;
}
.record {
  display: grid;
  gap: 7px;
  padding: 10px 12px;
  border-radius: 12px;
  background: var(--surface-2);
  border: 1px solid var(--line);
}
.script {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.5;
  color: var(--ink-2);
}
.rec-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #e0533d;
}
.meter {
  flex: 1;
  height: 5px;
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
  gap: 6px;
  padding: 9px 11px;
  border-radius: 12px;
  background: var(--surface-2);
  border: 1px solid var(--line);
}
.clip-meta {
  min-height: 22px;
}
.q {
  font-size: 11.5px;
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
  grid-template-columns: 1fr 140px;
  gap: 8px;
}
.fields label {
  display: grid;
  gap: 4px;
}
.fields .full {
  grid-column: 1 / -1;
}
.fields textarea {
  padding: 7px 10px;
  line-height: 1.45;
  resize: none;
}
.acts {
  display: flex;
  gap: 8px;
  align-items: center;
}
.create {
  height: 30px;
  padding: 0 14px;
}
.done {
  display: flex;
  align-items: center;
  gap: 10px;
}
.done-info {
  min-width: 0;
}
.dn {
  display: flex;
  align-items: center;
  gap: 7px;
  font-size: 14px;
  font-weight: 600;
}
.created-pill {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 10.5px;
  font-weight: 600;
  color: var(--primary);
  background: var(--accent-soft);
  border-radius: 999px;
  padding: 1px 7px;
}
.try-row {
  display: flex;
  gap: 7px;
  align-items: center;
}
.try-row .w-input {
  flex: 1;
}
@media (max-width: 480px) {
  .fields {
    grid-template-columns: 1fr;
  }
}
</style>
