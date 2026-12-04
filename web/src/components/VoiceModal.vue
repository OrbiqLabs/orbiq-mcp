<script setup lang="ts">
// Add (clone) or edit a voice. New voices come from an uploaded file or a mic recording;
// the clip is normalised in the browser to 44.1 kHz mono 16-bit WAV before upload.
import { computed, onBeforeUnmount, ref } from 'vue'
import Modal from './Modal.vue'
import Icon from './Icon.vue'
import Waveform from './Waveform.vue'
import { api, type Voice } from '../lib/api'
import { prepareReference, MicRecorder, REF_MIN_S, REF_MAX_S, type PreparedClip } from '../lib/audio'
import { LANGUAGES, fmtTime, langCode } from '../lib/format'
import { loadVoices, toast } from '../store'

const props = defineProps<{ voice?: Voice }>()
const emit = defineEmits<{ close: []; saved: [Voice] }>()
const editing = computed(() => !!props.voice)

const source = ref<'upload' | 'record'>('upload')
const clip = ref<PreparedClip | null>(null)
const clipURL = ref('')
const busy = ref(false)
const preparing = ref(false)
const dragOver = ref(false)

const name = ref(props.voice?.name ?? '')
const language = ref(props.voice ? langCode(props.voice.language) : 'en')
const refText = ref(props.voice?.ref_text ?? '')
const description = ref(props.voice?.description ?? '')
const tags = ref((props.voice?.tags ?? []).join(', '))

const SCRIPTS: Record<string, string> = {
  en: 'The morning light spilled across the kitchen table, and for a moment everything felt possible. I poured a cup of coffee, opened the window, and listened to the city slowly waking up.',
  vi: 'Ánh nắng buổi sáng tràn qua khung cửa sổ, và trong một khoảnh khắc mọi thứ dường như đều có thể. Tôi pha một tách cà phê, mở cửa, rồi lắng nghe thành phố từ từ thức giấc.',
  es: 'La luz de la mañana se derramaba sobre la mesa de la cocina, y por un momento todo parecía posible. Me serví un café, abrí la ventana y escuché a la ciudad despertar.',
  zh: '清晨的阳光洒在厨房的餐桌上，那一刻，一切仿佛都有可能。我倒了一杯咖啡，打开窗户，听着城市慢慢醒来。',
  ja: '朝の光が台所のテーブルに差し込み、一瞬、何でもできるような気がした。コーヒーを注ぎ、窓を開けて、街がゆっくりと目覚める音に耳を澄ませた。',
}
const script = computed(() => SCRIPTS[language.value] ?? SCRIPTS.en)

// recording
const rec = ref<MicRecorder | null>(null)
const recSecs = ref(0)
const level = ref(0)
let recTimer = 0
let levelRaf = 0

async function startRec() {
  try {
    const r = new MicRecorder()
    await r.start()
    rec.value = r
    recSecs.value = 0
    const t0 = performance.now()
    recTimer = window.setInterval(() => {
      recSecs.value = (performance.now() - t0) / 1000
      if (recSecs.value >= REF_MAX_S) void stopRec()
    }, 100)
    const loop = () => {
      level.value = r.level()
      levelRaf = requestAnimationFrame(loop)
    }
    loop()
  } catch (e) {
    toast(`Microphone unavailable: ${(e as Error).message}`, 'error')
  }
}
async function stopRec() {
  const r = rec.value
  if (!r) return
  clearInterval(recTimer)
  cancelAnimationFrame(levelRaf)
  rec.value = null
  const blob = await r.stop()
  if (!refText.value.trim()) refText.value = script.value
  await useBlob(blob)
}

async function useBlob(b: Blob) {
  preparing.value = true
  try {
    const c = await prepareReference(b)
    if (c.duration < REF_MIN_S) {
      toast(`That clip is only ${c.duration.toFixed(1)} s of speech; use at least ${REF_MIN_S} s (8–15 s is ideal).`, 'error', 6000)
      return
    }
    if (clipURL.value) URL.revokeObjectURL(clipURL.value)
    clip.value = c
    clipURL.value = URL.createObjectURL(c.wav)
    if (c.trimmed) toast(`Trimmed to the first ${REF_MAX_S} s.`, 'info')
  } catch {
    toast('Could not decode that file. Try WAV, MP3, M4A, OGG or FLAC.', 'error')
  } finally {
    preparing.value = false
  }
}
function onFile(e: Event) {
  const f = (e.target as HTMLInputElement).files?.[0]
  if (f) {
    if (!name.value) name.value = f.name.replace(/\.[^.]+$/, '').replace(/[_-]+/g, ' ').slice(0, 40)
    void useBlob(f)
  }
}
function onDrop(e: DragEvent) {
  dragOver.value = false
  const f = e.dataTransfer?.files?.[0]
  if (f) {
    if (!name.value) name.value = f.name.replace(/\.[^.]+$/, '').replace(/[_-]+/g, ' ').slice(0, 40)
    void useBlob(f)
  }
}
function clearClip() {
  if (clipURL.value) URL.revokeObjectURL(clipURL.value)
  clip.value = null
  clipURL.value = ''
}

// preview of the prepared clip
const audio = ref<HTMLAudioElement>()
const playing = ref(false)
const prog = ref(0)
function togglePreview() {
  const a = audio.value
  if (!a) return
  if (a.paused) void a.play()
  else a.pause()
}

const canSave = computed(
  () => !busy.value && name.value.trim() && refText.value.trim() && (editing.value || clip.value),
)

async function save() {
  if (!canSave.value) return
  busy.value = true
  try {
    const tagList = tags.value.split(',').map((t) => t.trim()).filter(Boolean)
    let v: Voice
    if (props.voice) {
      v = await api.patchVoice(props.voice.voice_id, {
        name: name.value.trim(),
        language: language.value,
        description: description.value.trim(),
        ref_text: refText.value.trim(),
        tags: tagList,
      })
    } else {
      const fd = new FormData()
      fd.append('file', clip.value!.wav, 'reference.wav')
      fd.append('name', name.value.trim())
      fd.append('language', language.value)
      fd.append('ref_text', refText.value.trim())
      fd.append('description', description.value.trim())
      fd.append('tags', tagList.join(','))
      v = await api.createVoice(fd)
    }
    await loadVoices()
    toast(editing.value ? 'Voice updated.' : `“${v.name}” is ready to use.`, 'ok')
    emit('saved', v)
    emit('close')
  } catch (e) {
    toast((e as Error).message, 'error', 7000)
  } finally {
    busy.value = false
  }
}

onBeforeUnmount(() => {
  rec.value?.cancel()
  clearInterval(recTimer)
  cancelAnimationFrame(levelRaf)
  if (clipURL.value) URL.revokeObjectURL(clipURL.value)
})
</script>

<template>
  <Modal :title="editing ? 'Edit voice' : 'Add a voice'" :width="600" @close="emit('close')">
    <div class="form">
      <template v-if="!editing">
        <div class="seg src">
          <button :class="{ on: source === 'upload' }" @click="source = 'upload'"><Icon name="upload" :size="14" /> Upload</button>
          <button :class="{ on: source === 'record' }" @click="source = 'record'"><Icon name="mic" :size="14" /> Record</button>
        </div>

        <div v-if="clip" class="clip">
          <button class="pbtn" @click="togglePreview"><Icon :name="playing ? 'pause' : 'play'" :size="16" /></button>
          <Waveform :peaks="clip.peaks" :progress="prog" :height="34" @seek="(f) => audio && (audio.currentTime = f * clip!.duration)" />
          <span class="tabular muted dur">{{ fmtTime(clip.duration) }}</span>
          <button class="icon-btn sm" title="Remove" @click="clearClip"><Icon name="x" :size="15" /></button>
          <audio
            ref="audio"
            :src="clipURL"
            @play="playing = true"
            @pause="playing = false"
            @ended="playing = false"
            @timeupdate="prog = audio!.currentTime / clip!.duration"
          ></audio>
        </div>

        <label
          v-else-if="source === 'upload'"
          class="drop"
          :class="{ over: dragOver }"
          @dragover.prevent="dragOver = true"
          @dragleave="dragOver = false"
          @drop.prevent="onDrop"
        >
          <input type="file" accept="audio/*,.wav,.mp3,.m4a,.flac,.ogg,.opus,.webm" hidden @change="onFile" />
          <span class="drop-icon"><Icon :name="preparing ? 'refresh' : 'upload'" :size="20" /></span>
          <strong>{{ preparing ? 'Preparing clip…' : 'Drop an audio file or click to browse' }}</strong>
          <span class="muted">{{ REF_MIN_S }}–{{ REF_MAX_S }} s of clean speech, one speaker. 8–15 s is the sweet spot.</span>
        </label>

        <div v-else class="recorder">
          <p class="script serif">“{{ script }}”</p>
          <div class="rec-row">
            <button class="mic" :class="{ live: rec }" :style="{ '--lvl': level }" @click="rec ? stopRec() : startRec()">
              <Icon :name="rec ? 'stop' : 'mic'" :size="22" />
            </button>
            <div class="rec-info">
              <strong>{{ rec ? 'Recording… read the text above' : preparing ? 'Preparing…' : 'Press to record' }}</strong>
              <span class="muted tabular">{{ rec ? `${fmtTime(recSecs)} / 0:${REF_MAX_S}` : 'Quiet room, normal speaking voice.' }}</span>
            </div>
          </div>
        </div>
      </template>

      <div class="grid2">
        <label class="field">
          <span class="label">Name</span>
          <input v-model="name" class="input" maxlength="48" placeholder="e.g. Warm narrator" />
        </label>
        <label class="field">
          <span class="label">Language</span>
          <select v-model="language" class="select">
            <option v-for="l in LANGUAGES" :key="l.code" :value="l.code">{{ l.name }}</option>
          </select>
        </label>
      </div>
      <label class="field">
        <span class="label">Transcript of the clip</span>
        <textarea v-model="refText" class="textarea" rows="3" placeholder="Exactly what is said in the reference audio"></textarea>
        <span class="hint">Word-for-word accuracy matters: the model aligns the voice to this text.</span>
      </label>
      <label class="field">
        <span class="label">Description <span class="muted">(optional)</span></span>
        <input v-model="description" class="input" placeholder="Calm, low, late-night radio" />
      </label>
      <label class="field">
        <span class="label">Tags <span class="muted">(comma separated)</span></span>
        <input v-model="tags" class="input" placeholder="narration, warm, male" />
      </label>
    </div>
    <template #footer>
      <button class="btn" @click="emit('close')">Cancel</button>
      <button class="btn dark" :disabled="!canSave" @click="save">
        {{ busy ? 'Saving…' : editing ? 'Save changes' : 'Add voice' }}
      </button>
    </template>
  </Modal>
</template>

<style scoped>
.form {
  display: grid;
  gap: 16px;
}
.src {
  justify-self: start;
}
.src button {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.drop {
  display: grid;
  justify-items: center;
  gap: 6px;
  padding: 28px 16px;
  border-radius: 16px;
  border: 1.5px dashed var(--line-strong);
  background: var(--surface-sunk);
  text-align: center;
  font-size: 13px;
  cursor: pointer;
  transition:
    border-color 0.15s,
    background-color 0.15s;
}
.drop:hover,
.drop.over {
  border-color: var(--primary);
  background: var(--accent-soft);
}
.drop-icon {
  display: grid;
  place-items: center;
  width: 42px;
  height: 42px;
  border-radius: 50%;
  background: var(--surface-2);
  box-shadow: var(--shadow-sm);
  margin-bottom: 4px;
}
.clip {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 12px;
  border-radius: 14px;
  background: var(--surface-sunk);
  border: 1px solid var(--line);
}
.clip :deep(.wave) {
  flex: 1;
}
.pbtn {
  display: grid;
  place-items: center;
  width: 34px;
  height: 34px;
  border-radius: 50%;
  border: 0;
  background: var(--btn-dark);
  color: var(--btn-dark-ink);
  cursor: pointer;
  flex: none;
}
.dur {
  font-size: 12px;
}
.recorder {
  display: grid;
  gap: 14px;
  padding: 16px;
  border-radius: 16px;
  background: var(--surface-sunk);
  border: 1px solid var(--line);
}
.script {
  margin: 0;
  font-size: 17px;
  line-height: 1.55;
  color: var(--ink);
}
.rec-row {
  display: flex;
  align-items: center;
  gap: 14px;
}
.rec-info {
  display: grid;
  font-size: 13px;
}
.mic {
  --lvl: 0;
  display: grid;
  place-items: center;
  width: 52px;
  height: 52px;
  border-radius: 50%;
  border: 0;
  cursor: pointer;
  background: var(--btn-dark);
  color: var(--btn-dark-ink);
  box-shadow: 0 0 0 calc(var(--lvl) * 14px) rgb(141 176 74 / 0.3);
  transition: box-shadow 0.08s linear;
}
.mic.live {
  background: var(--danger);
  color: #fff;
}
.grid2 {
  display: grid;
  grid-template-columns: 1.4fr 1fr;
  gap: 12px;
}
</style>
