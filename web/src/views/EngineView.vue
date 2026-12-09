<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import Icon from '../components/Icon.vue'
import { api, type Config } from '../lib/api'
import { fmtBytes, TIERS } from '../lib/format'
import { store, toast, refreshStatus } from '../store'

const st = computed(() => store.status)
const eng = computed(() => st.value?.engine)
const r = computed(() => st.value?.readiness)
const setup = computed(() => st.value?.setup)
const gpu = computed(() => st.value?.gpu)
const state = computed(() => eng.value?.state ?? 'stopped')
const model = computed(() => r.value?.model)
const catalog = computed(() => r.value?.models ?? [])
const downloadGB = computed(() => model.value?.quants.find((q) => q.id === r.value?.quant)?.gb ?? 0)
const installed = computed(() => !!r.value && (r.value.external || (r.value.engine_ok && r.value.model_ok)))
const busy = ref(false)
const latestInfo = ref<{ installed: string; latest: string; update_available: boolean } | null>(null)
let latestChecked = false

async function checkLatestEngine() {
  try {
    latestInfo.value = await api.latestEngine()
  } catch {
    /* non-blocking: ignore offline or network errors */
  }
}

watch(
  () => [r.value?.external, r.value?.engine_version] as const,
  ([external, ver]) => {
    if (external === false && !latestChecked) {
      latestChecked = true
      void checkLatestEngine()
    } else if (!external && latestInfo.value && ver && latestInfo.value.latest === ver) {
      latestInfo.value = { ...latestInfo.value, installed: ver, update_available: false }
    }
  },
  { immediate: true },
)

async function upgradeEngine() {
  await act(() => api.setup(true))
  void checkLatestEngine()
}

const stateText = computed(
  () =>
    ({
      ready: 'Running',
      external: 'Connected to external engine',
      starting: 'Loading model',
      stopped: 'Stopped',
      error: 'Error',
    })[state.value] ?? state.value,
)
const uptime = computed(() => {
  const t = eng.value?.ready_at ? new Date(eng.value.ready_at).getTime() : 0
  if (!t) return ''
  const m = Math.round((Date.now() - t) / 60000)
  return m < 60 ? `${m} min` : `${Math.floor(m / 60)} h ${m % 60} min`
})

async function act(fn: () => Promise<unknown>) {
  busy.value = true
  try {
    await fn()
    await refreshStatus()
  } catch (e) {
    toast((e as Error).message, 'error', 7000)
  } finally {
    busy.value = false
  }
}

// setup progress
const PHASES = [
  { id: 'engine', label: 'Engine runtime', hint: 'orbiq-server + CUDA kernels from GitHub' },
  { id: 'model', label: 'Model weights', hint: 'the selected model and quant from Hugging Face' },
  { id: 'voices', label: 'Sample voices', hint: 'five multilingual presets' },
  { id: 'starting', label: 'Warm up', hint: 'load into VRAM' },
]
const phaseIdx = computed(() => {
  const p = setup.value?.phase ?? ''
  if (p === 'done') return PHASES.length
  return PHASES.findIndex((x) => x.id === p)
})
const pct = computed(() => (setup.value && setup.value.total ? (setup.value.done / setup.value.total) * 100 : 0))
const eta = computed(() => {
  const s = setup.value
  if (!s || !s.bytes_per_s || !s.total) return ''
  const sec = (s.total - s.done) / s.bytes_per_s
  return sec > 90 ? `${Math.round(sec / 60)} min left` : `${Math.round(sec)} s left`
})

// connection snippets
const client = ref<'desktop' | 'code' | 'http'>('desktop')
const exe = computed(() => r.value?.executable || 'orbiq-mcp')
const mcpURL = computed(() => `${location.origin}/mcp`)
const snippet = computed(() => {
  switch (client.value) {
    case 'desktop':
      return JSON.stringify({ mcpServers: { orbiq: { command: exe.value, args: [] } } }, null, 2)
    case 'code':
      return `claude mcp add orbiq -- "${exe.value}"`
    default:
      return `claude mcp add --transport http orbiq ${mcpURL.value}`
  }
})
const copied = ref(false)
async function copy() {
  await navigator.clipboard.writeText(snippet.value)
  copied.value = true
  window.setTimeout(() => (copied.value = false), 1600)
}

// config
const cfg = ref<Config | null>(null)
const dirty = ref(false)
async function loadCfg() {
  cfg.value = await api.config()
  dirty.value = false
}
async function saveCfg() {
  if (!cfg.value) return
  const c = cfg.value
  await act(async () => {
    cfg.value = await api.patchConfig({
      model: c.model,
      model_dir: c.model_dir,
      output_dir: c.output_dir,
      output_mode: c.output_mode,
      engine_url: c.engine_url,
      auto_start: c.auto_start,
      vram_budget_mb: Number(c.vram_budget_mb) || 0,
    })
    dirty.value = false
    toast('Saved. Restart the engine to apply engine settings.', 'ok')
  })
}

// logs
const logs = ref<string[]>([])
const logBox = ref<HTMLElement>()
let logTimer = 0
async function pollLogs() {
  if (document.visibilityState !== 'visible') return
  try {
    const l = (await api.logs()).lines ?? []
    const stick = logBox.value ? logBox.value.scrollTop + logBox.value.clientHeight >= logBox.value.scrollHeight - 8 : true
    if (l.length !== logs.value.length || l[l.length - 1] !== logs.value[logs.value.length - 1]) {
      logs.value = l
      if (stick) {
        await nextTick()
        logBox.value?.scrollTo({ top: logBox.value.scrollHeight })
      }
    }
  } catch {
    /* daemon restarting */
  }
}
onMounted(() => {
  void loadCfg()
  void pollLogs()
  logTimer = window.setInterval(pollLogs, 2000)
})
onBeforeUnmount(() => clearInterval(logTimer))
</script>

<template>
  <div class="page scroll">
    <div class="col">
      <header class="head">
        <h1 class="page-title">Engine</h1>
        <p class="muted sub">orbiq-engine on your GPU, managed by the orbiq-mcp daemon.</p>
      </header>

      <!-- status -->
      <section class="matte card sec hero">
        <div class="hero-main">
          <span class="status-badge" :class="state" aria-hidden="true">
            <Icon
              :name="state === 'ready' || state === 'external' ? 'check' : state === 'starting' ? 'refresh' : state === 'error' ? 'alert' : 'power'"
              :size="20"
              :class="{ spin: state === 'starting' }"
            />
          </span>
          <div>
            <div class="eyebrow">Status</div>
            <div class="hero-state-row">
              <span class="hero-state">{{ stateText }}</span>
              <span v-if="r?.engine_version" class="chip accent tabular">orbiq-engine {{ r.engine_version }}</span>
            </div>
            <div class="muted small">
              <template v-if="state === 'ready'">PID {{ eng?.pid }} · up {{ uptime }} · {{ eng?.url }}</template>
              <template v-else-if="state === 'error'">{{ eng?.error }}</template>
              <template v-else-if="state === 'starting'">Loading weights and compiling kernels — first start takes longest.</template>
              <template v-else-if="!installed">Not installed yet.</template>
              <template v-else>Ready to start.</template>
            </div>
          </div>
          <span class="grow"></span>
          <div class="hero-acts">
            <button
              v-if="latestInfo?.update_available && latestInfo.latest && !r?.external && !setup?.running"
              class="btn"
              :disabled="busy"
              @click="upgradeEngine"
            >
              <Icon name="download" :size="15" /> Update to {{ latestInfo.latest }}
            </button>
            <button v-if="state === 'ready' || state === 'starting'" class="btn" :disabled="busy" @click="act(api.stopEngine)">
              <Icon name="power" :size="15" /> Stop
            </button>
            <button v-else-if="installed && state !== 'external'" class="btn dark" :disabled="busy" @click="act(api.startEngine)">
              <Icon name="play" :size="13" /> Start engine
            </button>
          </div>
        </div>
        <div class="stats">
          <div class="stat">
            <span class="eyebrow">Model</span>
            <strong :title="model ? `${model.vendor} ${model.name} · ${model.params}` : ''">{{ model?.name ?? '—' }} · {{ r?.quant }}</strong>
            <span class="muted small">tier {{ TIERS[eng?.health?.active_tier ?? 0] ?? '—' }} · {{ eng?.health?.tensor_count ?? '—' }} tensors</span>
          </div>
          <div class="stat">
            <span class="eyebrow">GPU</span>
            <strong :title="gpu?.name">{{ gpu?.name?.replace('NVIDIA ', '') ?? '—' }}</strong>
            <span class="muted small">driver {{ gpu?.driver ?? '—' }}<template v-if="gpu?.temp_c"> · {{ gpu.temp_c }}°C</template></span>
          </div>
          <div class="stat">
            <span class="eyebrow">VRAM</span>
            <strong class="tabular">{{ gpu ? `${(gpu.mem_used_mib / 1024).toFixed(1)} / ${(gpu.mem_total_mib / 1024).toFixed(0)} GB` : '—' }}</strong>
            <div class="bar"><span :style="{ width: gpu ? (gpu.mem_used_mib / gpu.mem_total_mib) * 100 + '%' : '0' }"></span></div>
          </div>
          <div class="stat">
            <span class="eyebrow">Engine VRAM</span>
            <strong class="tabular">{{ eng?.health ? fmtBytes(eng.health.vram_used_bytes) : '—' }}</strong>
            <span class="muted small">budget {{ eng?.health?.vram_budget_bytes ? fmtBytes(eng.health.vram_budget_bytes) : 'auto' }}</span>
          </div>
        </div>
      </section>

      <!-- setup -->
      <section v-if="!installed || setup?.running || setup?.error" class="matte card sec">
        <div class="sec-head">
          <div>
            <h2>Set up Orbiq</h2>
            <p class="muted small">
              Downloads<template v-if="downloadGB"> about {{ downloadGB }} GB</template> once (engine, {{ model?.name ?? 'model' }} {{ r?.quant }} weights) into
              <code>{{ r?.data_dir }}</code>. Resumable and checksum-verified.
            </p>
          </div>
          <button v-if="!setup?.running" class="btn dark" :disabled="busy" @click="act(() => api.setup())"><Icon name="download" :size="15" /> {{ setup?.error ? 'Retry' : 'Start setup' }}</button>
          <button v-else class="btn" @click="act(api.cancelSetup)">Cancel</button>
        </div>
        <ol class="steps">
          <li
            v-for="(p, i) in PHASES"
            :key="p.id"
            :class="{ done: i < phaseIdx || setup?.phase === 'done', now: setup?.running && i === phaseIdx }"
          >
            <span class="sdot"><Icon v-if="i < phaseIdx || setup?.phase === 'done'" name="check" :size="12" /></span>
            <div class="sbody">
              <strong>{{ p.label }}</strong>
              <span class="muted small">{{ setup?.running && i === phaseIdx && setup.file ? setup.file : p.hint }}</span>
              <template v-if="setup?.running && i === phaseIdx && setup.total">
                <div class="bar lg"><span :style="{ width: pct + '%' }"></span></div>
                <span class="muted small tabular">
                  {{ fmtBytes(setup.done) }} / {{ fmtBytes(setup.total) }} · {{ fmtBytes(setup.bytes_per_s) }}/s · {{ eta }}
                  <template v-if="setup.count > 1"> · file {{ setup.index + 1 }} of {{ setup.count }}</template>
                </span>
              </template>
            </div>
          </li>
        </ol>
        <p v-if="setup?.error" class="err"><Icon name="alert" :size="15" /> {{ setup.error }}</p>
      </section>

      <!-- connect -->
      <section class="matte card sec">
        <div class="sec-head">
          <div>
            <h2>Connect an MCP client</h2>
            <p class="muted small">Tools: text_to_speech, text_to_dialogue, search_voices, voice_clone, … with an inline audio player (MCP App).</p>
          </div>
        </div>
        <div class="seg">
          <button :class="{ on: client === 'desktop' }" @click="client = 'desktop'">Claude Desktop</button>
          <button :class="{ on: client === 'code' }" @click="client = 'code'">Claude Code</button>
          <button :class="{ on: client === 'http' }" @click="client = 'http'">HTTP</button>
        </div>
        <div class="code">
          <pre>{{ snippet }}</pre>
          <button class="icon-btn sm copy" :title="copied ? 'Copied' : 'Copy'" @click="copy"><Icon :name="copied ? 'check' : 'copy'" :size="15" /></button>
        </div>
        <p class="muted small">
          {{
            client === 'desktop'
              ? 'Add to claude_desktop_config.json (Settings → Developer → Edit config), then restart Claude. The stdio server starts this daemon on demand, so the model stays warm between chats.'
              : client === 'code'
                ? 'Runs the stdio server, which talks to this daemon.'
                : 'Streamable HTTP endpoint, reachable from this machine only.'
          }}
        </p>
      </section>

      <!-- config -->
      <section v-if="cfg" class="matte card sec">
        <div class="sec-head">
          <h2>Configuration</h2>
          <button class="btn dark sm" :disabled="!dirty || busy" @click="saveCfg">Save</button>
        </div>
        <div class="cfg" @input="dirty = true">
          <label class="field">
            <span class="label">Model</span>
            <select v-model="cfg.model" class="select" @change="dirty = true">
              <option v-for="m in catalog" :key="m.id" :value="m.id">{{ m.name }} — {{ m.vendor }} · {{ m.params }}</option>
            </select>
            <span class="hint">{{ catalog.find((m) => m.id === cfg?.model)?.summary }} Changing it resets the quant and directory; run setup to download.</span>
          </label>
          <label class="field">
            <span class="label">Model directory</span>
            <input v-model="cfg.model_dir" class="input" placeholder="(managed under ~/.orbiq/models)" />
          </label>
          <label class="field">
            <span class="label">MCP output directory</span>
            <input v-model="cfg.output_dir" class="input" />
            <span class="hint">Where text_to_speech saves WAV files for MCP clients.</span>
          </label>
          <div class="field">
            <span class="label">MCP output mode</span>
            <div class="seg">
              <button v-for="m in ['files', 'resources', 'both'] as const" :key="m" :class="{ on: cfg.output_mode === m }" @click="((cfg.output_mode = m), (dirty = true))">
                {{ m }}
              </button>
            </div>
            <span class="hint">files = save to disk · resources = return audio inline · both.</span>
          </div>
          <label class="field">
            <span class="label">VRAM budget (MB)</span>
            <input v-model.number="cfg.vram_budget_mb" class="input tabular" type="number" min="0" step="256" />
            <span class="hint">0 = let the engine choose its tier automatically.</span>
          </label>
          <label class="field">
            <span class="label">External engine URL</span>
            <input v-model="cfg.engine_url" class="input" placeholder="http://127.0.0.1:8080 (leave empty to manage one)" />
          </label>
          <div class="field row">
            <div>
              <span class="label">Start engine with the daemon</span>
              <span class="hint">Keeps the model warm for MCP calls.</span>
            </div>
            <button class="toggle" :class="{ on: cfg.auto_start }" @click="((cfg.auto_start = !cfg.auto_start), (dirty = true))"></button>
          </div>
        </div>
      </section>

      <!-- logs -->
      <section class="matte card sec">
        <div class="sec-head">
          <h2>Engine log</h2>
          <span class="muted small">{{ logs.length }} lines</span>
        </div>
        <div ref="logBox" class="logs scroll">
          <div v-for="(l, i) in logs" :key="i" class="ln">{{ l }}</div>
          <div v-if="!logs.length" class="muted">No output yet.</div>
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
.page {
  height: 100%;
  border-radius: var(--radius-xl);
}
.col {
  max-width: 920px;
  margin: 0 auto;
  padding: 18px 8px 40px;
  display: grid;
  gap: 12px;
}
.head {
  padding: 8px 6px 6px;
}
.sub {
  margin: 6px 0 0;
  font-size: 13px;
}
.sec {
  padding: 22px 24px;
  border-radius: var(--radius-xl);
  display: grid;
  gap: 16px;
}
.sec h2 {
  font-size: 18px;
  font-weight: 600;
  letter-spacing: -0.015em;
}
.sec-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}
.sec-head p {
  margin: 4px 0 0;
}
.small {
  font-size: 12px;
}
.grow {
  flex: 1;
}
.hero-main {
  display: flex;
  align-items: center;
  gap: 16px;
}
.status-badge {
  width: 44px;
  height: 44px;
  border-radius: 14px;
  flex: none;
  display: grid;
  place-items: center;
  background: var(--surface-sunk);
  border: 1px solid var(--line-strong);
  color: var(--ink-3);
}
.status-badge.ready,
.status-badge.external {
  background: var(--accent-soft);
  border-color: rgb(105 148 42 / 0.28);
  color: var(--ok);
  box-shadow: 0 0 0 4px rgb(105 148 42 / 0.1);
}
.status-badge.starting {
  background: var(--warn-soft);
  border-color: rgb(181 126 31 / 0.28);
  color: var(--warn);
}
.status-badge.error {
  background: rgb(181 70 47 / 0.12);
  border-color: rgb(181 70 47 / 0.28);
  color: var(--danger);
}
.spin {
  animation: spin 1.2s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
.hero-state-row {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.hero-state {
  font-size: 22px;
  font-weight: 600;
  letter-spacing: -0.02em;
  line-height: 1.2;
}
.hero-acts {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.stats {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
}
.stat {
  display: grid;
  gap: 4px;
  align-content: start;
  padding: 12px 14px;
  border-radius: 14px;
  background: var(--surface-sunk);
  border: 1px solid var(--line);
  min-width: 0;
}
.stat strong {
  font-size: 13.5px;
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.bar {
  height: 5px;
  border-radius: 99px;
  background: var(--line);
  overflow: hidden;
  margin-top: 4px;
}
.bar.lg {
  height: 7px;
  margin: 8px 0 4px;
}
.bar span {
  display: block;
  height: 100%;
  background: linear-gradient(90deg, var(--av-400), var(--av-600));
  border-radius: inherit;
  transition: width 0.5s ease;
}
.steps {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  gap: 14px;
}
.steps li {
  display: flex;
  gap: 12px;
  opacity: 0.55;
}
.steps li.done,
.steps li.now {
  opacity: 1;
}
.sdot {
  width: 20px;
  height: 20px;
  border-radius: 50%;
  border: 1.5px solid var(--line-strong);
  display: grid;
  place-items: center;
  flex: none;
  margin-top: 1px;
}
.steps li.done .sdot {
  background: var(--primary);
  border-color: var(--primary);
  color: var(--primary-ink);
}
.steps li.now .sdot {
  border-color: var(--primary);
  box-shadow: 0 0 0 4px rgb(106 144 41 / 0.15);
  animation: pulse 1.4s ease-in-out infinite;
}
.sbody {
  display: grid;
  gap: 1px;
  flex: 1;
  min-width: 0;
  font-size: 13.5px;
}
.err {
  display: flex;
  gap: 8px;
  align-items: center;
  margin: 0;
  color: var(--danger);
  font-size: 13px;
}
.seg {
  justify-self: start;
}
.code {
  position: relative;
}
.code pre {
  margin: 0;
  padding: 14px 44px 14px 16px;
  border-radius: 14px;
  background: var(--btn-dark);
  color: var(--btn-dark-ink);
  overflow-x: auto;
  line-height: 1.55;
}
.copy {
  position: absolute;
  top: 8px;
  right: 8px;
  color: var(--btn-dark-ink);
  opacity: 0.75;
}
.copy:hover {
  background: rgb(255 255 255 / 0.1);
  color: var(--btn-dark-ink);
  opacity: 1;
}
:global(:root[data-theme='dark']) .code pre {
  background: #0b0f07;
  color: #e4ecda;
  border: 1px solid var(--line);
}
:global(:root[data-theme='dark']) .copy {
  color: #e4ecda;
}
:global(:root[data-theme='dark']) .copy:hover {
  background: rgb(255 255 255 / 0.1);
  color: #ffffff;
}
.cfg {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 16px 18px;
}
.field.row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.field.row > div {
  display: grid;
  gap: 2px;
}
.logs {
  max-height: 280px;
  padding: 12px 14px;
  border-radius: 12px;
  background: var(--surface-sunk);
  border: 1px solid var(--line);
  font-family: var(--font-mono);
  font-size: 12px;
  line-height: 1.6;
}
.ln {
  white-space: pre-wrap;
  word-break: break-all;
}
@media (max-width: 900px) {
  .stats {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .cfg {
    grid-template-columns: 1fr;
  }
}
</style>
