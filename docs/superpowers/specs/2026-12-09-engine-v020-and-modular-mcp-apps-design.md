# Orbiq MCP v0.2.0 — Engine v0.2.0 Integration & Modular Inline MCP Apps Design

**Date:** 2026-12-09
**Status:** Ready for user approval (builder-check vetted)
**Repository:** `I:\projects\orbiq\orbiq-mcp` (paired with `I:\projects\orbiq\orbiq-engine` `v0.2.0`)

---

## 1. Intent & Why

Two independent gaps currently hold `orbiq-mcp` back:

1. **Out-of-sync with `orbiq-engine v0.2.0`:**
   - `orbiq-engine v0.2.0` ships a major runtime leap: **`73.2 tok/s` (`3.40×` RT)** on RTX 2060 6 GB (`68.9 tok/s` / `3.20×` RT on Vietnamese voice cloning, `<= 4,753 MiB` VRAM), native **long-form synthesis** (`TextChunker` + `LongFormSynthesizer` with ~3.5 s rolling `[Reference 2]` prosody continuity + `DecodeGuard` anti-loop/anti-skip auto-retry + 15 ms cosine crossfade & natural pauses), **4-voice LRU `RefPrefixCache`** (`19.7×` prefill speedup), and continuous batching (`B > 1`).
   - Today `orbiq-mcp` actively **defeats** v0.2.0's native long-form engine by pre-splitting every block at 220 chars in Go (`internal/synth/chunk.go`), still assumes a 1-voice cache (reordering all dialogue turns by voice), quotes outdated `~2× RT` numbers in MCP instructions, and has no way to detect or upgrade an already-installed `v0.1.0` managed engine to `v0.2.0`.

2. **Bloated, poorly structured MCP tools & monolithic tabbed inline UI:**
   - Today `web/widget/Root.vue` forces `Studio`, `Voices`, and `Voice lab` into **one shared tabbed mega-panel** served from a single `409 KB` HTML bundle (`internal/webui/widget/player.html`), with cross-panel links and a persistent `[Studio | Voices | Voice lab]` tab bar.
   - The inline generation panel (`Studio.vue`) is oversized and visually noisy ("màu mè"): stacked tabs, 2 permanent rows of ~18 colorful tag pills, a full 4-slider + InfoTip + Seed settings panel, and a 6-take stack—pushing inline iframe height near the 800 px ceiling.
   - Tool-to-panel bindings overlap (`search_voices` and `get_voice` both pop up the same tabbed browser; `Voices.vue` embeds a mini generation studio inside every voice row; `Player.vue` embeds a voice-swapping picker).

**Core goal:** Synchronize `orbiq-mcp`'s runtime layer with `orbiq-engine v0.2.0` and re-architect the MCP tools + inline MCP Apps into **four lean, independent, single-purpose inline panels** rendered directly in the chat—preserving high Orbiq visual craft while cutting visual clutter, height, and bundle bloat.

---

## 2. Goals, Non-Goals & Anti-Goals

### Goals
- **Engine v0.2.0 native synthesis:** Delegate single-speaker VI/EN/Latin long-form chunking, rolling prosody context, and anti-loop retries to `orbiq-engine v0.2.0+` by default; keep Go-side `synth.Chunk()` selectively for CJK/non-space-delimited scripts (since `v0.2.0`'s `TextChunker` is VI/EN-focused) and as a full legacy fallback when managing an engine tagged `< v0.2.0` (or when `ORBIQ_CLIENT_CHUNK=1` is explicitly set).
- **4-voice LRU awareness:** Preserve natural script turn order in `text_to_dialogue` whenever `<= 4` distinct voices are used on a `v0.2.0+` engine (only grouping by voice when `> 4` distinct voices or on legacy `< v0.2.0` engines).
- **Engine version visibility & upgrade path:** Report the installed managed engine tag (`engine_tag`) in `Readiness`, `check_status`, and the Playground `EngineView`, and let `setup_engine` / `POST /api/setup` upgrade a managed engine to the latest GitHub release (`v0.2.0+`) when requested.
- **Strict 1-panel = 1-purpose MCP App architecture:** Eliminate `Root.vue`, eliminate the `[Studio | Voices | Voice lab]` tab bar, and build **four completely separate, self-contained single-file HTML bundles** under `internal/webui/widget/`:
  - `player.html` (`ui://orbiq/player.html`)
  - `composer.html` (`ui://orbiq/composer.html`)
  - `voices.html` (`ui://orbiq/voices.html`)
  - `clone.html` (`ui://orbiq/clone.html`)
- **Restrained, high-craft inline aesthetic:** Keep Orbiq's brand mark, crisp typography, clean glass/hairline borders, and Light/Dark host adaptation—while removing loud multi-color pill walls, heavy background mesh/grain noise, nested mini-studios, and oversized card heights.
- **Clean MCP tool surface:** Keep model-facing tool names backwards-compatible where helpful (`text_to_speech`, `text_to_dialogue`, `open_studio`, `search_voices`, `open_voice_lab`, `get_voice`, `voice_clone`, `list_models`, `check_status`, `setup_engine`, `get_history`, `play_audio`) while making every tool's UI attachment and scope unambiguous.

### Non-Goals
- **No Antigravity `aux_pane` / `global` sidebar entrypoints:** User explicitly chose pure **MCP inline** right inside the chat session.
- **No redesign of the standalone Web Playground (`web/src/`):** Keep the existing Playground (`SpeechView`, `VoicesView`, `HistoryView`, `EngineView`, 4 API-truthful sliders with `InfoTip`) intact, making only targeted additions in `EngineView.vue` for engine version & upgrade support.
- **No WebSocket/chunked PCM playback streaming into MCP iframes:** `orbiq-server` emits telemetry headers (`X-Orbiq-TTFA-Ms`, `X-Orbiq-RTF`, `X-Orbiq-Decode-Ms`) on buffered `wav` responses, and history stores complete WAVs; `internal/engine/client.go` continues requesting `response_format: "wav"` for reliable telemetry + archival.
- **No breaking removal of existing MCP tool names or sampling args:** AI clients and existing scripts calling `open_studio`, `open_voice_lab`, `search_voices`, `text_to_speech`, `text_to_dialogue`, or `play_audio` continue working without breakage.

### Anti-Goals (Failure Conditions Even If Technically Working)
- **Tab bars or cross-panel navigation links inside any inline MCP card** (e.g., no `[Studio | Voices | Voice lab]` switcher, no `"Open in studio"` / `"Browse voices"` / `"Clone a voice"` jump links inside another panel).
- **Sampling sliders, Seed inputs, or permanent 2-row rainbow tag walls inside the inline `Composer` panel.**
- **An inline `Voices` panel that embeds a text-generation box inside every voice row.**
- **Opening a visual panel when the LLM silently queries metadata** (`get_voice`, `check_status`, `list_models`, `get_history`).
- **Pre-chunking long VI/EN/Latin single-speaker text in Go against `orbiq-engine v0.2.0`**, which silently breaks rolling `[Reference 2]` prosody and `DecodeGuard`.

---

## 3. Approaches Considered

| Approach | Description | Trade-offs |
| --- | --- | --- |
| **A — 4 Independent Inline Panels (Selected)** | Split into 4 separate zero-tab HTML bundles (`player.html`, `composer.html`, `voices.html`, `clone.html`). Keep `Composer` strictly to Voice(s) + Script + compact Tag popover + Generate. Keep `get_voice`, `check_status`, `list_models`, `get_history` headless JSON/text. | Best balance: covers full core workflow (listen, compose, browse voices, clone) inline in chat with compact ~110–380 px cards and isolated bundles (`< 450 KB` raw / `< 140 KB` gzip each on the official `@modelcontextprotocol/ext-apps` SDK); zero tab clutter. |
| **B — Ultra-Minimal 3 Panels** | Same as A, but drop the interactive `Voice Clone` inline panel (cloning only via `voice_clone(file_path)` or Playground). | Smallest bundle set and avoids iframe mic permission issues, but forces users out of chat to clone a voice from upload/recording. |
| **C — Full 6-Panel Suite** | Same as A, plus dedicated inline cards for `Engine Status` (`check_status`/`setup_engine`) and `History` (`get_history`). | Visually rich for every tool, but clutters chat threads with UI cards when the LLM just checks status or history in the background. |

**User decision:** **Approach A** (pure MCP inline inside chat, 4 focused independent panels).

---

## 4. Architecture & Detailed Design

### 4.1 Engine `v0.2.0` Synchronization (`internal/engine`, `internal/app`, `internal/synth`)

#### A. Engine Version Awareness & Native Long-Form Routing
1. **Managed tag detection (`internal/app/app.go`):**
   - Add `EngineVersion string `json:"engine_version,omitempty"`` (the resolved managed directory tag such as `"v0.2.0"` or `"v0.1.0"`, or `""` for external/custom `EngineDir`) and `LatestEngineTag string `json:"latest_engine_tag,omitempty"`` (optional cached/on-demand check, never blocking `/api/status` on network failure!) to `app.Readiness`.
   - Expose helper `EngineSupportsNativeLongForm() bool` (derived from `Readiness` + `ORBIQ_CLIENT_CHUNK`):
     - If `os.Getenv("ORBIQ_CLIENT_CHUNK") == "1"` → `false` (force legacy Go chunker).
     - If managed `EngineVersion` parses as semver `< v0.2.0` (e.g., `v0.1.0`, `v0.1.1`) → `false` (keep Go `synth.Chunk()` so older binaries never hit the 512-frame truncation cap).
     - Otherwise (`v0.2.0+`, custom `ORBIQ_ENGINE_DIR`, or external `ORBIQ_URL`) → `true`. *(Our call: default external/custom engines to `v0.2.0+` native long-form with `ORBIQ_CLIENT_CHUNK=1` escape hatch, since `orbiq-server /health` uses ABI v1 with no version field.)*

2. **Synthesis pipeline (`internal/synth/service.go`):**
   - Add optional callback `NativeLongForm func() bool` on `synth.Service` (default `true` when nil, wired by `app.New()` to `a.EngineSupportsNativeLongForm`).
   - **Chunking (Hybrid CJK-Safe Routing — *our call*):**
     - `orbiq-engine v0.2.0`'s `TextChunker` splits on ASCII punctuation/whitespace without CJK (`。！？，、`) boundary or `2.4×` syllable weighting, which would risk 512-frame truncation on `Lan` (Chinese) and `Hana` (Japanese) presets.
     - Therefore, when `NativeLongForm()` is `true`: check `hasCJK(b.Text)` (`unicode.Han`, `Hiragana`, `Katakana`, `Hangul`).
       - If `!hasCJK(b.Text)` (Vietnamese, English, Spanish, French, German, etc.): do **not** call `Chunk(b.Text)`; send the full block (`chunks = []string{b.Text}`) directly to `client.Speech(...)` so `orbiq-engine v0.2.0`'s native `TextChunker` + `LongFormSynthesizer` + rolling `[Reference 2]` + `DecodeGuard` runs at full fidelity.
       - If `hasCJK(b.Text)`: keep Go `Chunk(b.Text)` so CJK presets (`Lan`, `Hana`) split cleanly on CJK punctuation and never truncate at 512 frames (without expanding scope into C++ `orbiq-engine` edits).
     - When `NativeLongForm()` is `false` (legacy `< v0.2.0` managed engine or `ORBIQ_CLIENT_CHUNK=1`): run Go `Chunk(b.Text)` for all blocks as before.
   - **4-Voice LRU `RefPrefixCache` turn ordering:**
     - Define `const engineRefCacheSlots = 4`.
     - Count distinct voices across `plans`.
     - When `NativeLongForm()` is `true` **and** `distinctVoices <= engineRefCacheSlots`: iterate `plans` in natural script order (zero forced reordering; all `<= 4` voices stay hot in the engine's 4-slot LRU `RefPrefixCache`, giving ~19× faster warm prefill while reporting intuitive sequential progress!).
     - When `NativeLongForm()` is `false` **or** `distinctVoices > engineRefCacheSlots`: keep existing `voiceOrder(..., s.warmVoice())` grouping to minimize cache evictions.
   - **Client HTTP timeout & cancellation:** Keep `client.Speech` context-cancellable with no artificial short timeout (a 2,000-char long-form block takes ~25–40 s at 3.2× RT on RTX 2060).
   - **Leading `[direction]` tag note:** `orbiq-engine v0.2.0`'s `LongFormSynthesizer` carries prosody across chunks via rolling `[Reference 2]` audio codes (~3.5 s tail) rather than duplicating `[direction]` strings; single-block delivery handles inline tags naturally.

3. **Engine upgrade support (`internal/app/app.go`, `internal/engine/release.go`, `internal/engine/supervisor.go`, `internal/api/api.go`, `internal/mcpserver/tools.go`):**
   - Add `LatestReleaseTag(ctx context.Context, repo string) (string, error)` in `internal/engine/release.go` (reusing `findRelease(ctx, repo, "")`).
   - **Engine directory semver selection:** When `c.EngineTag == ""` and `c.EngineDir == ""`, `a.EngineDir()` sorts installed `<data>/engine/<tag>` directories by descending semver (`v0.2.0` > `v0.1.1` > `v0.1.0`), falling back to mtime for non-semver folder names.
   - **Managed PID file for adopted `orbiq-server` cleanup (*our call*):** When `Supervisor.run()` starts a managed `orbiq-server`, persist `<data>/engine.pid` (`{"pid": <int>, "port": <int>, "binary": "<path>"}`) and remove it on clean exit. When `Supervisor.Start()` adopts an existing listener on `engine_port`, it checks `<data>/engine.pid` (matching port & live process) so `Stop()` can terminate our own previously spawned daemon process cleanly. If an unmanaged external process still holds `engine_port` after `Stop()` during an upgrade, fail fast with a clear actionable error (`"port <N> is still held by an unmanaged orbiq-server; stop it first"`) instead of silently re-adopting the old binary.
   - **Extend `app.RunSetupWithOptions(opts SetupOptions)`** (keeping `RunSetup()` as a zero-arg wrapper with `UpgradeEngine: false`):
     - **Pinned `engine_tag` behavior (*our call*):** When `opts.UpgradeEngine == true` and `c.EngineURL == ""` and `c.EngineDir == ""`: always query the latest release (`tag = ""`) rather than passing a stale pinned `c.EngineTag`. After `InstallEngine` succeeds, if `c.EngineTag != ""`, clear `EngineTag` back to `""` in `config.Store` so `a.EngineDir()` immediately activates the upgraded release. If the upgraded directory differs from the currently running engine, stop the old supervised engine cleanly (`a.Sup.Stop()`, verifying the port is released or returning the actionable error above) and restart on the new binary.
   - Expose `upgrade_engine` optional boolean on:
     - `POST /api/setup` (optional JSON body `{"upgrade_engine": true}`, empty body stays valid)
     - MCP tool `setup_engine` (`SetupInput{UpgradeEngine bool `json:"upgrade_engine,omitempty"`}`)
   - Add lightweight non-blocking endpoint `GET /api/engine/latest` (called asynchronously by `EngineView.vue`, never blocking `/api/status`) so the Playground's `EngineView` shows the installed version (`v0.1.0` / `v0.2.0`) and an **"Update to v0.2.0"** button whenever a newer release exists on GitHub.
   - Update MCP server `instructions` & tool descriptions in `internal/mcpserver/tools.go` to reflect `v0.2.0` (`~3× real time` on 6 GB GPU, native long-form synthesis with rolling prosody & anti-loop protection).

---

### 4.2 MCP Tool Catalog & Panel Mapping (`internal/mcpserver/`)

#### A. Four Independent UI Resources (`internal/mcpserver/apps.go`)
Remove `withView(bundle, view)` HTML mutation completely. Each UI resource serves its own dedicated, standalone single-file HTML bundle embedded in `internal/webui/widget/`:

| Resource URI | Embedded File | Resource Name | Bound Tool(s) | Permissions / Meta |
| --- | --- | --- | --- | --- |
| `ui://orbiq/player.html` | `widget/player.html` | `orbiq-player` | `text_to_speech`, `text_to_dialogue` | `prefersBorder: false` |
| `ui://orbiq/composer.html` | `widget/composer.html` | `orbiq-composer` | `open_studio` | `prefersBorder: false` |
| `ui://orbiq/voices.html` | `widget/voices.html` | `orbiq-voices` | `search_voices` | `prefersBorder: false` |
| `ui://orbiq/clone.html` | `widget/clone.html` | `orbiq-clone` | `open_voice_lab` | `prefersBorder: false`, `permissions: { microphone: {} }` |

*(Our call: keep `StudioURI = "ui://orbiq/composer.html"` or keep the URI `"ui://orbiq/composer.html"` and `"ui://orbiq/clone.html"` cleanly aligned with the 4 bundle filenames—no external client hardcodes internal `ui://` URIs because clients always discover them from tool `_meta.ui.resourceUri`. Keep tool names `open_studio` and `open_voice_lab` so existing prompts, plugin `suggestedPrompts`, and user habits stay backwards-compatible, while giving them crisp titles `"Speech composer"` and `"Voice clone"`.)*

#### B. Complete Tool Surface & Visibility

| Tool Name | Visibility | UI Panel | Role & Changes |
| --- | --- | --- | --- |
| `text_to_speech` | model + app | `player.html` | Generate single-speaker WAV; renders compact `Player`. |
| `text_to_dialogue` | model + app | `player.html` | Generate multi-speaker WAV; renders compact `Player`. |
| `open_studio` | model + app | `composer.html` | Open focused inline **Composer** (Voice + Script + Tags + Generate), optionally pre-filled with `text`/`voice`/`turns` and optional `SamplingInput` overrides (carried invisibly to `synthesize()` without rendering sliders!). |
| `search_voices` | model + app | `voices.html` | Browse/filter local voices in dedicated **Voices** panel; returns `voices` + `model` label in `structuredContent`. |
| `open_voice_lab` | model + app | `clone.html` | Open dedicated **Voice Clone** card (upload/record + transcript + create + quick audition). |
| `get_voice` | model + app | **None (detached!)** | Pure metadata + `ref_text` JSON lookup for the LLM—no longer pops up a redundant UI panel. |
| `voice_clone` | model + app | **None** | Headless zero-shot clone from local `.wav` `file_path` + `ref_text`. |
| `list_models` | model + app | **None** | Model catalog, active quant, tier, VRAM, engine version. |
| `check_status` | model + app | **None** | Engine state, installed engine tag, GPU/VRAM, queue length, playground URL. |
| `setup_engine` | model + app | **None** | Install missing engine/model/voices, or upgrade managed engine with `upgrade_engine: true`. |
| `get_history` | model + app | **None** | Recent generations JSON list for LLM. |
| `play_audio` | model + app | **None** | Play local WAV via system audio (kept for CLI/terminal MCP clients). |
| `get_audio_clip` | **app only** | — | Fetch base64 WAV + peaks for a `history_id`. `_meta: { ui: { visibility: ["app"] } }` (drop spurious `resourceUri`). |
| `get_voice_sample` | **app only** | — | Fetch base64 reference WAV + peaks for a `voice_id`. `_meta: { ui: { visibility: ["app"] } }` |
| `create_voice` | **app only** | — | Create voice from base64 WAV uploaded/recorded in `clone.html`. `_meta: { ui: { visibility: ["app"] } }` |

**Note on `open_studio` optional sampling pass-through:** If the LLM calls `open_studio` with optional sampling overrides (e.g. `temperature: 0.5`), `Composer` preserves them silently in memory and forwards them when the user clicks `Generate`—without rendering any sliders or settings drawer in the inline UI!

---

### 4.3 Visual Design System for Inline MCP Apps (`web/widget/ui.css`)

**Design principle:** *"Quiet studio instrument, not a mini marketing website."* Inside Antigravity or Claude Desktop chat bubbles, visual hierarchy comes from typography, alignment, crisp hairline borders, subtle elevation, and restrained Orbiq olive accent—never from heavy gradient washes or rainbow pill walls.

- **Card surface (`.w-card`):**
  - Clean neutral-warm frosted card (`background: var(--surface-solid)` with only a faint top-edge avocado tint `radial-gradient(60% 100% at 12% 0%, rgb(138 180 62 / 0.09), transparent 70%)` in Light and `rgb(154 196 74 / 0.08)` in Dark)—**remove** the full-card blotchy `var(--mesh)` and `var(--grain)` overlay from `.w-card` so inline chat cards feel razor-sharp and cohesive beside host messages!
  - Tight, consistent geometry: `border-radius: 14px`, `padding: 12px 14px`, `border: 1px solid var(--line)`, crisp `box-shadow: var(--orbiq-shadow-sm)`.
  - Host theming preserved: `applyDocumentTheme`, `applyHostFonts`, and `filterHostStyleVariables` (stripping colliding `--shadow-{sm,md,lg}` tokens) remain active via shared `web/widget/bridge.ts`.
- **Unified minimal header (`.w-head`):**
  - Single compact `24px`-tall row: `<BrandMark :size="16" />` + panel name (`Composer`, `Voices`, `Voice clone`; `Player` omits the header entirely and leads directly with the audio strip!) + optional muted right-aligned metadata (`Drama-3` or count `7`). **Zero tab bars.**
- **Restrained tag color palette (in `Composer` & `Player`):**
  - Keep inline syntax highlighting inside the script editor clean and legible with soft, low-saturation tints (never harsh neon):
    - `[direction]` → soft olive tint
    - `[sound]` → soft warm stone/sand tint
    - `<scope>` → soft slate tint
  - Tag picker chips use neutral `--surface-2` background with `1px solid var(--line)` and subtle category label headers (`Delivery`, `Sound`, `Scope`), NOT loud multi-colored pill backgrounds.

---

### 4.4 Detailed Layout of Each of the 4 Independent Inline Panels

#### Panel 1: `Player` (`web/widget/Player.vue` → `player.html`)
- **Purpose:** Instant, compact playback for `text_to_speech` and `text_to_dialogue`.
- **Target height:** ~100–170 px (compact), expanding only if user toggles full transcript.
- **Layout:**
  1. **Top metadata row (compact):** Overlapping `VoiceOrb`s (24 px, with monograms) + voice name(s) + muted tabular telemetry (`4.8 s · 3.2× · Drama-3`) + spacer + minimal ghost icon actions:
     - `Regenerate` icon button (re-runs same tool without seed, disables while busy)
     - `Open in Playground` link icon (opens `playground_url` via `app.openLink` when `openLinks` capability is present)
  2. **Main audio row:** Crisp circular Play/Pause button (36 px, `--btn-dark`) + interactive `Waveform` scrubber (34 px height) + tabular clock (`0:01 / 0:05`).
  3. **Transcript strip (subtle):**
     - Single-turn short text (`<= 140` chars): 1–2 muted lines with subtle tag highlights directly under the waveform.
     - Dialogue or long text: 2-line preview with quiet `"Show transcript (N turns)"` toggle button.
  4. **Removed:** Inline "Change voice" voice-picker drawer and footer text bloat.
  5. **States:** Clean loading shimmer/spinner during `waiting`/`generating` (showing incoming script preview immediately on `ontoolinput`), clear inline error row on failure/cancellation.

#### Panel 2: `Composer` (`web/widget/Composer.vue` → `composer.html`)
- **Purpose:** Fast, distraction-free inline script composer — **strictly Voice(s) + Script + Tags + Generate**.
- **Target height:** ~200–290 px resting; grows cleanly with auto-sizing textarea, inline `VoiceSelect`, `+ Tag` popover, or generated preview strip.
- **Layout:**
  1. **Minimal header:** `<BrandMark :size="16" />` + `Composer` + muted `modelLabel` (e.g. `Drama-3 · OQ2_M`).
  2. **Engine offline warning (only if `model && !model.ready`):** Compact single-line amber/red notice.
  3. **Speaker block list:**
     - Clean editor container (`border-radius: 12px`, `border: 1px solid var(--line)`, `--surface-2`).
     - Block header: compact `VoiceSelect` pill (`VoiceOrb` + voice name + chevron; opens inline searchable voice list on click) + `×` remove button (only when `blocks.length > 1`).
     - Auto-growing textarea overlaid on character-exact `highlight()` backdrop (`spellcheck="false"`, placeholder `"Write what you want to hear…"`), `Ctrl/Cmd+Enter` triggers `Generate`.
  4. **Single-row action toolbar:**
     - Left:
       - **`+ Tag`** toggle button (shown when model has `audio_tags`; opens a **compact inline tag drawer** directly below the toolbar with 3 tidy rows: *Delivery* [8 common tags], *Sound* [6 common tags], *Scope* [`<whisper>`, `<emphasis>`, `<soft>`, `<fast>`, `<slow>`], using quiet neutral chips—clicking a chip inserts at caret and keeps focus; clicking `+ Tag` again or `Esc` closes it!).
       - **`+ Speaker`** button (shown when model has `dialogue`; appends a new speaker block using the next unused voice).
     - Right:
       - Quiet char counter (`35 / 10,000`, turns red only when over limit).
       - Primary **`Generate`** button (`--btn-dark`, shows spinner while generating; label switches to `Generate dialogue` when `> 1` block).
  5. **Compact generated preview strip (appears ONLY after first generation):**
     - Single sleek row below toolbar: `MiniPlayer` (autoplay) + muted meta (`4.2 s · 3.3×`) + subtle **`Share`** button (only shown when host has `message` capability; sends take summary to chat).
     - If user generates multiple takes in one Composer card, keep up to 5 takes in memory and show a tiny inline switcher (`Take 2/2 ‹ ›`) instead of stacking 6 tall player cards vertically!
  6. **Explicitly removed from inline `Composer`:**
     - Tab bar (`Studio | Voices | Voice lab`).
     - Permanent 2-row colorful tag palette wall.
     - Settings button, 4 sampling sliders, `InfoTip`, Seed input, Random toggle, Reset button.
     - Footer links (`Browse voices · Clone a voice`).

#### Panel 3: `Voices` (`web/widget/Voices.vue` → `voices.html`)
- **Purpose:** Clean, standalone voice library browser & picker (`search_voices`).
- **Target height:** ~240–400 px (list container capped at `max-height: 310px` with smooth scroll so large voice libraries never blow past iframe bounds).
- **Layout:**
  1. **Minimal header:** `<BrandMark :size="16" />` + `Voices` + quiet count badge (`7`).
  2. **Search & language filter bar:**
     - Single compact row: pill search input (`Search by name, accent, mood…` + clear `×`) + horizontal wrapping language filter chips (`All`, `Vietnamese`, `English`, ...) when `> 1` language exists.
  3. **Voice list rows (tight, scannable):**
     - Each row displays:
       - Circular Play/Pause reference button layered cleanly on or directly beside the `VoiceOrb` (34 px with crisp monogram + pulsing halo while playing; lazy-fetches `get_voice_sample` on first click, single-stream playback via `claimPlayback`).
       - Voice name (600 weight) + muted language pill + `Selected` check badge (if picked) + 1-line truncated description.
       - Right-aligned compact **`Use`** button (gated on `message` / `updateModelContext` capability; calls `shareContext` + `say` to select the voice for the conversation).
     - Clicking the row body toggles a **compact read-only detail drawer** showing: tags (neutral chips), reference transcript (`ref_text` normalized NFC), and reference length (`8.2 s reference`).
  4. **Explicitly removed from inline `Voices`:**
     - Tab bar, `"Clone a voice"` header button, `"Open in studio"` button.
     - Inline `"Try a line"` textarea + Generate mini-studio inside every row.
     - Wide per-row waveform scrubber taking up half the row width (a crisp play/pause button with duration readout like `0:08` keeps rows compact and clean!).

#### Panel 4: `Voice Clone` (`web/widget/Clone.vue` → `clone.html`)
- **Purpose:** Focused single-purpose zero-shot voice cloning (`open_voice_lab`).
- **Target height:** ~280–380 px.
- **Layout:**
  1. **Minimal header:** `<BrandMark :size="16" />` + `Voice clone` + subtle hint (`5–15 s clean speech`).
  2. **Step 1 — Reference clip:**
     - Compact segmented switch: `Upload` | `Record`.
     - Upload: slim drag-and-drop / click zone (`WAV, MP3, M4A, OGG, FLAC — auto-trimmed & normalized`).
     - Record: clean sample reading prompt (updates by selected language) + Record/Stop button + live timer & level meter.
     - Once loaded: single compact preview row (`MiniPlayer` + duration badge with ok/warn color + `×` clear).
  3. **Step 2 — Metadata & Create:**
     - Compact 2-column row: `Name` input + `Language` select.
     - `Transcript` textarea (2 rows, exact words spoken in clip; auto-filled when recording).
     - Footer row: optional error text + right-aligned **`Create voice`** primary button.
  4. **Created confirmation state:**
     - Clean summary card (`VoiceOrb` + voice name + language + duration) + optional 1-row quick audition (`tryText` input + `Test` button → `MiniPlayer`) + **`Use in chat`** button (gated on `message` capability) + subtle `Clone another` reset button.
  5. **Explicitly removed from inline `Voice Clone`:**
     - Tab bar, `"Open in studio"` / `"Browse voices"` jump buttons, optional noisy Description field cluttering the inline form (keep Description optional or omit from inline form; Playground's `VoiceModal` keeps full Description + Tags editing). *(Our call: omit Description from inline `Clone.vue` to keep height minimal and form friction low; pass empty description to `create_voice`.)*

---

### 4.5 Build, Embedding & Dev Harness (`web/`, `internal/webui/`)

1. **Multi-entry single-file widget build:**
   - Replace single `web/player.html` + `web/widget/main.ts` + `web/widget/Root.vue` with four lean entry HTMLs under `web/widget/entries/` (or `web/widget-*.html` at `web/` root so Vite resolves clean output names directly into `internal/webui/widget/{player,composer,voices,clone}.html`):
     - `web/player.html` → `web/widget/entry-player.ts` → `Player.vue`
     - `web/composer.html` → `web/widget/entry-composer.ts` → `Composer.vue`
     - `web/voices.html` → `web/widget/entry-voices.ts` → `Voices.vue`
     - `web/clone.html` → `web/widget/entry-clone.ts` → `Clone.vue`
   - Add a tiny zero-dependency build script `web/scripts/build-widgets.mjs` (invoked by `npm run build:widget`) that runs `vite build --config vite.widget.config.ts` sequentially for each of the 4 entries via `WIDGET_ENTRY=player|composer|voices|clone`, emptying `internal/webui/widget/` cleanly first (and preserving `.keep`).
   - Delete retired `web/widget/Root.vue`, `web/widget/Studio.vue`, `web/widget/Lab.vue`, `web/widget/main.ts`.
   - Update `web/widget/bridge.ts`:
     - Remove `View` routing / `initialView()` / `data-view` dependence (each bundle IS its own view!).
     - Expose reactive `hostCaps` (`app.getHostCapabilities()` populated on `connect()`) so buttons like `Share`, `Use`, `Open in Playground` cleanly hide when a surface lacks `message`/`openLinks` (per `mcp-app-development` best practices!).
     - Keep `applyDocumentTheme`, `applyHostFonts`, `applyHostStyleVariables(filterHostStyleVariables(...))`, `call`, `voiceSample`, `generationAudio`, `synthesize`, `say`, `shareContext`, `claimPlayback`.
2. **Go embedding (`internal/webui/embed.go` & `cmd/orbiq-mcp/main.go`):**
   - Add `WidgetHTML(name string) []byte` and `Widgets() map[string][]byte` in `internal/webui/embed.go` reading `widget/{player,composer,voices,clone}.html` (keep `PlayerHTML()` delegating to `WidgetHTML("player")` for backwards compatibility).
   - Update `mcpserver.Options`:
     ```go
     type Options struct {
         Widgets    map[string][]byte // keys: "player", "composer", "voices", "clone"
         PlayerHTML []byte            // legacy fallback if Widgets is nil
     }
     ```
   - `cmd/orbiq-mcp/main.go` passes `mcpserver.Options{Widgets: webui.Widgets()}` in both `runServe` and `runStdio`.
3. **Dev harness (`web/dev/host.html` + `web/dev/host.ts`):**
   - Map each `?tool=` query to its own entry HTML (`/player.html`, `/composer.html`, `/voices.html`, `/clone.html`) so developers and browser QA can test all 4 standalone panels independently in Light and Dark modes!
4. **Update `tools/mcpcheck/main.go` & Bundle Budget (*our call*):**
   - Stay strictly on the official `@modelcontextprotocol/ext-apps` SDK (never hand-write the `postMessage` bridge, per MCP Apps spec compliance). Because `@modelcontextprotocol/ext-apps` (`zod/v4` + MCP protocol codecs, ~247 KB) + Vue 3 runtime (~78 KB) establishes a ~325 KB raw baseline per standalone single-file HTML (~100 KB gzip), each independent panel bundle must stay **< 450 KB raw** (and **< 140 KB gzipped**), well under Antigravity's 10 MiB resource limit and ensuring zero cross-view/Playground code leakage (`Slider`, `InfoTip`, `Root`, sibling panels).
   - `tools/mcpcheck/main.go` verifies all 4 `ui://orbiq/{player,composer,voices,clone}.html` resources load non-empty `text/html;profile=mcp-app` HTML under `450 KB` raw each.

---

### 4.6 What Is Left to the Builder

- Exact CSS spacing, icon choices, micro-animations, and keyboard focus styling inside the 4 inline panels (adhering to the height budgets, restrained surface/tag rules, and Light/Dark contrast).
- Exact helper factoring for semver tag comparison (`v0.2.0` > `v0.1.1` > `v0.1.0`) in `internal/engine` or `internal/app`.
- Exact unit test fixtures for `synth.Service` (native long-form single call vs legacy chunked fallback, `<= 4` vs `> 4` voice dialogue turn ordering), `mcpserver` (4 distinct UI resources, detached `get_voice`, app-only metadata without `resourceUri`, `open_studio` sampling pass-through), and `widget` (`bridge` host capabilities + `hostStyles` filter).
- Exact copy refinements for `EngineView.vue` update banner and `README.md` tool/panel docs.

---

## 5. Verification Plan

1. **Go unit & integration tests:**
   - `go vet ./...` and `go test -count=1 ./...` covering:
     - `internal/synth`: native v0.2.0 sends full single-speaker block without Go pre-chunking; legacy `< v0.2.0` / `ORBIQ_CLIENT_CHUNK=1` still chunks via `Chunk()`; dialogue `<= 4` distinct voices keeps script order; `> 4` voices groups by voice.
     - `internal/engine` / `internal/app`: semver tag selection prefers `v0.2.0` over `v0.1.0`; `UpgradeEngine: true` invokes `InstallEngine` even when an older tag is present.
     - `internal/mcpserver`: registers 4 distinct `ui://` resources (`player`, `composer`, `voices`, `clone`), binds exact tools, `get_voice` has NO `ui.resourceUri`, app-only tools have `visibility: ["app"]` with no `resourceUri`.
2. **Frontend & Widget build + size verification:**
   - `node --test` unit suite (`orb`, `sampling`, `hostStyles`, `bridge`/capability helpers).
   - `vue-tsc --noEmit` + `npm run build` producing Playground (`internal/webui/dist/`) + 4 standalone widget HTMLs (`internal/webui/widget/{player,composer,voices,clone}.html`), verifying each widget HTML is **< 450 KB raw** (`< 140 KB` gzipped) and zero `Root.vue`/tab-bar strings remain.
3. **Browser Visual & Interactive QA (`web/dev/host.html` + Playground):**
   - Inspect all 4 standalone MCP inline panels in Light & Dark modes (`player`, `composer`, `voices`, `clone`): confirm zero tab bars, compact heights, `+ Tag` popover behavior in `Composer`, reference audio play + `Use` in `Voices`, upload/record form in `Clone`, and Playground `EngineView` version display.
4. **End-to-end binary & `mcpcheck` verification:**
   - `./scripts/build.ps1` produces `bin/orbiq-mcp.exe` cleanly; `go run ./tools/mcpcheck` verifies all 4 `ui://` resources and tool metadata.
