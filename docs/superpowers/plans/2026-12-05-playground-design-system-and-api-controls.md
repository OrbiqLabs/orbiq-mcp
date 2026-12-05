# Orbiq Playground Design System & API Controls Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Upgrade `orbiq-mcp`'s Web Playground and MCP App views with authentic Orbiq Light/Dark brand assets, a crisp milky-avocado frosted glass design system, model-driven API-accurate sampling sliders with interactive tooltips, and foundational UX/memory/concurrency bug fixes.

**Architecture:** `internal/models` becomes the single source of truth for per-model sampling schemas (exact API keys, bounds, defaults, sweet spots, caution zones, and engine notes), exposed additively via `/api/status` and MCP App `viewModel`. Shared Vue 3 primitives (`BrandMark`, `InfoTip`, `Slider`, `VoiceOrb`, `Popover`, `Waveform`) power both the Web Playground (`web/src`) and the single-file MCP App widget (`web/widget`), keeping the Go binary and `player.html` lean with zero external UI libraries.

**Tech Stack:** Go 1.27 (`embed.FS`, `go-sdk/mcp`), Vue 3.5 + TypeScript 5.9 + Vite 8 + `vite-plugin-singlefile`, `@modelcontextprotocol/ext-apps` v2, `@fontsource/be-vietnam-pro`, Node 22 native `node --test`.

**Spec:** [`docs/superpowers/specs/2026-12-05-playground-design-system-and-api-controls-design.md`](../specs/2026-12-05-playground-design-system-and-api-controls-design.md)

## Global Constraints

- Zero third-party UI kits (no Tailwind/PrimeVue/Element); keep vanilla CSS tokens and existing `go:embed` single-binary architecture.
- Keep `internal/webui/widget/player.html` completely self-contained (zero external requests) and well under 1 MiB (target `< 600 KB`): do NOT inline `@fontsource/be-vietnam-pro` font files into the MCP widget bundle; optimize PNG brand assets (`<= 15 KB` lockups, `<= 6 KB` orbital mark).
- UI chrome stays in English with full Vietnamese diacritic support (`Be Vietnam Pro` weights `300, 400, 500, 600, 700` in Playground; host fonts via `applyHostFonts` + `--font-sans` in MCP widget).
- All Go REST `/api/*` and MCP tool schemas remain 100% backwards-compatible (new fields like `sampling` and `client_job_id` are strictly additive/optional).
- Ground-truth Drama-3 `OQ2_M` sampling values (`orbiq-engine`): `temperature` `0.05..1.20` (step `0.05`, default `0.70`, rec `0.50..0.85`, caution `<= 0.15` / `>= 1.05`), `top_p` `0.10..1.00` (step `0.05`, default `0.80`, rec `0.70..0.90`, caution `<= 0.35`), `top_k` `1..256` (step `1`, default `30`, rec `20..60`, caution `<= 1`), `repetition_penalty` `1.00..1.35` (step `0.01`, default `1.10`, rec `1.05..1.15`, caution `>= 1.25`), `seed_min = 1` (engine remaps `0` to `42`).
- Verification commands on Windows PowerShell: `go vet ./...`, `go test ./...`, `node --test ...`, `cd web; npm run build`, `./scripts/build.ps1`.

## Review Focus

1. **Legacy `localStorage` drafts with out-of-range values (`temperature: 1.45`, `seed: 0`, `NaN`)**: Loading an old `orbiq.draft.v1` must clamp numeric params to `[min, max]` and coerce invalid/`0` seeds to `>= seed_min` instead of breaking tracks or triggering silent `seed=0 -> 42` remaps. *(Pinned in Task 4: `web/src/lib/sampling.test.mjs`)*
2. **Concurrent MCP generation during an active Playground job**: When an MCP client queues a job while Playground is waiting/running, `dequeue()` re-emits `queued` for pending jobs; Playground must only bind SSE updates matching its own `client_job_id`. *(Pinned in Task 1: `internal/synth/service_test.go` + Task 5)*
3. **Host CSS variable collisions in MCP App iframe**: Applying host `ctx.styles.variables` containing `--shadow-sm`/`--shadow-md`/`--shadow-lg` must not overwrite Orbiq's frosted glass shadows while host `--font-sans` and dark/light themes still take effect. *(Pinned in Task 7: `web/widget/bridge.test.mjs`)*
4. **Vietnamese diacritics, multi-word, CJK, and blank voice names in `VoiceOrb`**: `voiceInitials()` must return crisp uppercase initials without splitting surrogate pairs or overflowing `< 22px` orbs. *(Pinned in Task 3: `web/src/lib/orb.test.mjs`)*
5. **Iframe resize jump & viewport overflow on `InfoTip` / `Popover`**: `InfoTip` in `mode="inline"` (MCP `Studio.vue`) must open ONLY via explicit click/keyboard toggle (never hover), and floating `InfoTip`/`Popover` in Playground must teleport to `body` and stay clamped inside the viewport. *(Pinned in Task 4 & Task 7)*

---

## File Map

| Task | Files Created / Modified | Responsibility |
|---|---|---|
| 1 | `internal/models/models.go`, `internal/models/models_test.go`, `internal/mcpserver/apps.go`, `internal/mcpserver/tools.go`, `internal/synth/service.go`, `internal/synth/service_test.go` | Model-driven `SamplingSpec` catalog, MCP `viewModel` exposure, MCP schema doc alignment, additive `client_job_id` SSE correlation |
| 2 | `web/src/assets/orbiq-{logo-light,logo-dark,mark}.png`, `web/public/favicon.png`, `web/src/components/{BrandMark,BrandLockup}.vue`, `web/index.html`, `web/package.json`, `web/src/main.ts`, `web/src/styles/{tokens,app}.css`, `web/widget/ui.css` | Optimized official brand assets, `BrandMark` & `BrandLockup` components, milky-avocado glass tokens, pure `Be Vietnam Pro`, isolated `--orbiq-shadow-*` |
| 3 | `web/src/lib/orb.ts`, `web/src/lib/orb.test.mjs`, `web/src/components/VoiceOrb.vue`, `web/src/components/Waveform.vue` | `voiceInitials()` + botanical palette, monogrammed `VoiceOrb` with playing halo, `Waveform` observer/listener cleanup |
| 4 | `web/src/lib/api.ts`, `web/src/lib/sampling.ts`, `web/src/lib/sampling.test.mjs`, `web/src/components/InfoTip.vue`, `web/src/components/Slider.vue`, `web/src/components/Popover.vue`, `web/src/views/SpeechView.vue` (Slider wiring) | Typed sampling metadata & clamping/caution helpers, floating+inline `InfoTip`, sweet-spot/caution `Slider`, `<Teleport to="body">` `Popover` |
| 5 | `web/src/store.ts`, `web/src/components/{Sidebar,PlayerBar,VoicePicker,SpeakerBlock}.vue`, `web/src/views/SpeechView.vue` | Audio playback lock, `client_job_id` SSE tracking, real logo in Sidebar + collapsed status dot, responsive Settings/History drawer, offline banner, always-accessible Examples, Seed tip & Speaker focus |
| 6 | `web/src/views/{VoicesView,EngineView}.vue`, `web/src/components/{VoiceModal,HistoryList,Modal}.vue` | Visible voice play badge + playback lock + empty search, History 2-click delete confirm + compact reuse, Engine glass status badge + `.select` fix, remove `.serif` |
| 7 | `web/widget/{hostStyles.ts,bridge.ts,bridge.test.mjs,Root.vue,Studio.vue,Player.vue,Voices.vue,Lab.vue,VoiceSelect.vue}` | Filtered host CSS vars, real Orbiq mark in `Root.vue`, `<KeepAlive>` tab persistence, synced 4-param inline sliders in `Studio.vue`, full build & verification |

---

### Task 1: Go Model Sampling Schema, MCP Exposure & SSE Job Correlation

**Files:**
- Modify: `internal/models/models.go`
- Modify: `internal/models/models_test.go`
- Modify: `internal/mcpserver/apps.go`
- Modify: `internal/mcpserver/tools.go`
- Modify: `internal/synth/service.go`
- Create: `internal/synth/service_test.go`

**Interfaces:**
- Consumes: existing `models.Spec`, `synth.Request`, `synth.JobUpdate`, `mcpserver.viewModel`
- Produces:
  - `models.ParamSpec` and `models.SamplingSpec` on `models.Spec.Sampling` (`json:"sampling"`)
  - `viewModel.Sampling *models.SamplingSpec` (`json:"sampling,omitempty"`) in `internal/mcpserver/apps.go`
  - `synth.Request.ClientJobID string` (`json:"client_job_id,omitempty"`) echoed onto `synth.JobUpdate.ClientJobID string` (`json:"client_job_id,omitempty"`)

- [ ] **Step 1: Write failing tests for Drama-3 `SamplingSpec` in `internal/models/models_test.go`**

Add `TestDrama3SamplingSpec(t *testing.T)`:
- Fetches `s := Get(Default)` and checks `s.Sampling.SeedMin == 1` and `s.Sampling.SeedNote != ""`.
- Checks `len(s.Sampling.Params) == 4` in exact order `["temperature", "top_p", "top_k", "repetition_penalty"]`.
- Asserts exact Drama-3 spec bounds/defaults/recommended/caution values (`temperature`: `0.05..1.20` default `0.7` rec `0.5..0.85` cautionLow `0.15` cautionHigh `1.05`; `top_p`: `0.1..1.0` default `0.8` rec `0.7..0.9` cautionLow `0.35`; `top_k`: `1..256` default `30` rec `20..60` cautionLow `1`; `repetition_penalty`: `1.0..1.35` default `1.1` rec `1.05..1.15` cautionHigh `1.25`).
- Loops over every `p` in `s.Sampling.Params` verifying: `p.Step > 0`, `p.Min <= p.RecommendedMin`, `p.RecommendedMin <= p.Default`, `p.Default <= p.RecommendedMax`, `p.RecommendedMax <= p.Max`, `p.Summary != ""`, `p.EngineNote != ""`.

- [ ] **Step 2: Write failing test for `ClientJobID` SSE correlation in `internal/synth/service_test.go`**

Create `internal/synth/service_test.go` with `TestJobUpdateEchoesClientJobID(t *testing.T)`:
- Constructs a `Service` with a real `events.Bus` and `pending` slice containing two jobs (`j1` with `client_job_id: "pg-1"`, `j2` with `client_job_id: ""`).
- Subscribes to `bus.Subscribe()`, triggers `s.dequeue(j1.id)` (which re-emits `state: "queued"` for remaining pending jobs) and verifies `JobUpdate` for a tracked job carries its exact `ClientJobID` (`"pg-2"` on a second test entry) while an uncorrelated job carries `""`, and verifies `JobUpdate` JSON serializes `"client_job_id"` when non-empty and omits it when empty.

- [ ] **Step 3: Run Go tests to verify both fail**

Run: `go test ./internal/models/... ./internal/synth/... -v`
Expected: FAIL to compile (`s.Sampling` undefined, `ClientJobID` undefined).

- [ ] **Step 4: Implement `ParamSpec` & `SamplingSpec` in `internal/models/models.go`**

Define `ParamSpec` and `SamplingSpec` matching Section 5.3A of the spec (using a small `floatPtr(v float64) *float64` helper for `CautionLow` / `CautionHigh`), add `Sampling SamplingSpec `json:"sampling"`` to `Spec`, and populate `drama-3`'s `Sampling` with the exact copy, bounds, sweet spots, and engine notes from the spec.

- [ ] **Step 5: Expose `Sampling` in `internal/mcpserver/apps.go` and align `SamplingInput` docs in `internal/mcpserver/tools.go`**

- In `internal/mcpserver/apps.go`: add `Sampling *models.SamplingSpec `json:"sampling,omitempty"`` to `viewModel` and set `Sampling: &r.Model.Sampling` in `(h *handlers) viewModel(ctx)` (omitting when status fails).
- In `internal/mcpserver/tools.go` (`SamplingInput` lines 174–180): update `jsonschema` descriptions to `temperature: 0.05-1.2 (default 0.7; recommended 0.5-0.85)`, `top_p: 0.1-1.0 (default 0.8; recommended 0.7-0.9)`, `top_k: 1-256 (default 30; recommended 20-60)`, `repetition_penalty: 1.0-1.35 (default 1.1; recommended 1.05-1.15)`, `seed: positive integer >= 1 for reproducible takes (0 maps to 42 in engine); omit for a fresh take`. Keep existing clamp bounds untouched for backwards compatibility.

- [ ] **Step 6: Implement `ClientJobID` correlation in `internal/synth/service.go`**

- Add `ClientJobID string `json:"client_job_id,omitempty"`` to `Request` and `JobUpdate`.
- Track pending entries as `type pendingJob struct { id, clientID string }` instead of `[]string` so `dequeue` echoes `ClientJobID` when re-emitting `state: "queued"`.
- Echo `ClientJobID: j.req.ClientJobID` on every `s.publish(JobUpdate{...})` call inside `Generate`, `dequeue`, `worker`, and `run`.

- [ ] **Step 7: Run Go vet & tests to verify pass**

Run: `go vet ./...; go test ./... -v`
Expected: PASS on all packages including `TestDrama3SamplingSpec` and `TestJobUpdateEchoesClientJobID`.

- [ ] **Step 8: Commit**

```powershell
git add internal/models/models.go internal/models/models_test.go internal/mcpserver/apps.go internal/mcpserver/tools.go internal/synth/service.go internal/synth/service_test.go
git commit -m "feat(models,synth): add model-driven sampling schema and SSE job correlation"
```

---

### Task 2: Official Brand Assets, `BrandMark.vue` & Milky-Avocado Glass Design Tokens

**Files:**
- Create: `web/src/assets/orbiq-logo-light.png`
- Create: `web/src/assets/orbiq-logo-dark.png`
- Create: `web/src/assets/orbiq-mark.png`
- Create: `web/public/favicon.png`
- Create: `web/src/components/BrandMark.vue`
- Create: `web/src/components/BrandLockup.vue`
- Modify: `web/index.html`
- Modify: `web/package.json`
- Modify: `web/src/main.ts`
- Modify: `web/src/styles/tokens.css`
- Modify: `web/src/styles/app.css`
- Modify: `web/widget/ui.css`

**Interfaces:**
- Consumes: official PNGs from `E:\Orbiq\orbiq-engine\assets\orbiq-logo-{light,dark}.png` and `E:\Orbiq\promo\public\logo-mark.png`
- Produces:
  - `BrandMark.vue` with props `{ size?: number; alt?: string }` (imports only `orbiq-mark.png` so Vite never inlines lockups into `player.html`)
  - `BrandLockup.vue` with props `{ height?: number; alt?: string }` (renders Light/Dark lockups toggled purely via `:root[data-theme='dark']`)
  - Clean token layer in `tokens.css` using `--orbiq-shadow-sm`, `--orbiq-shadow-md`, `--orbiq-shadow-lg`, pure `var(--font-sans)` (no `--font-serif` / `.serif`), single subtle backdrop grain, luminous glass `.matte`

- [ ] **Step 1: Generate optimized official Orbiq PNG assets into `web/src/assets/` and `web/public/`**

Use a small PowerShell `System.Drawing` bicubic high-quality resize command (preserving 32bpp ARGB alpha transparency):
- `E:\Orbiq\orbiq-engine\assets\orbiq-logo-light.png` -> `web/src/assets/orbiq-logo-light.png` (`360×111`)
- `E:\Orbiq\orbiq-engine\assets\orbiq-logo-dark.png` -> `web/src/assets/orbiq-logo-dark.png` (`360×111`)
- `E:\Orbiq\promo\public\logo-mark.png` -> `web/src/assets/orbiq-mark.png` (`96×82`)
- `E:\Orbiq\promo\public\logo-mark.png` -> `web/public/favicon.png` (`64×64`, centered preserving aspect ratio with transparent padding)

Verify file sizes: lockups `<= 20 KB` (target `<= 15 KB`), `orbiq-mark.png <= 8 KB` (target `<= 6 KB`).

- [ ] **Step 2: Create `web/src/components/BrandMark.vue`**

- Imports `logoLight`, `logoDark`, and `logoMark` statically from `../assets/...` (so Vite hashes them in Playground and inlines only `logoMark` into `player.html` when `BrandMark` is imported — wait: to guarantee `player.html` NEVER inlines the two lockup PNGs when only `variant="mark"` is used by `widget/Root.vue`, create `BrandMark.vue` importing ONLY `orbiq-mark.png` OR split `BrandLockup.vue` for Playground Sidebar vs `BrandMark.vue` for the orbital icon! **Decision:** Create `web/src/components/BrandMark.vue` importing only `orbiq-mark.png` (used everywhere including `widget/Root.vue`), and `web/src/components/BrandLockup.vue` importing `orbiq-logo-light.png` + `orbiq-logo-dark.png` (used only in Playground `Sidebar.vue`). That guarantees Vite tree-shakes both lockups out of `player.html`!).
- `BrandMark.vue` props: `{ size?: number; alt?: string }` (default `size: 24`, `alt: 'Orbiq'`). Renders `<img class="brand-mark" :src="logoMark" :alt="alt" :style="{ height: size + 'px' }" draggable="false" />`.
- `BrandLockup.vue` props: `{ height?: number; alt?: string }` (default `height: 24`, `alt: 'Orbiq'`). Renders `<span class="brand-lockup">` containing light & dark `<img>` toggled purely by `:root[data-theme='dark']` CSS so theme switching never flickers.

- [ ] **Step 3: Update `web/index.html`, `web/package.json`, and `web/src/main.ts`**

- `web/index.html`: replace inline green-circle SVG favicon with `<link rel="icon" type="image/png" href="/favicon.png" />` and update `<meta name="theme-color" content="#f3f6e9" />`.
- `web/package.json`: remove `"@fontsource/newsreader"` dependency (run `npm install --package-lock-only` or `npm ci`/prune if needed, or update `package.json` cleanly).
- `web/src/main.ts`: remove all `@fontsource/newsreader/*` imports; import `@fontsource/be-vietnam-pro/{300,400,500,600,700}.css`.

- [ ] **Step 4: Overhaul `web/src/styles/tokens.css`, `web/src/styles/app.css`, and `web/widget/ui.css`**

- In `tokens.css`:
  - Remove `--font-serif` and `.serif` rule.
  - Set Light mode `--bg: #f3f6e9`, crisp milky-avocado `--mesh` (soft avocado/sage/cream-white blobs inspired by `promo/src/ui.tsx`, removing muddy apricot/brown tints), monochrome single-layer `--grain`, and luminous glass tokens (`--surface`, `--surface-2`, `--surface-sunk`, `--surface-solid`, `--glass-border`, `--glass-highlight`).
  - Set Dark mode (`:root[data-theme='dark']`) `--bg: #0f140a`, clean deep olive glass surface, restrained avocado ambient mesh, high-contrast inks (`#eef2e2`, `#b6bfa0`, `#858f71`).
  - Rename `--shadow-sm`, `--shadow-md`, `--shadow-lg` to `--orbiq-shadow-sm`, `--orbiq-shadow-md`, `--orbiq-shadow-lg` across `tokens.css`, `app.css`, `widget/ui.css`, and all Vue components referencing `--shadow-*` (`Sidebar.vue`, `VoicesView.vue`, `PlayerBar.vue`, `Modal.vue`, `Popover.vue`, `VoiceModal.vue`, `VoicePicker.vue`, `widget/Root.vue`, `widget/Player.vue`, `widget/Voices.vue`, `widget/Lab.vue`, `widget/VoiceSelect.vue`) so MCP host `--shadow-*` tokens never override Orbiq's glass elevation.
  - Remove `background-image: var(--grain-fine)` from `.matte` (single subtle monochrome grain stays on `.backdrop::after` at `opacity: 0.22` in `app.css` and on `.w-card::before` at `opacity: 0.2` in `widget/ui.css`).
  - Add `--warn-soft: rgb(184 134 42 / 0.14)` and `--warn-ink: #8a5d10` (dark: `#e8c26b`) tokens for slider caution zones & tooltips.
- In `app.css`: update `.page-title` to pure `Be Vietnam Pro` (`font-size: 26px; font-weight: 500; letter-spacing: -0.025em; line-height: 1.15;`).

- [ ] **Step 5: Run typecheck & both Vite builds to verify**

Run: `Push-Location web; npm run build; Pop-Location`
Expected: Exit code 0; check `Get-Item internal/webui/widget/player.html` length is `< 450000` bytes.

- [ ] **Step 6: Commit**

```powershell
git add web/src/assets/ web/public/favicon.png web/src/components/BrandMark.vue web/src/components/BrandLockup.vue web/index.html web/package.json web/package-lock.json web/src/main.ts web/src/styles/ web/widget/ui.css
git add -u web/src/ web/widget/
git commit -m "feat(ui): adopt official Orbiq brand assets and milky-avocado glass tokens"
```

---

### Task 3: Monogrammed `VoiceOrb` & `Waveform.vue` Memory-Leak Fix

**Files:**
- Modify: `web/src/lib/orb.ts`
- Create: `web/src/lib/orb.test.mjs`
- Modify: `web/src/components/VoiceOrb.vue`
- Modify: `web/src/components/Waveform.vue`

**Interfaces:**
- Consumes: `tokens.css` variables
- Produces:
  - `voiceInitials(name?: string): string` exported from `web/src/lib/orb.ts`
  - `VoiceOrb.vue` accepting `{ id: string; name?: string; size?: number; playing?: boolean }`

- [ ] **Step 1: Write failing unit tests in `web/src/lib/orb.test.mjs`**

Using `node:test` + `node:assert/strict` (importing `./orb.ts`, run from `web/` so `"type": "module"` and Node 22 native TS stripping apply without affecting `vue-tsc`):
- `voiceInitials('Sunny') === 'S'`
- `voiceInitials('Bảo') === 'B'`
- `voiceInitials('Warm Narrator') === 'WN'`
- `voiceInitials('  Linh — Hà Nội  ') === 'LH'` (strips punctuation-only tokens like `—`)
- `voiceInitials('小明') === '小'` (uses `Array.from` grapheme/codepoint-safe slicing)
- `voiceInitials('') === ''` and `voiceInitials(undefined) === ''`
- `orbBackground('v_1') === orbBackground('v_1')` (deterministic) and `orbBackground('v_1') !== orbBackground('v_2')`

- [ ] **Step 2: Run test to verify it fails**

Run: `Push-Location web; node --test src/lib/orb.test.mjs; Pop-Location`
Expected: FAIL (`voiceInitials` not exported).

- [ ] **Step 3: Implement `voiceInitials` & refreshed botanical palette in `web/src/lib/orb.ts`**

- Implement `voiceInitials(name?: string): string`: normalize NFC, trim, split on whitespace, filter out tokens without a letter/number (`/\p{L}|\p{N}/u`), take first code point via `Array.from(tok)[0]` of the first 1–2 tokens, `.toUpperCase()`.
- Refresh `PALETTE` with cleaner botanical/sage/avocado/slate/terracotta/amber stops that harmonize with `#f3f6e9` and `#0f140a`.

- [ ] **Step 4: Upgrade `web/src/components/VoiceOrb.vue`**

- Add optional `name?: string` prop.
- Compute `initials = computed(() => (props.size >= 22 ? voiceInitials(props.name) : ''))`.
- Render centered `<span v-if="initials" class="ini">{{ initials }}</span>` inside `.orb` with crisp legible contrast (`color: rgb(255 255 255 / 0.94); text-shadow: 0 1px 2px rgb(16 24 6 / 0.38)`), font size proportional to `size` (`Math.round(size * 0.36) + 'px'`).
- Replace blurry `.orb.playing` scale/saturate wobble with a clean concentric pulsing ring halo (`.orb.playing::before` / `box-shadow` pulse inspired by `promo`'s `SpeakingMark`).

- [ ] **Step 5: Fix `MutationObserver` & `matchMedia` leak in `web/src/components/Waveform.vue`**

- Store `let mo: MutationObserver | undefined` and `let mq: MediaQueryList | undefined` in component scope.
- Assign both in `onMounted`; disconnect `mo?.disconnect()` and `mq?.removeEventListener?.('change', schedule)` in `onBeforeUnmount`.

- [ ] **Step 6: Run tests and typecheck**

Run: `Push-Location web; node --test src/lib/orb.test.mjs; npm run typecheck; Pop-Location`
Expected: All tests PASS, zero TS errors.

- [ ] **Step 7: Commit**

```powershell
git add web/src/lib/orb.ts web/src/lib/orb.test.mjs web/src/components/VoiceOrb.vue web/src/components/Waveform.vue
git commit -m "feat(ui): add monogram VoiceOrb avatars and fix Waveform observer leak"
```

---

### Task 4: Model-Driven `sampling.ts`, Interactive `InfoTip.vue`, Rebuilt `Slider.vue` & Teleported `Popover.vue`

**Files:**
- Modify: `web/src/lib/api.ts`
- Create: `web/src/lib/sampling.ts`
- Create: `web/src/lib/sampling.test.mjs`
- Create: `web/src/components/InfoTip.vue`
- Modify: `web/src/components/Slider.vue`
- Modify: `web/src/components/Popover.vue`
- Modify: `web/src/views/SpeechView.vue` (minimal `<Slider>` prop wiring so `npm run typecheck` stays green)

**Interfaces:**
- Consumes: Go JSON schema `ParamSpec` & `SamplingSpec` from Task 1 (`models.go`)
- Produces:
  - `ParamSpec`, `SamplingSpec` types + `client_job_id?: string` on `TTSRequest` / `JobUpdate` in `web/src/lib/api.ts`
  - `FALLBACK_SAMPLING`, `paramCaution(spec, value)`, `normalizeParams(params, spec)`, `normalizeSeed(seed, spec)`, `defaultParamsFrom(spec)` in `web/src/lib/sampling.ts`
  - `InfoTip.vue` props: `{ label: string; apiKey?: string; summary: string; recommended?: string; engineNote?: string; caution?: string; mode?: 'float' | 'inline' }`
  - `Slider.vue` props: `{ spec: ParamSpec; modelValue: number; tipMode?: 'float' | 'inline' }`
  - `Popover.vue` props unchanged (`{ open: boolean; align?: 'start' | 'end'; width?: number }`), now rendered via `<Teleport to="body">`

- [ ] **Step 1: Add TypeScript types to `web/src/lib/api.ts`**

- Add `ParamSpec` and `SamplingSpec` interfaces matching `internal/models/models.go` JSON tags verbatim.
- Add `sampling?: SamplingSpec` on `ModelSpec`.
- Add `client_job_id?: string` on `TTSRequest` and `JobUpdate`.

- [ ] **Step 2: Write failing unit tests in `web/src/lib/sampling.test.mjs`**

Using `node:test` + `node:assert/strict` (importing `./sampling.ts`):
- `normalizeParams` clamps legacy out-of-range draft `{ temperature: 1.45, top_p: 0.02, top_k: 999, repetition_penalty: 1.5, seed: 0 }` against `FALLBACK_SAMPLING` into `{ temperature: 1.2, top_p: 0.1, top_k: 256, repetition_penalty: 1.35, seed: 42 }`.
- `normalizeSeed(0, FALLBACK_SAMPLING) === 42`, `normalizeSeed(-5, FALLBACK_SAMPLING) === 42`, `normalizeSeed(Number.NaN, FALLBACK_SAMPLING) === 42`, `normalizeSeed(123, FALLBACK_SAMPLING) === 123`.
- `paramCaution` returns low-caution text for `temperature = 0.1` and `top_k = 1`, high-caution text for `temperature = 1.1` and `repetition_penalty = 1.3`, and `''` inside safe corridors (`temperature = 0.7`, `top_k = 30`, `top_p = 0.8`, `repetition_penalty = 1.1`).
- `defaultParamsFrom(FALLBACK_SAMPLING)` returns `{ temperature: 0.7, top_p: 0.8, top_k: 30, repetition_penalty: 1.1, seed: 42 }`.

- [ ] **Step 3: Run test to verify it fails**

Run: `Push-Location web; node --test src/lib/sampling.test.mjs; Pop-Location`
Expected: FAIL (`sampling.ts` not found).

- [ ] **Step 4: Implement `web/src/lib/sampling.ts`**

Export `FALLBACK_SAMPLING: SamplingSpec` mirroring Drama-3's exact spec values, plus `paramCaution(spec: ParamSpec, value: number): string`, `normalizeSeed(seed: number, spec?: SamplingSpec): number`, `normalizeParams(params: SpeechParams, spec?: SamplingSpec): SpeechParams`, and `defaultParamsFrom(spec?: SamplingSpec): SpeechParams`. Use `import type { ... } from './api'` so Node 22 strips types cleanly with zero runtime import of `api.ts`.

- [ ] **Step 5: Run sampling unit tests to verify pass**

Run: `Push-Location web; node --test src/lib/sampling.test.mjs; Pop-Location`
Expected: PASS.

- [ ] **Step 6: Create `web/src/components/InfoTip.vue`**

Implement accessible interactive tooltip with the two modes from Spec 5.3B:
- Trigger button: 18×18 subtle circular `?` icon (`aria-label`, `aria-expanded`, `aria-controls`).
- `mode === 'float'` (default): `<Teleport to="body">` frosted card (`width: min(284px, calc(100vw - 24px))`, `position: fixed; z-index: 95`), opens on pointer enter / `focus` / click, closes on pointer leave (with 120 ms buffer so user can hover into card) / `blur` / `Escape` / outside pointerdown; computes top/bottom flip and horizontal clamp from `trigger.getBoundingClientRect()`.
- `mode === 'inline'`: opens/closes ONLY on explicit click/tap/`Enter`/`Space` (zero hover auto-open, zero layout shift on mouseover inside MCP iframes), rendering a compact bordered note panel directly inside the parent flow.
- Content layout: header (`label` + monospace `apiKey` badge), `summary`, highlighted `recommended` pill, muted `engineNote`, and amber `caution` box when `caution` is non-empty.

- [ ] **Step 7: Rebuild `web/src/components/Slider.vue`**

- Accept `spec: ParamSpec` + `tipMode?: 'float' | 'inline'` (default `'float'`) and `defineModel<number>({ required: true })`.
- Render:
  - Header row: `spec.label` + `<InfoTip :label="spec.label" :api-key="spec.key" :summary="spec.summary" :recommended="recLabel" :engine-note="spec.engine_note" :caution="caution" :mode="tipMode" />` + `reset` button (when changed from `spec.default`) + tabular value badge (amber tinted when `caution` is active).
  - Track container overlaying: (a) base rail, (b) subtle green-tinted sweet-spot corridor band (`left: recStart%`, `width: recWidth%`), (c) crisp default tick mark (`left: defPct%`), (d) active fill bar (`--primary` normal, `--warn` in caution zone), and transparent-track native `<input type="range">` on top for full keyboard/accessibility support.
  - Endpoints row (`spec.left_label` / `spec.right_label`).
  - Concise live inline caution notice (`<p v-if="caution" class="caution">`) right under the slider when the user drags into a caution zone.

- [ ] **Step 8: Upgrade `web/src/components/Popover.vue` to `<Teleport to="body">`**

- Keep existing props/slots/events (`open`, `align`, `width`, `@close`, `#trigger`, default slot).
- When `open` becomes `true`, compute fixed coordinates (`top`, `left`, `maxHeight`) from `root.value.getBoundingClientRect()` (flipping above when near viewport bottom, clamping horizontally to `[8px, window.innerWidth - width - 8px]`).
- Close on outside `pointerdown` (checking both `root.value` and teleported `panel.value`), `Escape`, or window resize; reposition on capture-phase scroll (`document.addEventListener('scroll', reposition, true)`) so scrolling `.blocks.scroll` keeps `VoicePicker` anchored cleanly without clipping.

- [ ] **Step 9: Update `<Slider>` bindings in `web/src/views/SpeechView.vue` to pass `:spec` and run typecheck + tests**

Replace the 4 hardcoded `<Slider>` tags in `SpeechView.vue` with a `v-for="spec in (model?.sampling ?? FALLBACK_SAMPLING).params"` loop passing `:spec="spec"`, then run:
Run: `Push-Location web; node --test src/lib/sampling.test.mjs; npm run typecheck; Pop-Location`
Expected: PASS with zero TypeScript errors across the entire repo.

- [ ] **Step 10: Commit**

```powershell
git add web/src/lib/api.ts web/src/lib/sampling.ts web/src/lib/sampling.test.mjs web/src/components/InfoTip.vue web/src/components/Slider.vue web/src/components/Popover.vue web/src/views/SpeechView.vue
git commit -m "feat(ui): add model-driven sampling helpers, InfoTip, rebuilt Slider and teleported Popover"
```

---

### Task 5: Playground Core Layout & Speech Studio (`store.ts`, `Sidebar.vue`, `SpeechView.vue`, `PlayerBar.vue`)

**Files:**
- Modify: `web/src/store.ts`
- Modify: `web/src/components/Sidebar.vue`
- Modify: `web/src/views/SpeechView.vue`
- Modify: `web/src/components/PlayerBar.vue`
- Modify: `web/src/components/VoicePicker.vue`
- Modify: `web/src/components/SpeakerBlock.vue`

**Interfaces:**
- Consumes: `BrandLockup`, `BrandMark` (Task 2), `VoiceOrb` `:name` (Task 3), `Slider`, `InfoTip`, `Popover`, `sampling.ts` (Task 4), `client_job_id` (Task 1)
- Produces:
  - `claimPlayback(el: HTMLAudioElement | null): void` exported from `web/src/store.ts`
  - `currentSampling(): SamplingSpec` exported from `web/src/store.ts`
  - `SpeakerBlock.vue` exposing `focus()` & DOM scroll target (`data-block-key` or `focusBlock()`)

- [ ] **Step 1: Update `web/src/store.ts`**

- Export `claimPlayback(el: HTMLAudioElement | null)`: pauses any previously playing `HTMLAudioElement` if different from `el`, tracking the active element across `PlayerBar`, `VoicesView`, and `VoiceModal`.
- Export `currentSampling(): SamplingSpec` returning `currentModel()?.sampling ?? FALLBACK_SAMPLING`.
- Normalize `draft.params` on startup via `normalizeParams(draft.params, FALLBACK_SAMPLING)` and whenever `refreshStatus()` loads a model's `sampling` spec.
- In `generate()`: create `const clientJobId = 'pg_' + Date.now().toString(36) + '_' + Math.random().toString(36).slice(2, 7)`, store `activeClientJobId`, send `client_job_id: clientJobId` in `api.tts(...)`, ensure `seed` is normalized (`normalizeSeed`) when `!store.randomSeed`, and in the SSE `'job'` handler match strictly on `u.client_job_id === activeClientJobId`.

- [ ] **Step 2: Update `web/src/components/Sidebar.vue`**

- Replace `.logo` + `.word` with `<BrandLockup :height="22" class="brand-full" />` + `<span class="ver">Studio</span>`, and `<BrandMark :size="26" class="brand-compact" />` shown when collapsed (`<= 860px`).
- Remove duplicate `min-height: 0;` in `.side`.
- When collapsed (`<= 860px`), show a compact clickable `<RouterLink to="/engine" class="status-mini" :title="stateLabel"><span class="dot" :class="dotClass"></span></RouterLink>` at the bottom of the rail so engine status stays visible.

- [ ] **Step 3: Update `web/src/views/SpeechView.vue`**

- **Offline banner:** Add `<div v-if="store.status === null && !store.connected || !store.connected" class="banner warn">` showing *"Daemon offline — start `orbiq-mcp serve` to connect."* when `!store.connected` (before the setup/starting/error banners).
- **Always-accessible Examples:** Add a compact `Examples` `<Popover>` button in `.efoot` (next to `Tags` & `Add speaker`) listing all 4 starter templates anytime (while keeping the empty-state quick row when `empty` is true).
- **Responsive drawer (`<= 980px`):** Add compact `Settings` and `History` pill buttons in `.ehead` (visible at `<= 980px`). Clicking toggles `drawerOpen = true` and selects the tab; `.panel` transforms into a frosted right-side slide-over drawer with backdrop scrim and `Escape` close (and closes cleanly when clicking a speaker chip or loading a history item).
- **Model card & Speakers chips:**
  - Replace static `<div class="model">` + `.model-orb` with `<RouterLink to="/engine" class="model">` containing a frosted `<BrandMark :size="20" />` badge and subtle right chevron.
  - Deduplicate `Speakers` chips by `voice_id` (unique voices in script order), rendering `<VoiceOrb :id="v.id" :name="v.name" :size="18" />` inside clickable buttons that scroll to and focus the first matching `SpeakerBlock` in `.blocks` and close the mobile drawer if open.
- **Model-driven sliders & Seed controls:**
  - Loop `<Slider v-for="spec in sampling.params" :key="spec.key" v-model="store.params[spec.key]" :spec="spec" />` (with typed key access).
  - Attach `<InfoTip label="Seed" api-key="seed" summary="Controls deterministic sampling randomness." :engine-note="sampling.seed_note" />` to the Seed label.
  - Enforce `min="1"` on the seed `<input>`, normalize on `@blur` via `normalizeSeed`, and set `:disabled="store.randomSeed"` on the `Dice` button (`title` explains disabling Random first).
  - Update `resetParams()` to use `defaultParamsFrom(sampling.value)` while preserving `seed`.
  - Improve `.gen` progress bar visibility during generation (higher-contrast emerald/avocado progress overlay + clean bottom progress hairline).

- [ ] **Step 4: Wire `claimPlayback` & `VoiceOrb :name` in `PlayerBar.vue`, `VoicePicker.vue`, `SpeakerBlock.vue`**

- `PlayerBar.vue`: call `claimPlayback(audio.value!)` in `onPlay`, pass `:name="v.name"` to `<VoiceOrb>`.
- `VoicePicker.vue`: pass `:name="current?.name"` and `:name="v.name"` to `<VoiceOrb>`.
- `SpeakerBlock.vue`: add `data-block-key="block.key"` on `.block` (and `scrollIntoView` + `focus()` helper) so `SpeechView` speaker chips focus the matching block cleanly.

- [ ] **Step 5: Run typecheck & Playground build**

Run: `Push-Location web; npm run typecheck; npm run build:app; Pop-Location`
Expected: Exit code 0, zero TypeScript or Vite build errors.

- [ ] **Step 6: Commit**

```powershell
git add web/src/store.ts web/src/components/Sidebar.vue web/src/views/SpeechView.vue web/src/components/PlayerBar.vue web/src/components/VoicePicker.vue web/src/components/SpeakerBlock.vue
git commit -m "feat(playground): redesign studio controls, branding, responsive drawer and job sync"
```

---

### Task 6: Playground Secondary Views (`VoicesView`, `VoiceModal`, `HistoryList`, `EngineView`, `Modal`)

**Files:**
- Modify: `web/src/views/VoicesView.vue`
- Modify: `web/src/components/VoiceModal.vue`
- Modify: `web/src/components/HistoryList.vue`
- Modify: `web/src/views/EngineView.vue`
- Modify: `web/src/components/Modal.vue`

**Interfaces:**
- Consumes: `claimPlayback` (Task 5), `VoiceOrb :name` (Task 3), `tokens.css` (Task 2)
- Produces: Polished, consistent secondary Playground views with zero audio overlap, safe deletion, and fixed controls

- [ ] **Step 1: Polish `web/src/views/VoicesView.vue`**

- Pass `:name="v.name"` to `<VoiceOrb>`.
- Make voice preview immediately discoverable: add a crisp persistent mini Play/Pause badge at the bottom-right corner of `.orbbtn` (in addition to full hover overlay), visually highlighted when `playingId === v.voice_id`.
- Wire `claimPlayback(audio)` right before `audio.play()` in `preview(v)` so playing a voice reference automatically pauses `PlayerBar` (and vice versa).
- Simplify `use(v)`: replace redundant `if / else if` with `if (b.length === 1) b[0].voice_id = v.voice_id; else b.push(newBlock(v.voice_id))`.
- Add a clean empty-search state card/notice (`v-if="store.voicesLoaded && !list.length && (q || lang)"`) with a `"Clear filters"` button so search misses aren't blank.

- [ ] **Step 2: Polish `web/src/components/VoiceModal.vue` & `web/src/components/Modal.vue`**

- `VoiceModal.vue`: call `claimPlayback(audio.value!)` on clip preview `@play`; remove `.serif` class from `.script` (use clean slightly larger `Be Vietnam Pro` quote styling); format recording limit with `fmtTime(REF_MAX_S)`.
- `Modal.vue`: replace `class="serif"` on `<h2>` with clean `Be Vietnam Pro` modal title styling (`font-size: 20px; font-weight: 600; letter-spacing: -0.015em`).

- [ ] **Step 3: Polish `web/src/components/HistoryList.vue`**

- Pass `:name="name"` to `<VoiceOrb v-for="[id, name] in voices(it).slice(0, 2)">`.
- Add 2-click delete confirmation (`confirmDel = ref('')` with 3 s reset timer, amber/red highlight class `.confirm` + tooltip `'Click again to delete'`, matching `VoicesView.vue`).
- Remove `.compact .acts .icon-btn:first-child { display: none; }` so `Load into editor` stays available right in the compact History sidebar tab!
- Change `.acts` resting opacity from `0` to `0.62` (`1` on `.it:hover, .it.on, .it:focus-within`) so actions are discoverable without hovering blindly.

- [ ] **Step 4: Polish `web/src/views/EngineView.vue`**

- Replace `.big-dot` 44px marble with a clean 44×44 frosted glass `.status-badge` container rendering a crisp `<Icon>` (`check` for ready/external, `refresh` spinning for starting, `alert` for error, `power` for stopped) tinted cleanly by state.
- Fix `<select v-model="cfg.model" class="select">` (was `class="input"`).
- Remove `.serif` from section `<h2>` headings and `.hero-state`, replacing with crisp `Be Vietnam Pro` weights (`font-weight: 500` / `600`).

- [ ] **Step 5: Run typecheck & Playground build**

Run: `Push-Location web; npm run typecheck; npm run build:app; Pop-Location`
Expected: Exit code 0, zero errors.

- [ ] **Step 6: Commit**

```powershell
git add web/src/views/VoicesView.vue web/src/components/VoiceModal.vue web/src/components/HistoryList.vue web/src/views/EngineView.vue web/src/components/Modal.vue
git commit -m "fix(playground): polish Voices, History, Modal and Engine views"
```

---

### Task 7: MCP App Widget Sync (`hostStyles.ts`, `bridge.ts`, `Root.vue`, `Studio.vue`, etc.) & End-to-End Verification

**Files:**
- Create: `web/widget/hostStyles.ts`
- Modify: `web/widget/bridge.ts`
- Create: `web/widget/bridge.test.mjs`
- Modify: `web/widget/Root.vue`
- Modify: `web/widget/Studio.vue`
- Modify: `web/widget/Player.vue`
- Modify: `web/widget/Voices.vue`
- Modify: `web/widget/Lab.vue`
- Modify: `web/widget/VoiceSelect.vue`

**Interfaces:**
- Consumes: `BrandMark` (Task 2), `VoiceOrb :name` (Task 3), `Slider`, `InfoTip`, `sampling.ts` (Task 4), `viewModel.sampling` (Task 1)
- Produces:
  - `filterHostStyleVariables(vars?: Record<string, string | undefined>): Record<string, string>` exported from `web/widget/hostStyles.ts`
  - Unified, `<KeepAlive>`-preserving MCP App single-file bundle `internal/webui/widget/player.html`

- [ ] **Step 1: Write failing unit test for host CSS variable filtering in `web/widget/bridge.test.mjs`**

Write `web/widget/bridge.test.mjs` importing `filterHostStyleVariables` from `./hostStyles.ts` and asserting:
- Colliding `--shadow-sm`, `--shadow-md`, `--shadow-lg` keys and `undefined` entries are stripped.
- Host typography/color variables (`--font-sans`, `--font-mono`, `--color-text-primary`, `--color-ring-primary`) are preserved verbatim.

- [ ] **Step 2: Run test to verify it fails**

Run: `Push-Location web; node --test widget/bridge.test.mjs; Pop-Location`
Expected: FAIL (`hostStyles.ts` not found).

- [ ] **Step 3: Implement `web/widget/hostStyles.ts` and update `web/widget/bridge.ts`**

- Implement `filterHostStyleVariables` in `web/widget/hostStyles.ts`.
- In `web/widget/bridge.ts`:
  - Add `sampling?: SamplingSpec` to `ViewModel`.
  - Import `applyDocumentTheme`, `applyHostStyleVariables` from `@modelcontextprotocol/ext-apps` and `filterHostStyleVariables` from `./hostStyles`.
  - Apply `applyDocumentTheme(t)`, `applyHostFonts`, and `applyHostStyleVariables(filterHostStyleVariables(ctx.styles?.variables))` both on `connect()` and in `app.onhostcontextchanged` (while still setting `document.documentElement.dataset.theme = t` so Orbiq's `:root[data-theme='dark']` tokens always sync).

- [ ] **Step 4: Run widget unit test to verify pass**

Run: `Push-Location web; node --test widget/bridge.test.mjs; Pop-Location`
Expected: PASS.

- [ ] **Step 5: Update `web/widget/Root.vue` with real `BrandMark` & `<KeepAlive>`**

- Replace `<span class="brand"><span class="dot"></span> Orbiq</span>` with `<span class="brand"><BrandMark :size="18" /> <span class="word">ORBIQ</span></span>`.
- Replace `:key="'s' + nav"` remounting with `<KeepAlive>` wrapping a dynamic component or `v-if`/`v-else-if` slots (using `<KeepAlive><component :is="activeComp" ... /></KeepAlive>` so switching `Studio ↔ Voices ↔ Voice lab` keeps Studio blocks, settings, and takes intact!).
- Track `studioVoice = ref('')` and `studioVoiceSeq = ref(0)`: when Voices or Lab emits `@studio="(id) => openStudioWithVoice(id)"`, increment `studioVoiceSeq` and switch to `'studio'` without remounting `Studio.vue`.

- [ ] **Step 6: Sync `web/widget/Studio.vue` with model-driven `Slider` + inline `InfoTip` & `<KeepAlive>` voice updates**

- Watch `props.voiceSeq` (when `> 0` and `props.voiceId`): if there is 1 empty block or user hasn't edited yet, update `blocks[0].voice_id = props.voiceId`; otherwise update the active block's voice (or if user prefers keeping existing speaker, update active block's `voice_id` so picking a voice from Voices/Lab applies smoothly without wiping their script or takes).
- Replace the lone bare `<input type="range">` for temperature with reactive `params = reactive(defaultParamsFrom(sampling.value))` and `<Slider v-for="spec in sampling.params" :key="spec.key" v-model="params[spec.key]" :spec="spec" tip-mode="inline" />` inside `.settings`!
- Add inline `<InfoTip mode="inline" label="Seed" api-key="seed" summary="Controls deterministic sampling randomness." :engine-note="sampling.seed_note" />`, enforce `min="1"` on seed input, and send `{ temperature: params.temperature, top_p: params.top_p, top_k: params.top_k, repetition_penalty: params.repetition_penalty, ...(randomSeed ? {} : { seed: normalizeSeed(params.seed, sampling) }) }` in `generate()`.
- Pass `:name="voice(blocks[0]?.voice_id)?.name"` to `<VoiceOrb>`.

- [ ] **Step 7: Pass `:name` to `VoiceOrb` across `Player.vue`, `Voices.vue`, `Lab.vue`, `VoiceSelect.vue` & remove stray `--font-serif`**

- Update `<VoiceOrb>` calls in `Player.vue`, `Voices.vue`, `Lab.vue`, `VoiceSelect.vue` to pass `:name`.
- Replace `font-family: var(--font-serif)` in `Voices.vue` (`.reftext`) and `Lab.vue` (`.script`) with clean `var(--font-sans)` styling (`font-style: italic` or refined size/line-height).

- [ ] **Step 8: Run full test suite, web + widget builds, bundle-size audit, and Go binary build**

Run:
```powershell
Push-Location web
node --test src/lib/orb.test.mjs src/lib/sampling.test.mjs widget/bridge.test.mjs
npm run build
Pop-Location
(Get-Item internal/webui/widget/player.html).Length
./scripts/build.ps1
```
Expected:
- All Node unit tests PASS.
- `npm run build` (`vue-tsc`, Playground `dist/`, widget `player.html`) exits `0`.
- `internal/webui/widget/player.html` size `< 500000` bytes (well under 1 MiB).
- `./scripts/build.ps1` (`go vet`, `go test ./...`, `go build`) exits `0` and produces `bin/orbiq-mcp.exe`.

- [ ] **Step 9: Visual & Interactive Verification**

Start local daemon (`bin/orbiq-mcp.exe serve`) or Vite dev server and inspect:
- Light & Dark themes on Playground (`/`, `/voices`, `/history`, `/engine`) at desktop (`1280px`) and narrow (`900px` / `<= 980px` drawer + `<= 860px` collapsed sidebar).
- Hover/focus/click on every slider `InfoTip`, dragging into caution zones (`temperature <= 0.15` / `>= 1.05`, `top_k = 1`, `repetition_penalty >= 1.25`), `VoicePicker` popover inside scrolled blocks.
- MCP App harness (`web/dev/host.html?tool=open_studio` and `search_voices`): confirm real `BrandMark`, `<KeepAlive>` script/take persistence across tabs, and inline `InfoTip` disclosure toggle without hover jump.

- [ ] **Step 10: Commit**

```powershell
git add web/widget/ internal/webui/
git commit -m "feat(widget): sync Orbiq brand, KeepAlive tabs, host theming and API-accurate sliders"
```
