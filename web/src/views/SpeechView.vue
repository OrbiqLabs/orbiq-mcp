<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import BrandMark from '../components/BrandMark.vue'
import Icon from '../components/Icon.vue'
import InfoTip from '../components/InfoTip.vue'
import Popover from '../components/Popover.vue'
import SpeakerBlock from '../components/SpeakerBlock.vue'
import TagMenu from '../components/TagMenu.vue'
import Slider from '../components/Slider.vue'
import HistoryList from '../components/HistoryList.vue'
import VoiceOrb from '../components/VoiceOrb.vue'
import { store, generate, cancelGenerate, newBlock, voiceById, currentModel, currentSampling, modelName } from '../store'
import { defaultParamsFrom, normalizeSeed } from '../lib/sampling'
import { TIERS } from '../lib/format'

const tab = ref<'settings' | 'history'>('settings')
const drawerOpen = ref(false)
const exOpen = ref(false)
const MAX = 10000

const chars = computed(() => store.blocks.reduce((n, b) => n + b.text.length, 0))
const empty = computed(() => store.blocks.every((b) => !b.text.trim()))
const engineState = computed(() => store.status?.engine.state)
const ready = computed(() => store.connected && (engineState.value === 'ready' || engineState.value === 'external'))
const r = computed(() => store.status?.readiness)
const setupNeeded = computed(() => store.connected && !!r.value && !r.value.external && (!r.value.engine_ok || !r.value.model_ok))
const tier = computed(() => TIERS[store.status?.engine.health?.active_tier ?? 0])
const model = computed(() => currentModel())
const sampling = computed(() => currentSampling())

/** Capability check against the loaded model; permissive until status arrives. */
function has(feature: string) {
  const f = model.value?.features
  return !f || f.includes(feature)
}
const job = computed(() => store.job)
const jobPct = computed(() => (job.value && job.value.total ? Math.max(8, (job.value.done / job.value.total) * 100) : 10))
const genLabel = computed(() => {
  const j = job.value
  if (!j) return 'Generate speech'
  if (j.state === 'queued') return j.position && j.position > 1 ? `Queued · #${j.position}` : 'Starting…'
  if (j.total > 1) return `Generating ${j.done}/${j.total}`
  return 'Generating…'
})

const uniqueSpeakers = computed(() => {
  const seen = new Map<string, { voiceId: string; name: string; firstBlockKey: number }>()
  for (const b of store.blocks) {
    const id = b.voice_id || '__none__'
    if (!seen.has(id)) {
      seen.set(id, {
        voiceId: b.voice_id,
        name: voiceById(b.voice_id)?.name ?? 'Unassigned',
        firstBlockKey: b.key,
      })
    }
  }
  return [...seen.values()]
})

function openDrawer(t: 'settings' | 'history') {
  tab.value = t
  drawerOpen.value = true
}

function focusSpeaker(blockKey: number) {
  drawerOpen.value = false
  void nextTick(() => {
    const el = document.querySelector<HTMLElement>(`.blocks [data-block-key="${blockKey}"]`)
    el?.scrollIntoView({ behavior: 'smooth', block: 'center' })
    el?.querySelector<HTMLTextAreaElement>('textarea')?.focus()
  })
}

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
  Object.assign(store.params, defaultParamsFrom(sampling.value), { seed })
}
function sanitizeSeed() {
  store.params.seed = normalizeSeed(Number(store.params.seed), sampling.value)
}
function rollSeed() {
  if (store.randomSeed) return
  store.params.seed = Math.max(sampling.value.seed_min || 1, Math.floor(Math.random() * (2 ** 31 - 1)) + 1)
}

function byLang(lang: string, fallback = 0) {
  return store.voices.find((v) => v.language.toLowerCase().startsWith(lang))?.voice_id ?? store.voices[fallback]?.voice_id ?? ''
}
const examples = [
  {
    label: 'Narrate a story',
    desc: 'Calm bedtime storytelling with pauses',
    icon: 'sparkles',
    build: () => [
      newBlock(
        byLang('en'),
        '[softly, like a bedtime story] Long ago, in a valley where the rivers ran backwards, there lived a clockmaker who never slept. [short pause] Every night, he wound the stars.',
      ),
    ],
  },
  {
    label: 'Two-person podcast',
    desc: '3-turn multi-speaker banter with laughter',
    icon: 'voices',
    build: () => [
      newBlock(byLang('en'), '[excited] Okay, so I finally ran a text-to-speech model on my own laptop. Fully local!'),
      newBlock(byLang('es', 1), "[skeptical] Local? Like, no cloud at all? [laughs] I don't believe you."),
      newBlock(byLang('en'), '[proudly] Zero cloud. <emphasis>Zero.</emphasis> It even does sighs. [sighs] See?'),
    ],
  },
  {
    label: 'Vietnamese ad read',
    desc: 'Expressive Vietnamese promo script',
    icon: 'speech',
    build: () => [
      newBlock(
        byLang('vi'),
        '[hào hứng] Chào mừng bạn đến với Orbiq! [ngắn gọn, tự tin] Giọng nói tự nhiên, chạy ngay trên máy của bạn — không cần mạng, không giới hạn.',
      ),
    ],
  },
  {
    label: 'Whisper a secret',
    desc: 'Scoped <whisper> and [gasps] delivery',
    icon: 'mic',
    build: () => [
      newBlock(byLang('en'), '[nervously] Can you keep a secret? <whisper>I think the house is listening to us.</whisper> [gasps] Did you hear that?'),
    ],
  },
]
function useExample(i: number) {
  store.blocks.splice(0, store.blocks.length, ...examples[i].build())
  exOpen.value = false
}

function onEsc(e: KeyboardEvent) {
  if (e.key === 'Escape' && drawerOpen.value) drawerOpen.value = false
}
onMounted(() => document.addEventListener('keydown', onEsc))
onBeforeUnmount(() => document.removeEventListener('keydown', onEsc))
</script>

<template>
  <div class="speech">
    <section class="editor matte card">
      <header class="ehead">
        <div>
          <h1 class="page-title">Text to Speech</h1>
          <p class="muted sub">
            Runs locally on your GPU<template v-if="has('audio_tags')">. Direct delivery with <span class="tk-dir">[excited]</span> or <span class="tk-scope">&lt;whisper&gt;</span></template>.
          </p>
        </div>
        <div class="mobile-panel-btns">
          <button type="button" class="btn sm" @click="openDrawer('settings')"><Icon name="sliders" :size="14" /> Settings</button>
          <button type="button" class="btn sm" @click="openDrawer('history')"><Icon name="history" :size="14" /> History</button>
        </div>
      </header>

      <div v-if="!store.connected" class="banner warn">
        <Icon name="alert" :size="18" />
        <div>
          <strong>Daemon offline</strong>
          <span>Start <code>orbiq-mcp serve</code> locally to connect the engine and voice library.</span>
        </div>
      </div>
      <RouterLink v-else-if="setupNeeded" to="/engine" class="banner">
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
            <button v-for="(e, i) in examples" :key="e.label" type="button" class="btn sm" @click="useExample(i)">
              <Icon :name="e.icon" :size="15" />{{ e.label }}
            </button>
          </div>
        </div>
      </div>

      <footer class="efoot">
        <TagMenu v-if="has('audio_tags')" />
        <button v-if="has('dialogue')" type="button" class="btn sm" title="Add another speaker (dialogue)" @click="addSpeaker">
          <Icon name="plus" :size="15" /> Add speaker
        </button>
        <Popover :open="exOpen" :width="280" @close="exOpen = false">
          <template #trigger>
            <button type="button" class="btn sm ghost ex-trigger" :class="{ on: exOpen }" title="Load an example script" @click="exOpen = !exOpen">
              <Icon name="sparkles" :size="14" /> Examples
            </button>
          </template>
          <div class="ex-menu">
            <button v-for="(e, i) in examples" :key="e.label" type="button" class="ex-item" @click="useExample(i)">
              <Icon :name="e.icon" :size="15" />
              <span class="ex-copy">
                <strong>{{ e.label }}</strong>
                <span class="muted">{{ e.desc }}</span>
              </span>
            </button>
          </div>
        </Popover>
        <span class="grow"></span>
        <span class="count tabular" :class="{ over: chars > MAX }">{{ chars.toLocaleString() }} / {{ MAX.toLocaleString() }}</span>
        <button v-if="store.generating" type="button" class="icon-btn" title="Cancel" @click="cancelGenerate"><Icon name="x" /></button>
        <button
          type="button"
          class="btn dark lg gen"
          :class="{ busy: store.generating }"
          :disabled="store.generating || empty || chars > MAX || !ready"
          :title="ready ? 'Ctrl+Enter' : 'Engine is not ready'"
          @click="generate"
        >
          <span v-if="store.generating" class="prog" :style="{ width: jobPct + '%' }"></span>
          <span v-if="store.generating" class="prog-bar"><span :style="{ width: jobPct + '%' }"></span></span>
          <span class="gen-label">{{ ready || store.generating ? genLabel : !store.connected ? 'Daemon offline' : 'Engine not ready' }}</span>
        </button>
      </footer>
    </section>

    <div v-if="drawerOpen" class="scrim" aria-hidden="true" @click="drawerOpen = false"></div>

    <aside class="panel matte card" :class="{ open: drawerOpen }" :aria-label="tab === 'settings' ? 'Settings' : 'History'">
      <div class="ptabs">
        <div class="seg">
          <button type="button" :class="{ on: tab === 'settings' }" @click="tab = 'settings'">Settings</button>
          <button type="button" :class="{ on: tab === 'history' }" @click="tab = 'history'">History</button>
        </div>
        <button type="button" class="icon-btn sm drawer-close" title="Close panel" @click="drawerOpen = false">
          <Icon name="x" :size="16" />
        </button>
      </div>

      <div v-if="tab === 'settings'" class="pbody scroll">
        <RouterLink to="/engine" class="model" title="Open Engine settings" @click="drawerOpen = false">
          <span class="model-badge">
            <BrandMark :size="20" />
          </span>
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
          <Icon name="chevronRight" :size="15" class="model-go" />
        </RouterLink>

        <div class="group">
          <div class="label">Speakers</div>
          <div class="spk">
            <button
              v-for="s in uniqueSpeakers"
              :key="s.firstBlockKey"
              type="button"
              class="chip spk-chip"
              :title="`Jump to ${s.name}`"
              @click="focusSpeaker(s.firstBlockKey)"
            >
              <VoiceOrb :id="s.voiceId" :name="s.name" :size="16" />
              <span>{{ s.name }}</span>
            </button>
          </div>
        </div>

        <Slider
          v-for="spec in sampling.params"
          :key="spec.key"
          v-model="store.params[spec.key]"
          :spec="spec"
        />

        <div class="group">
          <div class="seed-row">
            <span class="label">Seed</span>
            <InfoTip
              label="Seed"
              api-key="seed"
              summary="Fixes GPU sampling randomness for reproducible takes."
              :engine-note="sampling.seed_note"
            />
            <span class="grow"></span>
            <span class="muted small">Random</span>
            <button
              type="button"
              class="toggle"
              :class="{ on: store.randomSeed }"
              :aria-pressed="store.randomSeed"
              @click="store.randomSeed = !store.randomSeed"
            ></button>
          </div>
          <div class="seed-input">
            <input
              v-model.number="store.params.seed"
              class="input tabular"
              type="number"
              :min="sampling.seed_min || 1"
              step="1"
              :disabled="store.randomSeed"
              @blur="sanitizeSeed"
            />
            <button
              type="button"
              class="icon-btn"
              :disabled="store.randomSeed"
              :title="store.randomSeed ? 'Disable Random to lock a custom seed' : 'Roll new fixed seed'"
              @click="rollSeed"
            >
              <Icon name="dice" />
            </button>
          </div>
          <p class="hint muted">
            {{ store.randomSeed ? 'A fresh seed each time; the used seed is saved in history.' : 'Same text + voice + params + seed → identical take.' }}
          </p>
        </div>

        <button type="button" class="btn sm ghost reset" @click="resetParams">
          <Icon name="refresh" :size="14" /> Reset to defaults
        </button>
      </div>

      <div v-else class="pbody scroll hpad">
        <HistoryList compact @reused="drawerOpen = false" />
        <RouterLink to="/history" class="btn sm ghost all" @click="drawerOpen = false">
          Open full history <Icon name="chevronRight" :size="14" />
        </RouterLink>
      </div>
    </aside>
  </div>
</template>

<style scoped>
.speech {
  position: relative;
  display: grid;
  grid-template-columns: minmax(0, 1fr) 330px;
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
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 24px 28px 8px;
}
.sub {
  margin: 6px 0 0;
  font-size: 13px;
}
.sub span {
  font-size: 12.5px;
  padding: 0 2px;
}
.mobile-panel-btns {
  display: none;
  align-items: center;
  gap: 6px;
  flex: none;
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
  background: rgb(181 70 47 / 0.1);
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
  flex-wrap: wrap;
  padding: 12px 14px 14px 18px;
  border-top: 1px solid var(--line);
}
.ex-trigger.on {
  background: var(--surface-sunk);
}
.ex-menu {
  display: grid;
  gap: 2px;
}
.ex-item {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  width: 100%;
  padding: 8px 10px;
  border: 0;
  border-radius: 10px;
  background: transparent;
  cursor: pointer;
  text-align: left;
  transition: background-color 0.14s;
}
.ex-item:hover {
  background: var(--surface-sunk);
}
.ex-item :deep(.icon) {
  color: var(--primary);
  margin-top: 2px;
}
.ex-copy {
  display: grid;
  gap: 1px;
  font-size: 12.5px;
}
.ex-copy strong {
  font-weight: 500;
  color: var(--ink);
}
.ex-copy .muted {
  font-size: 11.5px;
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
  min-width: 176px;
}
.gen:disabled {
  opacity: 1;
  background: color-mix(in srgb, var(--btn-dark) 55%, transparent);
}
.gen.busy:disabled {
  background: var(--btn-dark);
}
.prog {
  position: absolute;
  inset: 0 auto 0 0;
  background: linear-gradient(90deg, rgb(140 179 74 / 0.28), rgb(140 179 74 / 0.5));
  transition: width 0.35s ease;
}
.prog-bar {
  position: absolute;
  inset: auto 0 0 0;
  height: 3px;
  background: rgb(255 255 255 / 0.14);
}
.prog-bar span {
  display: block;
  height: 100%;
  background: var(--av-300);
  transition: width 0.35s ease;
}
.gen-label {
  position: relative;
}
.ptabs {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 14px 14px 6px;
}
.ptabs .seg {
  flex: 1;
}
.ptabs .seg button {
  flex: 1;
}
.drawer-close {
  display: none;
}
.scrim {
  display: none;
}
.pbody {
  flex: 1;
  min-height: 0;
  padding: 12px 20px 20px;
  display: flex;
  flex-direction: column;
  gap: 20px;
}
.pbody.hpad {
  padding: 8px 8px 16px;
  gap: 8px;
}
.model {
  display: flex;
  gap: 11px;
  align-items: center;
  padding: 11px 12px;
  border-radius: 14px;
  background: var(--surface-sunk);
  border: 1px solid var(--line);
  color: inherit;
  text-decoration: none;
  transition:
    border-color 0.15s,
    background-color 0.15s;
}
.model:hover {
  border-color: var(--line-strong);
  background: var(--surface-2);
}
.model-badge {
  width: 34px;
  height: 34px;
  border-radius: 10px;
  flex: none;
  display: grid;
  place-items: center;
  background: var(--surface-solid);
  border: 1px solid var(--line);
  box-shadow: var(--orbiq-shadow-sm);
}
.model-main {
  min-width: 0;
  flex: 1;
}
.model-name {
  font-weight: 600;
  font-size: 13.5px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.model-sub {
  font-size: 11.5px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.model-go {
  color: var(--ink-3);
  flex: none;
}
.group {
  display: grid;
  gap: 8px;
}
.spk {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.spk-chip {
  padding: 0 9px 0 4px;
  height: 26px;
  cursor: pointer;
  transition:
    border-color 0.14s,
    background-color 0.14s;
}
.spk-chip:hover {
  border-color: var(--line-strong);
  background: var(--surface-2);
  color: var(--ink);
}
.seed-row {
  display: flex;
  align-items: center;
  gap: 6px;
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
    grid-template-columns: minmax(0, 1fr) 292px;
  }
}
@media (max-width: 980px) {
  .speech {
    grid-template-columns: 1fr;
  }
  .mobile-panel-btns {
    display: flex;
  }
  .scrim {
    display: block;
    position: fixed;
    inset: 0;
    z-index: 45;
    background: rgb(18 26 8 / 0.24);
    backdrop-filter: blur(2px);
  }
  .panel {
    position: fixed;
    top: 10px;
    right: 10px;
    bottom: 10px;
    width: min(350px, calc(100vw - 20px));
    z-index: 50;
    background: var(--surface-solid);
    box-shadow: var(--orbiq-shadow-lg);
    transform: translateX(calc(100% + 20px));
    opacity: 0;
    pointer-events: none;
    transition:
      transform 0.22s cubic-bezier(0.2, 0.8, 0.3, 1),
      opacity 0.18s ease;
  }
  .panel.open {
    transform: translateX(0);
    opacity: 1;
    pointer-events: auto;
  }
  .drawer-close {
    display: inline-grid;
  }
}
</style>
