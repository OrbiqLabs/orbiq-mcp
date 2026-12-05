# Orbiq Playground Design System, Brand Identity & API-Accurate Controls

Date: 2026-12-05
Status: Draft (awaiting user approval)
Repo: `orbiq-mcp` (paired with `orbiq-engine` runtime & `promo` brand identity)

## 1. Intent & Why

`orbiq-mcp` already has a solid Go daemon, REST/SSE API, MCP server, and Vue 3 frontend (`web/src` playground + `web/widget` single-file MCP App views), but the current UI undermines product credibility in three ways:

1. **Fake brand identity & muddy visual surfaces:** The Orbiq logo is rendered as a generic CSS green gradient dot in the Playground sidebar, browser favicon, and MCP App header, even though official Orbiq Light/Dark wordmarks and the orbital O/Q mark already exist (`E:\Orbiq\orbiq-engine\assets\` and `E:\Orbiq\promo\public\logo-mark.png`). Double-layered SVG grain plus muted yellow-apricot backgrounds make frosted cards look muddy instead of the crisp, airy milky-avocado glass look of Orbiq's brand, and mixing `Newsreader` serif with `Be Vietnam Pro` clashes with the geometric brand wordmark and modern ElevenLabs-style studio feel.
2. **Parameter controls lack real tooltips and diverge from `orbiq-engine`:** The sliders in `SpeechView.vue` rely on bare browser `title` attributes (no interactive tooltips), mix invented labels (`Expressiveness`, `Variety`) with raw API names (`Top-k`, `Repetition penalty`), hardcode Drama-3 limits directly in Vue instead of reading from `internal/models`, and expose ranges/defaults that conflict with actual CUDA kernel and Drama-3 `OQ2_M` behavior (e.g., silent `seed=0 -> 42` remap, greedy silence-loop risk at `temperature=0` or `top_k=1`, `top_k` capped at 100 despite the 256-entry GPU bitonic kernel, `repetition_penalty` scope on semantic tokens only while RAS runs automatically).
3. **Foundational UI bugs & Playground/MCP App disconnect:** Panels vanish at `<= 980px` with no drawer fallback, popovers clip inside scroll containers, `Waveform.vue` leaks observers, `VoicesView` hides play controls and overlaps audio with `PlayerBar`, `HistoryList` deletes without confirmation and hides "Load into editor" in compact mode, and MCP App tab switches wipe unsaved Studio scripts and takes.

This work upgrades the design system, authentic branding, model-driven API controls with interactive tooltips, and core UX reliability across both the Web Playground and MCP App views without bloating the single Go binary or adding heavy UI dependencies.

## 2. Goals, Non-Goals & Anti-Goals

### Goals
- Replace every synthetic green dot/orb placeholder with official Orbiq Light/Dark brand assets and orbital mark across Playground, favicon, and MCP App views.
- Align visual tokens (`tokens.css`, `app.css`, `widget/ui.css`) with Orbiq's crisp milky-avocado mesh-gradient and clean frosted-glass language in both Light and Dark themes, using pure `Be Vietnam Pro` typography.
- Make `internal/models` the single source of truth for per-model sampling parameter schemas (API key, range, step, default, tested sweet-spot corridor, caution thresholds, summary, and engine behavior notes) and expose them to both `/api/status` and MCP App views.
- Rebuild `Slider.vue` with an accessible interactive tooltip component (`InfoTip.vue`), visual sweet-spot band, default tick, and dynamic caution indicators, used consistently in both Playground (`SpeechView.vue`) and MCP App (`Studio.vue`).
- Fix foundational UX/technical defects (`Popover` teleportation, responsive Settings/History drawer, `Waveform` observer cleanup, offline banner, accessible Examples, audio playback lock, History delete confirm & compact reuse, Engine `.select` fix, SSE job race guard, and MCP App `<KeepAlive>` tab persistence + host theme integration).

### Non-Goals (explicitly out of scope for Approach A)
- Adding brand-new feature pages or large workflow additions (e.g., inline "Try a line" auditioning inside Playground `VoicesView`, waveform cards redesign in `VoicesView`, `PlayerBar` volume/±5s/metadata overhaul, History multi-facet filters, Engine Restart / Quant / CUDA device selectors, Antigravity `aux_pane`/`global` entrypoints, or cURL/MCP snippet copy buttons). Those belong to a future phase if desired.
- Introducing external UI component libraries (Tailwind, PrimeVue, Element, etc.) or changing the Go single-binary `embed.FS` / Vite single-file MCP widget build architecture.
- Translating the UI chrome out of English (English UI remains standard for the open-source repo, with full Vietnamese typography & voice/sample support).

### Anti-Goals (what would make this a failure even if tests pass)
- Hand-tracing an inaccurate SVG logo that looks visibly off-brand compared to the official assets.
- Showing misleading parameter bounds or sending values (`temperature: 0`, `seed: 0`) that the Go daemon or C++ engine silently rewrites to different numbers.
- Clipping tooltips or popovers inside scroll containers or inside fixed-height MCP App iframes.
- Bloating the single-file MCP App bundle (`internal/webui/widget/player.html`) by embedding uncompressed multi-hundred-KB PNGs.

## 3. Constraints

- **Stack:** Go 1.25+, Vue 3.5 + Vite 8 + TypeScript, zero third-party UI kits, embedded via `go:embed` (`internal/webui/dist` and `internal/webui/widget/player.html`).
- **Build pipeline:** `npm run build` in `web/` runs `vue-tsc --noEmit && vite build && vite build --config vite.widget.config.ts`, followed by `go vet ./...`, `go test ./...`, and `go build`.
- **Single-file MCP App CSP:** `player.html` must remain completely self-contained (zero external network requests; assets inlined cleanly within a lean footprint, keeping `player.html` well under 1 MiB).
- **Backwards API compatibility:** Existing REST `/api/*` endpoints and MCP tools (`text_to_speech`, `text_to_dialogue`, `open_studio`, etc.) must remain backwards-compatible for existing clients. Adding fields like `sampling` on `models.Spec` and `viewModel` is strictly additive.
- **Engine ground truth (`orbiq-engine`):**
  - `orbiq_tts_params_default` (`c_api.cpp`): `temperature=0.7`, `top_p=0.8`, `top_k=30`, `repetition_penalty=1.1`, `max_audio_frames=512`, `seed=42`.
  - `drama3_runner.cpp`: `seed == 0` is remapped to `42`; `temperature`, `top_p`, `top_k` feed both Semantic LM and 13-layer Codebook-MTP (`drama3_mtp.cpp`); `repetition_penalty` applies ONLY to Semantic tokens over a 32-frame (~1.5 s) sliding window (EOS exempt, MTP unaffected); RAS (`ras_window=16`, `ras_max_repeats=1`, `ras_temp=max(temp, 0.9)`) is always active on Semantic tokens.
  - `ops_norm_rope_sample.cu`: `temperature <= 1e-5` or `top_k == 1` triggers greedy argmax (known to cause silence loops on Drama-3 per `BENCHMARKS.md`); exact GPU bitonic Top-K supports `K <= 256`; `rep_penalty <= 1.0001` disables repetition penalty; `top_p >= 1.0` disables nucleus truncation.
  - `internal/synth/service.go`: currently resets `p.Temperature <= 0` to default `0.7` and `p.TopK <= 0` to default `30`.

## 4. Approaches Considered

1. **Approach A — Design System, Authentic Brand, Model-Driven API Controls & Foundational Fixes (Chosen):** Keep the lean Vue 3 + Vite + vanilla CSS architecture and existing screen flows, while thoroughly overhauling visual identity (real Orbiq logos, clean milky-avocado glass, pure `Be Vietnam Pro`, monogrammed voice avatars), making sampling controls model-driven and API-accurate with rich interactive tooltips, and fixing core UX/layout/memory bugs across Playground and MCP App views. Best balance of visual elevation, engineering truthfulness, and contained blast radius.
2. **Approach B — Full Studio Feature Overhaul + Deep MCP App Entrypoints:** Everything in A plus new features across every page (Voices waveform cards + inline audition, PlayerBar volume/±5s/metadata, History multi-filters, Engine restart/quant/CUDA selectors, Antigravity `aux_pane`/`global` entrypoints). Higher polish ceiling, but substantially larger scope and multi-phase backend/frontend changes.
3. **Approach C — Minimal Patch (Logo + Slider Tooltips + Critical Bugs Only):** Swap logo and add tooltips without refreshing tokens, typography, surfaces, or secondary UX polish. Fastest, but leaves Playground looking muddy and disjointed from Orbiq's brand.

The user selected **Approach A**.

## 5. Detailed Design

### 5.1 Authentic Brand Assets & Placement

Copy and optimize official Orbiq assets into `web/src/assets/` (committed in git so builds never depend on sibling directories outside `orbiq-mcp`):

| Asset file | Source | Target size / budget | Where used |
|---|---|---|---|
| `web/src/assets/orbiq-logo-light.png` | `E:\Orbiq\orbiq-engine\assets\orbiq-logo-light.png` | Resize to `360×111` (3× retina for ~120px display), PNG/WebP ≤ 15 KB | Playground `Sidebar.vue` in Light mode |
| `web/src/assets/orbiq-logo-dark.png` | `E:\Orbiq\orbiq-engine\assets\orbiq-logo-dark.png` | Resize to `360×111`, ≤ 15 KB | Playground `Sidebar.vue` in Dark mode |
| `web/src/assets/orbiq-mark.png` | `E:\Orbiq\promo\public\logo-mark.png` | Resize to `96×82` (3× retina for 24–32px display), ≤ 6 KB | Playground collapsed sidebar (`<= 860px`), `index.html` favicon (via `web/public/favicon.png` or Vite asset), `SpeechView.vue` Model card badge, MCP App `Root.vue` brand header |

Create a tiny shared component `web/src/components/BrandMark.vue`:
- Props: `variant?: 'lockup' | 'mark'` (default `'mark'`), `height?: number` (default `24`), `theme?: 'light' | 'dark' | 'auto'` (default `'auto'`, reacting to `document.documentElement.dataset.theme` via CSS `[data-theme='dark']` toggling or prop so it works identically in both Playground and MCP App widget without importing `store.ts`!).
- Specifically: for `lockup`, render both `<img class="light-only">` and `<img class="dark-only">` (or swap via CSS visibility on `:root[data-theme='dark']`) so theme switching is zero-flicker and works in both Playground and standalone widget contexts.
- Replace fake dots everywhere:
  - `Sidebar.vue`: `<BrandMark variant="lockup" :height="24" />` + subtle `Studio` tag (in expanded sidebar); `<BrandMark variant="mark" :height="26" />` when collapsed (`<= 860px`).
  - `index.html`: `<link rel="icon" type="image/png" href="/favicon.png" />` (sourced from `orbiq-mark.png` at `64×64` padded square) instead of the inline green-circle SVG.
  - `web/widget/Root.vue`: `<BrandMark variant="mark" :height="18" />` + bold geometric `ORBIQ` label (`letter-spacing: 0.04em`) replacing `<span class="dot">`.
  - `SpeechView.vue` Model card: replace `.model-orb` with a frosted rounded badge containing `<BrandMark variant="mark" :height="20" />` (or `Icon name="engine"` if non-Orbiq-branded, though all models run on Orbiq Engine so `BrandMark` fits cleanly).
  - `EngineView.vue` status hero: replace `.big-dot` 44px marble with a clean 44×44 frosted glass status ring (`status-badge`) showing a crisp icon (`check`, `refresh` spinning, `power`, `alert`) tinted by state (`--ok`, `--warn`, `--danger`, `--ink-3`).

### 5.2 Milky-Avocado Glass Design System & Typography

Update `web/src/styles/tokens.css`, `web/src/styles/app.css`, `web/src/main.ts`, and `web/widget/ui.css`:

1. **Typography — Pure `Be Vietnam Pro` in Playground, Host-Matched Lean Typography in MCP Widget *(Builder/Designer call)*:**
   - Remove `@fontsource/newsreader` imports from `web/src/main.ts` and `web/package.json`.
   - In the **Web Playground (`web/src/main.ts`)**, load `@fontsource/be-vietnam-pro/{300,400,500,600,700}.css` (adding `300` for refined large editorial headings matching `promo`, and `700` for crisp badges/wordmarks).
   - In the **MCP App widget (`web/widget/main.ts` -> `player.html`)**, intentionally do **not** inline `@fontsource/be-vietnam-pro` font binaries (which would add ~500–600 KB and threaten the `< 1 MiB` single-file budget). Instead, keep `player.html` lean (~380–420 KB) by letting the host provide widget typography via `applyHostFonts` and `--font-sans` / `--font-mono`, falling back to `system-ui, sans-serif`.
   - Update `.page-title`, `Modal.vue` header, `EngineView.vue` section headings, and `.script` reading prompts to use `var(--font-sans)` with clean geometric hierarchy:
     - `.page-title`: `font-family: var(--font-sans); font-size: 26px; font-weight: 500; letter-spacing: -0.025em; line-height: 1.15;`
     - Remove `.serif` class usage across Playground and MCP Widget (and drop `--font-serif` from `tokens.css`) so no stray Georgia/Times fallback appears anywhere.
   - **Host CSS variable isolation in `web/widget/bridge.ts` *(Builder/Designer call)*:** `@modelcontextprotocol/ext-apps`'s `applyHostStyleVariables` writes inline CSS vars onto `:root`, where `--shadow-sm`, `--shadow-md`, and `--shadow-lg` collide with Orbiq's elevation tokens. Rename Orbiq's internal shadow tokens to `--orbiq-shadow-sm`, `--orbiq-shadow-md`, `--orbiq-shadow-lg` (or filter colliding `--shadow-*` keys before calling `applyHostStyleVariables`) so Orbiq's avocado glass depth and surfaces remain authoritative while host `--font-sans`, `--font-mono`, and `applyDocumentTheme(ctx.theme)` apply cleanly.
2. **Light Mode Palette & Backdrop (aligned with `promo/src/ui.tsx`):**
   - Base `--bg: #f3f6e9` (bright milky-avocado instead of muddy `#eceee0`).
   - Refined `--mesh`: airy layered avocado & cream-white glows (`rgba(186,212,142,0.72)`, `rgba(214,230,178,0.82)`, `rgba(160,196,116,0.52)`, `rgba(255,255,250,0.65)`) — removing muddy orange/brown patches.
   - **Single subtle grain layer:** Keep one fine noise overlay on `.backdrop::after` at low opacity (`0.22`, monochrome `feColorMatrix type="saturate" values="0"`), and **remove `background-image: var(--grain-fine)` from `.matte`** so glass panels look crystal-clear instead of doubly speckled.
   - **Crisp frosted glass `.matte`:**
     - Light: `background: linear-gradient(145deg, rgb(255 255 252 / 0.78), rgb(252 253 247 / 0.62)); border: 1px solid rgb(255 255 255 / 0.78); box-shadow: 0 12px 32px -16px rgb(42 66 18 / 0.14), 0 1px 2px rgb(42 66 18 / 0.05), inset 0 1px 0 rgb(255 255 255 / 0.9); backdrop-filter: blur(24px) saturate(1.25);`
     - Outer hairline definition on white-ish cards via subtle outer ring `0 0 0 1px rgb(34 52 16 / 0.06)` combined in `box-shadow` so glass cards never dissolve into light mesh patches.
3. **Dark Mode Palette (`:root[data-theme='dark']`):**
   - Deep organic olive-charcoal `--bg: #0f140a`, clean dark glass `--surface: linear-gradient(145deg, rgb(32 40 22 / 0.76), rgb(22 28 15 / 0.68))`, crisp inner top highlight `inset 0 1px 0 rgb(226 240 190 / 0.08)`, balanced avocado mesh glow at restrained opacity, and high-contrast ink (`#eef2e2`, `#b6bfa0`, `#858f71`).
4. **Upgraded `VoiceOrb.vue` (Identifiable Voice Avatars):**
   - Keep optional `name?: string` prop on `VoiceOrb.vue` (`<VoiceOrb :id="v.voice_id" :name="v.name" :size="38" :playing="..." />`).
   - Render crisp centered initials (first letter of first word, or 2 letters if multi-word e.g. `VN` / single uppercase letter `S`, `B`, `M`, `L`, `H`) in high-contrast white/dark text with subtle text shadow whenever `name` is provided and `size >= 22`. (Falls back cleanly to the textured orb when `name` is omitted or `size < 22`.)
   - Keep deterministic palette from `orb.ts` tuned to fresher botanical/sage/avocado/slate/terracotta tones so different voices are visually distinct without looking muddy.
   - Upgrade `.playing` state to show a subtle pulsing outer ring halo (inspired by `SpeakingMark` in `promo/src/ui.tsx`) instead of blurry scale-saturate wobble.
   - Pass `:name` from all callers (`VoicesView.vue`, `VoicePicker.vue`, `HistoryList.vue`, `PlayerBar.vue`, `widget/Player.vue`, `widget/Voices.vue`, `widget/Studio.vue`, `widget/Lab.vue`, `widget/VoiceSelect.vue`).

### 5.3 Model-Driven API Parameter Schema & Tooltip-Rich Sliders

#### A. Go Model Catalog (`internal/models/models.go`)

Add structured sampling metadata to `models.Spec`:

```go
// ParamSpec describes one sampling knob exposed by a model's inference API.
type ParamSpec struct {
	Key             string   `json:"key"`                       // exact API field: "temperature", "top_p", "top_k", "repetition_penalty"
	Label           string   `json:"label"`                     // display label: "Temperature", "Top-p", "Top-k", "Repetition penalty"
	Min             float64  `json:"min"`
	Max             float64  `json:"max"`
	Step            float64  `json:"step"`
	Default         float64  `json:"default"`
	Digits          int      `json:"digits"`
	RecommendedMin  float64  `json:"recommended_min"`
	RecommendedMax  float64  `json:"recommended_max"`
	LeftLabel       string   `json:"left_label,omitempty"`
	RightLabel      string   `json:"right_label,omitempty"`
	Summary         string   `json:"summary"`                   // plain-language vocal effect
	EngineNote      string   `json:"engine_note"`               // model/kernel-specific truth
	CautionLow      *float64 `json:"caution_low,omitempty"`     // value <= caution_low triggers warning
	CautionLowText  string   `json:"caution_low_text,omitempty"`
	CautionHigh     *float64 `json:"caution_high,omitempty"`    // value >= caution_high triggers warning
	CautionHighText string   `json:"caution_high_text,omitempty"`
}

// SamplingSpec is the model's sampling schema + seed contract.
type SamplingSpec struct {
	Params   []ParamSpec `json:"params"`
	SeedMin  uint64      `json:"seed_min"`  // 1 for Drama-3 (0 is remapped to 42 by engine)
	SeedNote string      `json:"seed_note"` // tooltip explanation of determinism & seed=0 caveat
}
```

Add `Sampling SamplingSpec `json:"sampling"`` to `models.Spec` and populate Drama-3 with the exact engine-verified values:

| `key` | `label` | `min`..`max` (`step`) | `default` | `recommended` | Caution zone(s) | Engine truth (`engine_note`) |
|---|---|---|---|---|---|---|
| `temperature` | `Temperature` | `0.05`..`1.20` (`0.05`) | `0.70` | `0.50`..`0.85` | `<= 0.15`: Near-greedy decoding on Drama-3 risks silence loops and flat delivery.<br>`>= 1.05`: Above 1.0 on 2-bit `OQ2_M` increases artifacts and pronunciation drift. | Scales both the Semantic LM head and the 13-layer Codebook-MTP predictor. C API default is 0.7; Orbiq benchmarks use 0.5 for crisp, stable reads. |
| `top_p` | `Top-p` | `0.10`..`1.00` (`0.05`) | `0.80` | `0.70`..`0.90` | `<= 0.35`: Very narrow nucleus reduces vocal naturalness and can cause repetitive cadence. | Applied to both semantic tokens and residual MTP codebooks. Set to 1.0 to disable nucleus truncation. |
| `top_k` | `Top-k` | `1`..`256` (`1`, `digits: 0`) | `30` | `20`..`60` | `<= 1`: `top_k = 1` forces greedy argmax (same silence-loop risk as `temperature = 0`). | Orbiq's CUDA kernel runs exact GPU bitonic Top-K up to 256 across both semantic and residual codebook steps. |
| `repetition_penalty` | `Repetition penalty` | `1.00`..`1.35` (`0.01`) | `1.10` | `1.05`..`1.15` | `>= 1.25`: High penalty can clip held vowels or cause rushed, choppy syllables. | Applied only to semantic tokens over a 32-frame (~1.5 s) window (EOS exempt; not applied to residual MTP codebooks). 1.0 disables it. Orbiq also runs automatic RAS (16-frame window). |

And `SeedMin: 1`, `SeedNote: "Reproducible GPU RNG for both semantic and acoustic streams. Same voice, text, params, and seed produce identical takes. Engine maps 0 to 42; use >= 1."`

- Expose `Sampling` automatically via `Readiness.Model` in `/api/status`, AND add `Sampling *models.SamplingSpec `json:"sampling,omitempty"`` to `viewModel` in `internal/mcpserver/apps.go` so MCP App `Studio.vue` receives the exact same schema.
- Update MCP tool parameter descriptions in `internal/mcpserver/tools.go` (`SamplingInput`) to align documented ranges (`temperature: 0.05-1.2`, `top_k: 1-256`, `repetition_penalty: 1.0-1.35`, `seed >= 1`) while keeping existing backend clamps generous (`0.05..1.5`, `1..500`, `0.8..2.0`) so existing external callers never break.
- Check `internal/synth/service.go`: `Validate()` currently treats `p.Temperature <= 0` as unset (resetting to `0.7`) and `p.TopK <= 0` as unset (resetting to `30`). Since UI `temperature.min = 0.05` and `top_k.min = 1`, Playground will never send `0` and trigger silent fallback. For `seed`: when `!r.RandomSeed && p.Seed == 0`, keep engine behavior explicit (`seed` input enforces `min="1"` and coerces `< 1` to `42` or `1` on blur). Add unit tests in `internal/models/models_test.go` verifying `Sampling` schema invariants (`min <= recommended_min <= default <= recommended_max <= max`, `step > 0`, `seed_min >= 1`).

#### B. Interactive Tooltip (`web/src/components/InfoTip.vue`) & Rebuilt Slider (`web/src/components/Slider.vue`)

1. **`InfoTip.vue`** (shared by Playground and MCP App widget):
   - Trigger: compact 18×18 subtle circular `?` icon button (`aria-label="More info"`, `aria-expanded`, `aria-controls` / `aria-describedby`).
   - Two explicit interaction & layout modes *(Builder/Designer call)*:
     - **`mode = 'float'` (default — Playground):** Floating frosted popover (`max-width: 280px`) rendered via `<Teleport to="body">`, positioned from `trigger.getBoundingClientRect()` with automatic viewport clamping (flips left/right and top/bottom). Opens on hover (120 ms hover-intent buffer so the cursor can move onto the popover), keyboard `focus-visible`, or click/tap toggle; closes on `Escape`, outside click, or pointer leave/blur.
     - **`mode = 'inline'` (MCP App `Studio.vue`):** Explicit **click / tap / `Enter` / `Space` disclosure toggle** (no hover auto-open, avoiding layout shifts and iframe resize loops inside `autoResize: true` chat frames). Renders as a compact in-flow note card directly below the parameter header, guaranteeing zero iframe clipping.
   - Content structure (via slot or structured props):
     - Header row: display label + monospace API field badge (e.g. `temperature`)
     - Plain-language summary
     - Highlighted sweet-spot pill (e.g., `Recommended: 0.50 – 0.85`)
     - Subtle divider + `Engine` technical note (exact Drama-3 / CUDA behavior)
     - Optional dynamic caution banner (amber) when the current value enters a caution zone.
2. **`Slider.vue`** (shared by Playground `SpeechView.vue` and MCP App `Studio.vue`):
   - Accepts a `ParamSpec` (or individual props with fallback) and `modelValue: number` + `tipMode?: 'float' | 'inline'`.
   - Visual enhancements:
     - Header row: Label + `<InfoTip>` trigger + optional `reset` text button (when differing from `default` by `> step/2`) + right-aligned tabular numeric pill (shows amber caution tint & small alert dot when inside `caution_low` or `caution_high`).
     - Custom slider track showing:
       1. Subtle tinted **sweet-spot corridor band** spanning `[recommended_min, recommended_max]` inside the track.
       2. Tiny crisp **default tick marker** at `default`.
       3. Active fill bar up to current value (tinted `--primary` in normal/sweet range, `--warn` when in a caution zone).
     - Footer row: `left_label` / `right_label` (plus subtle concise caution line right beneath the slider if the user actively drags into a caution zone, so warnings are visible immediately without even opening the tooltip!).
   - Frontend fallback schema (`web/src/lib/sampling.ts`): exports `FALLBACK_SAMPLING` matching Drama-3 so the UI renders smoothly even before `/api/status` resolves, then switches seamlessly to `currentModel()?.sampling`.
   - Also normalize loaded `localStorage` draft params in `store.ts` only if out of hard `[min, max]` bounds (so an old draft with `temperature: 1.4` clamps cleanly to `1.2` rather than breaking the slider track).

### 5.4 Foundational UX & Technical Bug Fixes (Playground + MCP App Widget)

| Area | Current bug / gap | Fix in Approach A |
|---|---|---|
| **`Popover.vue`** | Positioned `absolute` inside `.blocks.scroll` (`overflow: auto`), clipping `VoicePicker` dropdowns. | `<Teleport to="body">` with `position: fixed`, calculated from trigger rect, flipping above/below and clamping horizontally, updating/closing on ancestor scroll or window resize. |
| **`SpeechView.vue` responsive (`<= 980px`)** | `.panel { display: none }` hides Settings and History completely on narrow/split screens. | Add compact `Settings` and `History` toggle buttons in the editor header (visible `<= 980px`) that open `.panel` as a frosted slide-over drawer with backdrop scrim and `Escape` close. |
| **`SpeechView.vue` offline & Examples** | Daemon offline shows no banner (just disabled button); `Examples` are hidden forever on first run because `store.ts` pre-populates a draft. | Add an explicit `Daemon offline` banner when `!store.connected`; add a compact `Examples` popover menu button in the editor footer/header (always available, plus keep the empty-state quick row when editor is cleared). |
| **`SpeechView.vue` Settings cleanup** | `Speakers` chips duplicate voices and aren't clickable; Model card isn't clickable; `Dice` button stays active while `Random` toggle is ON; `seed` allows `0`. | Deduplicate active speakers with `<VoiceOrb :name>`, making each chip a button that scrolls to and focuses the first `SpeakerBlock` using that voice (closing the `<= 980px` drawer if open) *(Builder/Designer call)*; wrap Model card in `<RouterLink to="/engine">`; disable `Dice` when `randomSeed` is true; enforce `seed >= 1` + attach `<InfoTip>` for Seed; show clearer Generate progress bar (high-contrast progress fill/strip). |
| **`store.ts` & Go SSE job correlation** | `store.ts` cannot distinguish its own queued job from concurrent MCP client jobs because `POST /api/tts` blocks until completion and `synth.JobUpdate` carries no client correlation ID (`dequeue` also re-emits `queued` for waiting jobs). | Add an additive, optional `client_job_id` (`json:"client_job_id,omitempty"`) to `synth.Request` and `synth.JobUpdate` in `internal/synth/service.go` *(Builder/Designer call)*. Playground generates a per-click `client_job_id` and `store.ts` matches SSE `job` events strictly by `u.client_job_id === activeClientJobId`, preventing concurrent MCP jobs from hijacking Playground progress while staying 100% backwards-compatible. |
| **`Waveform.vue` memory leak** | `MutationObserver` and `matchMedia` listener created in `onMounted` are never cleaned up. | Keep references (`mo`, `mq`) and call `mo.disconnect()` and `mq.removeEventListener('change', schedule)` in `onBeforeUnmount`. |
| **`Sidebar.vue`** | Duplicate `min-height: 0;`; collapsed rail (`<= 860px`) hides all engine status. | Clean duplicate CSS; show a compact clickable engine status dot indicator at the bottom of the collapsed rail linking to `/engine`. |
| **`VoicesView.vue` & `PlayerBar.vue` audio** | Play button hidden (`opacity: 0`) until orb hover; clicking preview plays on top of `PlayerBar`; redundant `if/else if` in `use()`; no empty-search message. | Show a clean persistent subtle play/pause pill/badge on the orb; add a tiny shared `claimPlayback(el)` helper in `store.ts` (mirroring `widget/bridge.ts`) used by both `PlayerBar` and `VoicesView` (and `VoiceModal`) so only one audio plays at a time; simplify `use()` and add a clean empty-search state. |
| **`HistoryList.vue`** | Instant delete without confirm; compact mode hides `Load into editor`; row actions hidden at `opacity: 0`. | Add 2-click delete confirmation (3 s timeout, matching `VoicesView`); keep `Load into editor` button visible in compact mode too; show row actions at subtle resting opacity (`0.65`, `1` on hover/active) for clear discoverability. |
| **`EngineView.vue`** | `<select v-model="cfg.model" class="input">` missing `.select` styling. | Change to `class="select"` and align status hero with clean glass badge. |
| **`web/widget/Root.vue` & `bridge.ts`** | Tab switching (`:key="'s' + nav"`) remounts `Studio`/`Voices`/`Lab` and destroys drafts & takes; `bridge.ts` doesn't call `applyHostStyleVariables`. | Use Vue `<KeepAlive>` in `Root.vue` without incrementing remount keys on tab clicks (pass `studioVoice` as a watched prop so clicking "Open in studio" from Voices/Lab updates or appends cleanly without destroying existing takes); apply `applyDocumentTheme` & filtered `applyHostStyleVariables` (excluding colliding shadow tokens; see Section 5.2) in `bridge.ts` so host fonts/theme integrate cleanly while preserving Orbiq's avocado glass surfaces; update `Studio.vue` settings panel to render all 4 `model.sampling.params` with `Slider.vue` (`tip-mode="inline"`) + `Seed` inline `<InfoTip>`. |

## 6. What Is Left to the Builder

- Exact PNG resizing/optimization tool (PowerShell `System.Drawing`, `sharp`, or Node/Python script) to generate the optimized PNGs under `web/src/assets/` and `web/public/favicon.png` from the official source files, preserving transparent alpha cleanly.
- Exact CSS spacing, shadow radii, transition timing curves, and micro-copy refinements within the milky-avocado glass design tokens above.
- Exact internal state shape for `claimPlayback` in `store.ts` and `Studio.vue`'s reactive handling of incoming `voiceId` prop under `<KeepAlive>`.
- Unit tests (`go test ./...`) and TypeScript/Vite build verification (`npm run build` in `web/`).

## 7. Verification Plan

1. **Go verification:** `go vet ./...` and `go test ./...` pass, including new tests in `internal/models/models_test.go` verifying Drama-3 `Sampling` defaults, bounds, recommended corridors, and caution thresholds.
2. **Web & Widget build:** `cd web && npm run build` (`vue-tsc --noEmit`, Playground `dist/`, single-file MCP App `internal/webui/widget/player.html`) passes with zero TypeScript errors and compact bundle size (`player.html` well under 1 MiB).
3. **Full binary build:** `./scripts/build.ps1` produces `bin/orbiq-mcp.exe`.
4. **Visual & interactive verification (Light + Dark, Desktop + `<= 980px` split width):**
   - Playground renders real Orbiq logo (Light & Dark variants) and orbital favicon; zero CSS green dots remain.
   - Every slider displays API key, sweet-spot band, default tick, rich interactive tooltip (hover/focus/click in Playground; explicit click/keyboard disclosure toggle in MCP App `Studio.vue`), and live caution indicator when dragged into greedy/distortion zones.
   - `VoicePicker` popover does not clip inside scrolled speaker list; responsive drawer opens Settings & History below `980px`.
   - Switching tabs in MCP App widget (`web/dev/host.html?tool=open_studio`) preserves unsaved script and takes, and inline tooltips never clip.
