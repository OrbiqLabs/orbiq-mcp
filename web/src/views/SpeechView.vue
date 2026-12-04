<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import Icon from '../components/Icon.vue'
import SpeakerBlock from '../components/SpeakerBlock.vue'
import TagMenu from '../components/TagMenu.vue'
import Slider from '../components/Slider.vue'
import HistoryList from '../components/HistoryList.vue'
import { store, generate, cancelGenerate, newBlock, voiceById, currentModel, modelName } from '../store'
import { DEFAULT_PARAMS } from '../lib/api'
import { TIERS } from '../lib/format'

const tab = ref<'settings' | 'history'>('settings')
const MAX = 10000

const chars = computed(() => store.blocks.reduce((n, b) => n + b.text.length, 0))
const empty = computed(() => store.blocks.every((b) => !b.text.trim()))
const engineState = computed(() => store.status?.engine.state)
const ready = computed(() => engineState.value === 'ready' || engineState.value === 'external')
const r = computed(() => store.status?.readiness)
const setupNeeded = computed(() => r.value && !r.value.external && (!r.value.engine_ok || !r.value.model_ok))
const tier = computed(() => TIERS[store.status?.engine.health?.active_tier ?? 0])
const model = computed(() => currentModel())
/** Capability check against the loaded model; permissive until status arrives. */
function has(feature: string) {
  const f = model.value?.features
  return !f || f.includes(feature)
}
const job = computed(() => store.job)
const jobPct = computed(() => (job.value && job.value.total ? (job.value.done / job.value.total) * 100 : 4))
const genLabel = computed(() => {
  const j = job.value
  if (!j) return 'Generate speech'
  if (j.state === 'queued') return j.position && j.position > 1 ? `Queued · #${j.position}` : 'Starting…'
  if (j.total > 1) return `Generating ${j.done}/${j.total}`
  return 'Generating…'
})

function addSpeaker() {
  const used = store.blocks.map((b) => b.voice_id)
  const last = used[used.length - 1]
  const other = store.voices.find((v) => !used.includes(v.voice_id)) ?? store.voices.find((v) => v.voice_id !== last)
  store.blocks.push(newBlock(other?.voice_id ?? last ?? ''))
  void nextTick(() => {
    const tas = document.querySelectorAll<HTMLTextAreaElement>('.blocks textarea')
    tas[tas.length - 1]?.focus()
  })
}
function removeBlock(i: number) {
  store.blocks.splice(i, 1)
}
function move(i: number, d: number) {
  const [b] = store.blocks.splice(i, 1)
  store.blocks.splice(i + d, 0, b)
}
function resetParams() {
  const seed = store.params.seed
  Object.assign(store.params, DEFAULT_PARAMS, { seed })
}

function byLang(lang: string, fallback = 0) {
  return store.voices.find((v) => v.language.toLowerCase().startsWith(lang))?.voice_id ?? store.voices[fallback]?.voice_id ?? ''
}
const examples = [
  {
    label: 'Narrate a story',
    icon: 'sparkles',
    build: () => [
      newBlock(byLang('en'), '[softly, like a bedtime story] Long ago, in a valley where the rivers ran backwards, there lived a clockmaker who never slept. [short pause] Every night, he wound the stars.'),
    ],
  },
  {
    label: 'Two-person podcast',
    icon: 'voices',
    build: () => [
      newBlock(byLang('en'), "[excited] Okay, so I finally ran a text-to-speech model on my own laptop. Fully local!"),
      newBlock(byLang('es', 1), "[skeptical] Local? Like, no cloud at all? [laughs] I don't believe you."),
      newBlock(byLang('en'), '[proudly] Zero cloud. <emphasis>Zero.</emphasis> It even does sighs. [sighs] See?'),
    ],
  },
  {
    label: 'Vietnamese ad read',
    icon: 'speech',
    build: () => [
      newBlock(byLang('vi'), '[hào hứng] Chào mừng bạn đến với Orbiq! [ngắn gọn, tự tin] Giọng nói tự nhiên, chạy ngay trên máy của bạn — không cần mạng, không giới hạn.'),
    ],
  },
  {
    label: 'Whisper a secret',
    icon: 'mic',
    build: () => [newBlock(byLang('en'), "[nervously] Can you keep a secret? <whisper>I think the house is listening to us.</whisper> [gasps] Did you hear that?")],
  },
]
function useExample(i: number) {
  store.blocks.splice(0, store.blocks.length, ...examples[i].build())
}
</script>

<template>
  <div class="speech">
    <section class="editor matte card">
      <header class="ehead">
        <div>
          <h1 class="page-title">Text to Speech</h1>
          <p class="muted sub">
            Runs on your GPU<template v-if="has('audio_tags')">. Use tags like <span class="tk-dir">[excited]</span> or <span class="tk-scope">&lt;whisper&gt;</span> to direct the delivery</template>.
          </p>
        </div>
      </header>

      <RouterLink v-if="setupNeeded" to="/engine" class="banner">
        <Icon name="download" :size="18" />
        <div>
          <strong>Finish setting up Orbiq</strong>
          <span>Download the engine and {{ modelName() }} to start generating.</span>
        </div>
        <Icon name="chevronRight" :size="16" class="go" />
      </RouterLink>
      <div v-else-if="engineState === 'starting'" class="banner soft">
        <span class="dot starting"></span>
        <div>
          <strong>Loading {{ modelName() }} into VRAM…</strong>
          <span>You can write while it warms up; the first load takes a minute or two.</span>
        </div>
      </div>
      <RouterLink v-else-if="engineState === 'error' || engineState === 'stopped'" to="/engine" class="banner warn">
        <Icon name="alert" :size="18" />
        <div>
          <strong>Engine is {{ engineState === 'error' ? 'not running' : 'stopped' }}</strong>
          <span>{{ store.status?.engine.error || 'Start it from the Engine page.' }}</span>
        </div>
        <Icon name="chevronRight" :size="16" class="go" />
      </RouterLink>

      <div class="blocks scroll">
        <SpeakerBlock
          v-for="(b, i) in store.blocks"
          :key="b.key"
          :block="b"
          :index="i"
          :count="store.blocks.length"
          :placeholder="i > 0 ? 'What does this speaker say?' : undefined"
          @remove="removeBlock(i)"
          @move-up="move(i, -1)"
          @move-down="move(i, 1)"
          @submit="generate"
        />
        <div v-if="empty" class="examples">
          <span class="eyebrow">Get started with</span>
          <div class="ex-row">
            <button v-for="(e, i) in examples" :key="e.label" class="btn sm" @click="useExample(i)">
              <Icon :name="e.icon" :size="15" />{{ e.label }}
            </button>
          </div>
        </div>
      </div>

      <footer class="efoot">
        <TagMenu v-if="has('audio_tags')" />
        <button v-if="has('dialogue')" class="btn sm" title="Add another speaker (dialogue)" @click="addSpeaker"><Icon name="plus" :size="15" /> Add speaker</button>
        <span class="grow"></span>
        <span class="count tabular" :class="{ over: chars > MAX }">{{ chars.toLocaleString() }} / {{ MAX.toLocaleString() }}</span>
        <button v-if="store.generating" class="icon-btn" title="Cancel" @click="cancelGenerate"><Icon name="x" /></button>
        <button
          class="btn dark lg gen"
          :disabled="store.generating || empty || chars > MAX || !ready"
          :title="ready ? 'Ctrl+Enter' : 'Engine is not ready'"
          @click="generate"
        >
          <span v-if="store.generating" class="prog" :style="{ width: jobPct + '%' }"></span>
          <span class="gen-label">{{ ready || store.generating ? genLabel : 'Engine not ready' }}</span>
        </button>
      </footer>
    </section>

    <aside class="panel matte card">
      <div class="ptabs">
        <div class="seg">
          <button :class="{ on: tab === 'settings' }" @click="tab = 'settings'">Settings</button>
          <button :class="{ on: tab === 'history' }" @click="tab = 'history'">History</button>
        </div>
      </div>

      <div v-if="tab === 'settings'" class="pbody scroll">
        <div class="model">
          <span class="model-orb"></span>
          <div class="model-main">
            <div class="model-name">
              {{ model?.name ?? 'Model' }} <span v-if="model?.vendor" class="muted">{{ model.vendor }}</span>
            </div>
            <div class="model-sub muted">
              <template v-if="r?.quant">{{ r.quant }}</template><template v-if="tier"> · tier {{ tier }}</template
              ><template v-if="model?.sample_rate"> · {{ (model.sample_rate / 1000).toFixed(1) }} kHz</template
              ><template v-if="model?.params"> · {{ model.params }}</template>
            </div>
          </div>
        </div>

        <div class="group">
          <div class="label">Speakers</div>
          <div class="spk">
            <span v-for="b in store.blocks" :key="b.key" class="chip">{{ voiceById(b.voice_id)?.name ?? '—' }}</span>
          </div>
        </div>

        <Slider
          v-model="store.params.temperature"
          label="Expressiveness"
          :min="0.1"
          :max="1.5"
          :def="DEFAULT_PARAMS.temperature"
          left="Steady"
          right="Dramatic"
          hint="Sampling temperature. Higher = more varied, emotional delivery; lower = calmer and more predictable."
        />
        <Slider
          v-model="store.params.top_p"
          label="Variety"
          :min="0.1"
          :max="1"
          :def="DEFAULT_PARAMS.top_p"
          left="Focused"
          right="Diverse"
          hint="Nucleus sampling (top-p)."
        />
        <Slider
          v-model="store.params.top_k"
          label="Top-k"
          :min="1"
          :max="100"
          :step="1"
          :digits="0"
          :def="DEFAULT_PARAMS.top_k"
          hint="Only sample from the k most likely audio tokens."
        />
        <Slider
          v-model="store.params.repetition_penalty"
          label="Repetition penalty"
          :min="1"
          :max="1.5"
          :def="DEFAULT_PARAMS.repetition_penalty"
          hint="Discourages loops and stutters."
        />

        <div class="group">
          <div class="seed-row">
            <span class="label">Seed</span>
            <span class="grow"></span>
            <span class="muted small">Random</span>
            <button class="toggle" :class="{ on: store.randomSeed }" :aria-pressed="store.randomSeed" @click="store.randomSeed = !store.randomSeed"></button>
          </div>
          <div class="seed-input">
            <input v-model.number="store.params.seed" class="input tabular" type="number" min="0" :disabled="store.randomSeed" />
            <button class="icon-btn" title="New random seed" @click="store.params.seed = Math.floor(Math.random() * 2 ** 31)">
              <Icon name="dice" />
            </button>
          </div>
          <p class="hint muted">{{ store.randomSeed ? 'A new seed each time; the one used is kept in history.' : 'Same text + seed + settings → same take.' }}</p>
        </div>

        <button class="btn sm ghost reset" @click="resetParams"><Icon name="refresh" :size="14" /> Reset to defaults</button>
      </div>

      <div v-else class="pbody scroll hpad">
        <HistoryList compact />
        <RouterLink to="/history" class="btn sm ghost all">Open full history <Icon name="chevronRight" :size="14" /></RouterLink>
      </div>
    </aside>
  </div>
</template>

<style scoped>
.speech {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 320px;
  gap: 10px;
  height: 100%;
}
.editor,
.panel {
  min-height: 0;
  display: flex;
  flex-direction: column;
  border-radius: var(--radius-xl);
}
.ehead {
  padding: 26px 28px 8px;
}
.sub {
  margin: 6px 0 0;
  font-size: 13px;
}
.sub span {
  font-size: 12.5px;
  padding: 0 2px;
}
.banner {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 10px 24px 0;
  padding: 12px 14px;
  border-radius: 14px;
  background: var(--accent-soft);
  color: var(--ink);
  text-decoration: none;
  font-size: 13px;
}
.banner div {
  display: grid;
  gap: 1px;
}
.banner span {
  color: var(--ink-2);
}
.banner.soft {
  background: var(--surface-sunk);
}
.banner.warn {
  background: rgb(181 70 47 / 0.09);
}
.banner .go {
  margin-left: auto;
  color: var(--ink-3);
}
.blocks {
  flex: 1;
  min-height: 0;
  padding: 10px 14px 20px;
}
.examples {
  padding: 18px 14px 0;
  display: grid;
  gap: 10px;
}
.ex-row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.efoot {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 14px 14px 18px;
  border-top: 1px solid var(--line);
}
.grow {
  flex: 1;
}
.count {
  white-space: nowrap;
  font-size: 12px;
  color: var(--ink-3);
  margin-right: 6px;
}
.count.over {
  color: var(--danger);
}
.gen {
  position: relative;
  overflow: hidden;
  min-width: 172px;
}
.gen:disabled {
  opacity: 1;
  background: color-mix(in srgb, var(--btn-dark) 55%, transparent);
}
.prog {
  position: absolute;
  inset: 0 auto 0 0;
  background: linear-gradient(90deg, rgb(141 176 74 / 0.35), rgb(141 176 74 / 0.6));
  transition: width 0.4s ease;
}
.gen-label {
  position: relative;
}
.ptabs {
  padding: 14px 14px 6px;
}
.ptabs .seg {
  width: 100%;
}
.ptabs .seg button {
  flex: 1;
}
.pbody {
  flex: 1;
  min-height: 0;
  padding: 12px 20px 20px;
  display: flex;
  flex-direction: column;
  gap: 22px;
}
.pbody.hpad {
  padding: 8px 8px 16px;
  gap: 8px;
}
.model {
  display: flex;
  gap: 12px;
  align-items: center;
  padding: 12px;
  border-radius: 14px;
  background: var(--surface-sunk);
  border: 1px solid var(--line);
}
.model-orb {
  width: 34px;
  height: 34px;
  border-radius: 10px;
  flex: none;
  background:
    radial-gradient(circle at 25% 25%, #f1f6d2, transparent 50%),
    radial-gradient(circle at 80% 80%, #8b5d36, transparent 55%),
    linear-gradient(135deg, #8db04a, #3f5719);
  box-shadow: inset 0 -2px 5px rgb(0 0 0 / 0.2);
}
.model-name {
  font-weight: 600;
  font-size: 13.5px;
}
.model-sub {
  font-size: 12px;
}
.group {
  display: grid;
  gap: 8px;
}
.spk {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}
.seed-row {
  display: flex;
  align-items: center;
  gap: 8px;
}
.small {
  font-size: 12px;
}
.seed-input {
  display: flex;
  gap: 6px;
  align-items: center;
}
.seed-input .input {
  height: 34px;
}
.seed-input .input:disabled {
  opacity: 0.55;
}
.hint {
  margin: 0;
  font-size: 11.5px;
}
.reset {
  align-self: flex-start;
  margin-left: -8px;
}
.all {
  align-self: center;
}
@media (max-width: 1180px) {
  .speech {
    grid-template-columns: minmax(0, 1fr) 280px;
  }
}
@media (max-width: 980px) {
  .speech {
    grid-template-columns: 1fr;
  }
  .panel {
    display: none;
  }
}
</style>
