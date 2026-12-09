# Orbiq MCP v0.2.0 — Engine v0.2.0 Integration & Modular Inline MCP Apps Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Synchronize `orbiq-mcp` with `orbiq-engine v0.2.0` (native long-form synthesis, 4-voice LRU cache, engine version & upgrade flow) and replace the monolithic tabbed MCP App widget with four independent, quiet, single-purpose inline panels (`player.html`, `composer.html`, `voices.html`, `clone.html`).

**Architecture:** `internal/synth` delegates VI/EN/Latin long-form blocks directly to `orbiq-engine v0.2.0`'s native `LongFormSynthesizer`/`DecodeGuard` while keeping Go `Chunk()` for CJK scripts and legacy `< v0.2.0` engines, and preserves natural turn order for `<= 4`-voice dialogues on v0.2.0's 4-slot LRU `RefPrefixCache`. On the MCP App side, `web/widget/Root.vue` is removed and four separate Vite single-file entries compile into `internal/webui/widget/{player,composer,voices,clone}.html`, each bound 1-to-1 to its tool in `internal/mcpserver` with zero tab bars or cross-panel links.

**Tech Stack:** Go 1.25+ (`embed.FS`, `go-sdk/mcp`), Vue 3.5 + TypeScript 5.9 + Vite 8 + `vite-plugin-singlefile`, `@modelcontextprotocol/ext-apps` v2, Node 22 native `node --test`.

**Spec:** [`docs/superpowers/specs/2026-12-09-engine-v020-and-modular-mcp-apps-design.md`](../specs/2026-12-09-engine-v020-and-modular-mcp-apps-design.md)

## Global Constraints

- Stay strictly on the official `@modelcontextprotocol/ext-apps` SDK in `web/widget/bridge.ts` (never hand-write the `postMessage` bridge).
- Keep each standalone single-file widget bundle (`internal/webui/widget/{player,composer,voices,clone}.html`) under **`450 KB` raw** and **`140 KB` gzipped**, with zero external network requests, zero `@fontsource` fonts inlined, and zero cross-panel/Playground code leakage (`Root.vue`, `Slider.vue`, `InfoTip.vue`, sibling panels).
- Pure **MCP inline** right inside chat (no Antigravity `aux_pane` or `global` entrypoints). Zero tab bars or cross-panel navigation links inside any inline panel.
- Keep existing model-facing MCP tool names backwards-compatible (`text_to_speech`, `text_to_dialogue`, `open_studio`, `search_voices`, `open_voice_lab`, `get_voice`, `voice_clone`, `list_models`, `check_status`, `setup_engine`, `get_history`, `play_audio`).
- Keep standalone Web Playground (`web/src/`) intact except targeted `EngineView.vue` engine-version & upgrade UI.
- Windows PowerShell verification commands: use `npm.cmd` when PowerShell blocks `npm.ps1`; run `go vet ./...`, `go test -count=1 ./...`, `node --test ...`, `cd web; npm.cmd run build`, `./scripts/build.ps1`.

## Review Focus

1. **Long CJK (`Lan`/`Hana`) vs Long VI/EN text on `orbiq-engine v0.2.0+`**: VI/EN/Latin blocks (`> 240` chars) must bypass Go `Chunk()` so native rolling `[Reference 2]` + `DecodeGuard` runs; CJK blocks must still route through Go `Chunk()` so they never hit 512-frame truncation. *(Pinned in Task 2)*
2. **Legacy `< v0.2.0` managed engine fallback & `ORBIQ_CLIENT_CHUNK=1`**: A user running managed `v0.1.0`/`v0.1.1` or setting `ORBIQ_CLIENT_CHUNK=1` must automatically keep Go `Chunk()` and voice-grouped turn ordering. *(Pinned in Task 1 & Task 2)*
3. **Upgrading from a pinned `engine_tag` (`v0.1.0`) while an adopted `orbiq-server` holds `:7789`**: `upgrade_engine: true` must clear stale pinned `engine_tag`, prefer highest semver (`v0.2.0 > v0.1.1 > v0.1.0`), stop an adopted process tracked in `<data>/engine.pid`, and fail with a clear actionable error if an unmanaged external process still holds the port. *(Pinned in Task 1)*
4. **Host surfaces without `message`/`openLinks` capabilities or with colliding `--shadow-*` CSS variables**: Inline panels must hide unsupported actions cleanly via `hostCaps` and strip colliding host shadow tokens while applying light/dark themes. *(Pinned in Task 4)*
5. **`Composer` silent `SamplingInput` pass-through & `get_voice` UI detachment**: Passing optional sampling overrides (`temperature`, `seed`, etc.) to `open_studio` must forward them on `Generate` without rendering any sliders; calling `get_voice` must carry no `ui.resourceUri` so it never pops up an unwanted inline panel. *(Pinned in Task 3 & Task 5)*

---

## File Map

| Task | Files Created / Modified / Deleted | Responsibility |
| --- | --- | --- |
| 1 | `internal/engine/{release.go,release_test.go,supervisor.go,supervisor_test.go}`, `internal/app/{app.go,app_test.go}`, `internal/api/api.go` | Semver engine tag sorting & `< v0.2.0` check, `LatestReleaseTag`, `<data>/engine.pid` adoption cleanup, `RunSetupWithOptions(UpgradeEngine)`, `GET /api/engine/latest`, `POST /api/setup` body |
| 2 | `internal/synth/{chunk.go,chunk_test.go,service.go,service_test.go}`, `internal/app/app.go` | `HasCJK`, `Service.NativeLongForm`, CJK-safe hybrid long-form dispatch, 4-voice LRU natural-order dialogue scheduling |
| 3 | `internal/webui/embed.go`, `internal/mcpserver/{backend.go,apps.go,tools.go,tools_test.go}`, `cmd/orbiq-mcp/main.go`, `tools/mcpcheck/main.go` | Multi-widget `embed.FS`, 4 dedicated `ui://` resources (no `withView`), detached `get_voice`, clean app-only `_meta`, `open_studio` sampling pass-through, `setup_engine(upgrade_engine)`, v0.2.0 instructions |
| 4 | `web/widget/{ui.css,bridge.ts,bridge.test.mjs,entry-player.ts,entry-composer.ts,entry-voices.ts,entry-clone.ts}`, `web/{player,composer,voices,clone}.html`, `web/vite.widget.config.ts`, `web/scripts/build-widgets.mjs`, `web/package.json`, `web/dev/{host.html,host.ts}` | Quiet studio card CSS, capability-aware `bridge.ts`, 4-entry single-file Vite build script, updated dev harness |
| 5 | `web/widget/Player.vue`, Create `web/widget/Composer.vue` | Ultra-compact `Player` card (no voice-swap form) and focused `Composer` card (strictly Voice + Script + `+ Tag` drawer + Generate + compact take strip) |
| 6 | `web/widget/Voices.vue`, Create `web/widget/Clone.vue`, Delete `web/widget/{Root.vue,Studio.vue,Lab.vue,main.ts}` | Standalone `Voices` browser (no "Try a line" mini-studio, capped scroll) and focused `Clone` card; retire monolithic tabbed shell |
| 7 | `web/src/lib/api.ts`, `web/src/views/EngineView.vue`, `README.md`, `internal/webui/{dist,widget}/` | Playground `EngineView` version + update button, docs sync, full rebuild, bundle size verification, `mcpcheck`, and browser visual QA |

---

### Task 1: Engine Semver Resolution, Managed PID Cleanup & Upgrade Flow

**Files:**
- Modify: `internal/engine/release.go`
- Create: `internal/engine/release_test.go`
- Modify: `internal/engine/supervisor.go`
- Create: `internal/engine/supervisor_test.go`
- Modify: `internal/app/app.go`
- Create: `internal/app/app_test.go`
- Modify: `internal/api/api.go`

**Interfaces:**
- Consumes: `config.Store`, `engine.Supervisor`, `engine.InstallEngine`
- Produces:
  - `engine.CompareSemver(a, b string) int` and `engine.IsLegacyEngineTag(tag string) bool` (`< v0.2.0`)
  - `engine.LatestReleaseTag(ctx context.Context, repo string) (string, error)`
  - `engine.Supervisor.SetPIDFile(path string)` and `Supervisor.StopAndWait(timeout time.Duration) error`
  - `app.Readiness.EngineVersion string`, `app.App.EngineVersion() string`, `app.App.EngineSupportsNativeLongForm() bool`
  - `app.SetupOptions{UpgradeEngine bool}` and `(a *App) RunSetupWithOptions(opts SetupOptions) error`
  - `POST /api/setup` accepting optional JSON `{"upgrade_engine": bool}` and `GET /api/engine/latest` returning `{"installed": "...", "latest": "...", "update_available": bool}`

- [ ] **Step 1: Write failing unit tests for semver comparison, legacy detection, PID cleanup, and upgrade flow**
  - In `internal/engine/release_test.go`:
    - `TestCompareSemverAndLegacy`: asserts `CompareSemver("v0.2.0", "v0.1.1") > 0`, `CompareSemver("v0.1.1", "v0.1.0") > 0`, `CompareSemver("v0.2.0", "v0.2.0") == 0`, `IsLegacyEngineTag("v0.1.0") == true`, `IsLegacyEngineTag("v0.1.1") == true`, `IsLegacyEngineTag("v0.2.0") == false`, `IsLegacyEngineTag("") == false`.
  - In `internal/engine/supervisor_test.go`:
    - `TestSupervisorPIDFileAndUnmanagedPortError`: verifies writing/reading `<tmp>/engine.pid`, clearing on `Stop()`, and verifies `StopAndWait` returns a descriptive error containing `"unmanaged"` when a live TCP listener on a test port is NOT owned by `s.cmd` or `<tmp>/engine.pid`.
  - In `internal/app/app_test.go`:
    - `TestEngineDirPrefersHighestSemver`: creates temp `<data>/engine/v0.1.0/bin/orbiq-server[.exe]` (newer mtime) and `<data>/engine/v0.2.0/bin/orbiq-server[.exe]` (older mtime), asserts `a.EngineDir()` picks `v0.2.0`, `a.EngineVersion() == "v0.2.0"`, and `a.EngineSupportsNativeLongForm() == true`; also asserts `ORBIQ_CLIENT_CHUNK=1` flips `EngineSupportsNativeLongForm()` to `false`, and a lone `v0.1.0` dir yields `EngineSupportsNativeLongForm() == false`.

- [ ] **Step 2: Run Go tests to verify they fail**
  - Run: `go test ./internal/engine/... ./internal/app/... -v`
  - Expected: FAIL to compile (`CompareSemver`, `IsLegacyEngineTag`, `SetPIDFile`, `EngineVersion`, `EngineSupportsNativeLongForm` undefined).

- [ ] **Step 3: Implement semver helpers & `LatestReleaseTag` in `internal/engine/release.go`**
  - Add `CompareSemver(a, b string) int` (parses optional `v` prefix + `major.minor.patch`, returns `-1/0/1`, non-semver compares below valid semver).
  - Add `IsLegacyEngineTag(tag string) bool` returning `true` only when `tag` parses as valid semver strictly `< v0.2.0`.
  - Add `LatestReleaseTag(ctx context.Context, repo string) (string, error)` delegating to `findRelease(ctx, repo, "")`.

- [ ] **Step 4: Implement managed `<data>/engine.pid` tracking & `StopAndWait` in `internal/engine/supervisor.go`**
  - Add `pidFile string` + `SetPIDFile(path string)` on `Supervisor`.
  - On `run()` after `cmd.Start()`, write JSON `{"pid": cmd.Process.Pid, "port": spec.Port, "binary": spec.Binary}` to `pidFile`; remove on `handleExit` / `Stop`.
  - On `Start()` when adopting a running engine on `spec.Port`, read `pidFile`: if port matches and PID > 0, store `s.st.PID = rec.PID` (adopted-managed).
  - In `Stop()`: terminate `s.cmd.Process` if non-nil, else if `s.st.PID > 0` (adopted from our `pidFile`), call `os.FindProcess(pid)` + `proc.Kill()` and remove `pidFile`.
  - Add `StopAndWait(timeout time.Duration) error`: calls `Stop()`, polls TCP dial/Health until port closes or timeout; if port is still occupied after timeout, returns `fmt.Errorf("port %d is still held by an unmanaged orbiq-server; stop it first", s.spec.Port)`.

- [ ] **Step 5: Wire semver selection, `EngineVersion`, `EngineSupportsNativeLongForm`, and `RunSetupWithOptions` in `internal/app/app.go` & `internal/api/api.go`**
  - In `app.New()`: call `a.Sup.SetPIDFile(filepath.Join(cfg.DataDir(), "engine.pid"))`.
  - In `a.EngineDir()`: sort discovered dirs by `engine.CompareSemver(aTag, bTag)` descending, breaking ties by mtime descending.
  - Add `EngineVersion() string` (returns basename tag of `EngineDir()` when managed under `<data>/engine`, else `""`) and `EngineSupportsNativeLongForm() bool` (returns `false` if `os.Getenv("ORBIQ_CLIENT_CHUNK") == "1"` or `engine.IsLegacyEngineTag(a.EngineVersion())`, else `true`).
  - Add `EngineVersion string `json:"engine_version,omitempty"`` to `Readiness`.
  - Add `SetupOptions{UpgradeEngine bool}` + `RunSetupWithOptions(opts SetupOptions) error` (keep `RunSetup()` calling `RunSetupWithOptions(SetupOptions{})`):
    - When `opts.UpgradeEngine && c.EngineURL == "" && c.EngineDir == ""`: call `engine.InstallEngine(ctx, config.DefaultEngineRepo, "", filepath.Join(a.Cfg.DataDir(), "engine"), ...)`. If `c.EngineTag != ""`, clear it via `a.Cfg.Update(func(cfg *config.Config) { cfg.EngineTag = "" })`. If `newDir != prevDir && a.Sup.Status().State != engine.StateStopped`, call `a.Sup.StopAndWait(8 * time.Second)` before `a.StartEngine()`.
  - In `internal/api/api.go`:
    - Update `POST /api/setup` to decode optional `struct{ UpgradeEngine bool `json:"upgrade_engine"` }` (ignoring `io.EOF` for empty POST body) and call `s.A.RunSetupWithOptions(app.SetupOptions{UpgradeEngine: in.UpgradeEngine})`.
    - Register `GET /api/engine/latest`: calls `engine.LatestReleaseTag(ctx, config.DefaultEngineRepo)` with a 5 s timeout, compares against `s.A.EngineVersion()` via `engine.CompareSemver`, returns `{"installed": installed, "latest": latest, "update_available": updateAvail}`.

- [ ] **Step 6: Run Go vet & tests to verify pass**
  - Run: `go vet ./...; go test -count=1 ./internal/engine/... ./internal/app/... -v`
  - Expected: PASS on all tests.

- [ ] **Step 7: Commit**
  - `git add internal/engine internal/app internal/api`
  - `git commit -m "feat(engine,app): add semver engine selection, managed PID cleanup, and v0.2.0 upgrade flow"`

---

### Task 2: Engine v0.2.0 Native Long-Form & 4-Voice LRU Turn Ordering

**Files:**
- Modify: `internal/synth/chunk.go`
- Modify: `internal/synth/chunk_test.go`
- Modify: `internal/synth/service.go`
- Modify: `internal/synth/service_test.go`
- Modify: `internal/app/app.go`

**Interfaces:**
- Consumes: `app.App.EngineSupportsNativeLongForm()` (Task 1)
- Produces:
  - `synth.HasCJK(s string) bool`
  - `synth.Service.NativeLongForm func() bool` (wired in `app.New()`)

- [ ] **Step 1: Write failing tests for CJK detection, native long-form bypass, legacy fallback, and 4-voice LRU ordering**
  - In `internal/synth/chunk_test.go`:
    - `TestHasCJK`: asserts `true` for Chinese, Japanese kana/kanji, Korean hangul, and mixed EN+CJK; `false` for Vietnamese with diacritics, English, Spanish, and audio tags (`[warmly] Xin chào mọi người!`).
  - In `internal/synth/service_test.go`:
    - Start a local `httptest.NewServer` mimicking `orbiq-server` (`/health` + `/v1/audio/speech` recording received `input` strings and voice order in a slice, returning a minimal valid 44.1 kHz WAV).
    - `TestNativeLongFormRoutingAndCJKFallback`:
      - With `NativeLongForm = func() bool { return true }`:
        - Send a 500-char Vietnamese multi-sentence single-speaker block → assert `orbiq-server` receives **1** `/v1/audio/speech` call with the full unchunked text!
        - Send a 180-char Chinese block (`HasCJK == true`) → assert `orbiq-server` receives **>= 2** Go-chunked calls!
      - With `NativeLongForm = func() bool { return false }` (legacy `< v0.2.0` engine):
        - Send the same 500-char Vietnamese block → assert `orbiq-server` receives **>= 2** Go-chunked calls!
    - `TestDialogueFourVoiceLRUOrdering`:
      - With `NativeLongForm = func() bool { return true }` and 3 distinct voices in turns `[A, B, C, A]` → assert engine calls occur in natural script order `[A, B, C, A]`!
      - With `NativeLongForm = func() bool { return true }` and 5 distinct voices in turns `[A, B, C, D, E, A]` → assert engine calls group `A` together (exceeds 4-slot LRU cache)!
      - With `NativeLongForm = func() bool { return false }` and 2 distinct voices `[A, B, A]` → assert engine calls group by voice (`[A, A, B]`)!

- [ ] **Step 2: Run synth tests to verify they fail**
  - Run: `go test -count=1 ./internal/synth/... -v`
  - Expected: FAIL (`HasCJK` / `NativeLongForm` undefined).

- [ ] **Step 3: Implement `HasCJK` in `internal/synth/chunk.go` and native long-form + 4-voice LRU scheduling in `internal/synth/service.go` & `internal/app/app.go`**
  - Add `HasCJK(s string) bool` checking `unicode.Han`, `Hiragana`, `Katakana`, `Hangul`.
  - In `synth.Service`: add `NativeLongForm func() bool` and helper `(s *Service) nativeLongForm() bool` (returns `true` if nil, else `s.NativeLongForm()`).
  - Define `const engineRefCacheSlots = 4`.
  - In `Service.run()`:
    - For each block: if `s.nativeLongForm() && !HasCJK(b.Text)`, set `c = []string{b.Text}`, else `c = Chunk(b.Text)`.
    - Count distinct `voice.ID` across `plans`. If `s.nativeLongForm() && distinctVoices <= engineRefCacheSlots`, iterate `plans` in natural index order `0..len(plans)-1`; otherwise keep `voiceOrder(..., s.warmVoice())` grouping.
  - In `internal/app/app.go` (`New()`): set `a.Synth.NativeLongForm = a.EngineSupportsNativeLongForm`.

- [ ] **Step 4: Run Go vet & full Go tests**
  - Run: `go vet ./...; go test -count=1 ./... -v`
  - Expected: PASS on all packages.

- [ ] **Step 5: Commit**
  - `git add internal/synth internal/app/app.go`
  - `git commit -m "feat(synth): use engine v0.2.0 native long-form and 4-voice LRU cache with CJK/legacy fallback"`

---

### Task 3: Modular 4-Resource MCP Server & Clean Tool Surface

**Files:**
- Modify: `internal/webui/embed.go`
- Modify: `internal/mcpserver/backend.go`
- Modify: `internal/mcpserver/apps.go`
- Modify: `internal/mcpserver/tools.go`
- Create: `internal/mcpserver/tools_test.go`
- Modify: `cmd/orbiq-mcp/main.go`
- Modify: `tools/mcpcheck/main.go`

**Interfaces:**
- Consumes: `app.SetupOptions`, `app.Readiness.EngineVersion` (Task 1)
- Produces:
  - `webui.WidgetHTML(name string) []byte` and `webui.Widgets() map[string][]byte` (keys: `"player"`, `"composer"`, `"voices"`, `"clone"`)
  - `mcpserver.Options{Widgets map[string][]byte, PlayerHTML []byte}`
  - `mcpserver.ComposerURI = "ui://orbiq/composer.html"`, `VoicesURI = "ui://orbiq/voices.html"`, `CloneURI = "ui://orbiq/clone.html"`, `PlayerURI = "ui://orbiq/player.html"`
  - `Backend.Setup(ctx context.Context, upgradeEngine bool) error`
  - `StudioInput` embedding `SamplingInput` (carried as `sampling` in `open_studio` `StructuredContent`)
  - `SetupInput{UpgradeEngine bool `json:"upgrade_engine,omitempty"`}`

- [ ] **Step 1: Write failing tests in `internal/mcpserver/tools_test.go`**
  - Create a lightweight in-memory `fakeBackend` implementing `mcpserver.Backend`.
  - Connect an in-memory `mcp.NewInMemoryTransports()` client to `mcpserver.New(fake, mcpserver.Options{Widgets: map[string][]byte{"player": ..., "composer": ..., "voices": ..., "clone": ...}})`:
    - `TestModularMCPAppResourcesAndToolMetadata`:
      - Asserts `ListResources` returns exactly 4 `ui://` resources (`player.html`, `composer.html`, `voices.html`, `clone.html`), each reading back its own distinct HTML with MIME `text/html;profile=mcp-app` and `prefersBorder: false` (plus `microphone` permission on `clone.html`).
      - Asserts `text_to_speech` and `text_to_dialogue` point to `ui://orbiq/player.html`.
      - Asserts `open_studio` points to `ui://orbiq/composer.html` with title `"Speech composer"`.
      - Asserts `search_voices` points to `ui://orbiq/voices.html`.
      - Asserts `open_voice_lab` points to `ui://orbiq/clone.html` with title `"Voice clone"`.
      - Asserts `get_voice`, `voice_clone`, `list_models`, `check_status`, `setup_engine`, `get_history`, `play_audio` have **NO** `ui.resourceUri`!
      - Asserts app-only tools (`get_audio_clip`, `get_voice_sample`, `create_voice`) have `Meta["ui"]["visibility"] == ["app"]` and **NO** `resourceUri` key.
    - `TestOpenStudioSamplingPassthroughAndSetupUpgrade`:
      - Calls `open_studio` with `{text: "Hello", temperature: 0.55, seed: 99}` → asserts `StructuredContent` includes `blocks` and `sampling` (`temperature: 0.55`, `seed: 99`).
      - Calls `search_voices` → asserts `StructuredContent` includes `model` (`viewModel`) alongside `voices`.
      - Calls `setup_engine` with `{upgrade_engine: true}` → asserts `fakeBackend.Setup` received `upgradeEngine == true`.

- [ ] **Step 2: Run mcpserver tests to verify they fail**
  - Run: `go test -count=1 ./internal/mcpserver/... -v`
  - Expected: FAIL to compile (`Options.Widgets` / `ComposerURI` / `Setup(ctx, bool)` mismatch).

- [ ] **Step 3: Update `internal/webui/embed.go`, `internal/mcpserver/{backend,apps,tools}.go`, `cmd/orbiq-mcp/main.go`, `tools/mcpcheck/main.go`**
  - `internal/webui/embed.go`: add `WidgetHTML(name string) []byte` and `Widgets() map[string][]byte` reading `widget/{player,composer,voices,clone}.html`; keep `PlayerHTML()` returning `WidgetHTML("player")`.
  - `internal/mcpserver/backend.go`: update `Setup(ctx context.Context, upgradeEngine bool) error` on `Backend`, `LocalBackend` (`RunSetupWithOptions`), and `RemoteBackend` (POST JSON `{"upgrade_engine": upgradeEngine}`).
  - `internal/mcpserver/apps.go`:
    - Replace `StudioURI` / `LabURI` with `ComposerURI = "ui://orbiq/composer.html"`, `VoicesURI = "ui://orbiq/voices.html"`, `CloneURI = "ui://orbiq/clone.html"`.
    - Delete `withView()`; register each resource directly from `widgets[v.key]` when non-empty.
    - Update `open_studio` (`Title: "Speech composer"`, `StudioInput` embedding `SamplingInput`, returning `sampling` map in `StructuredContent` when any sampling override was passed) and `open_voice_lab` (`Title: "Voice clone"`).
  - `internal/mcpserver/tools.go`:
    - Update `Options` to accept `Widgets map[string][]byte` + legacy `PlayerHTML []byte`.
    - Detach `get_voice` from `VoicesURI` (`getVoiceTool.Meta` omitted).
    - Fix `appOnlyMeta()` to `mcp.Meta{"ui": map[string]any{"visibility": []string{"app"}}}` (no `resourceUri`).
    - Include `"model": h.viewModel(ctx)` in `searchVoices` `StructuredContent`.
    - Update `setupEngine` to take `SetupInput{UpgradeEngine bool}` and pass to `h.b.Setup(ctx, in.UpgradeEngine)`.
    - Include `r.EngineVersion` in `checkStatus` and `listModels`, and update `instructions` / `ttsTool` descriptions to reflect `orbiq-engine v0.2.0` (`~3× real time`, native long-form & anti-loop).
  - `cmd/orbiq-mcp/main.go`: pass `mcpserver.Options{Widgets: webui.Widgets()}` in `runServe` and `runStdio`.
  - `tools/mcpcheck/main.go`: read and verify all 4 `ui://orbiq/{player,composer,voices,clone}.html` resources are non-empty and `< 450 * 1024` bytes.

- [ ] **Step 4: Run Go vet & full Go tests**
  - Run: `go vet ./...; go test -count=1 ./... -v`
  - Expected: PASS on all packages including `internal/mcpserver`.

- [ ] **Step 5: Commit**
  - `git add internal/webui/embed.go internal/mcpserver cmd/orbiq-mcp/main.go tools/mcpcheck/main.go`
  - `git commit -m "feat(mcpserver): serve 4 independent inline MCP App resources and tighten tool metadata"`

---

### Task 4: Quiet Inline Visual CSS, Capability-Aware Bridge & 4-Entry Widget Build Pipeline

**Files:**
- Modify: `web/widget/ui.css`
- Modify: `web/widget/bridge.ts`
- Modify: `web/widget/bridge.test.mjs`
- Create: `web/player.html` (update), `web/composer.html`, `web/voices.html`, `web/clone.html`
- Create: `web/widget/entry-player.ts`, `web/widget/entry-composer.ts`, `web/widget/entry-voices.ts`, `web/widget/entry-clone.ts`
- Modify: `web/vite.widget.config.ts`
- Create: `web/scripts/build-widgets.mjs`
- Modify: `web/package.json`
- Modify: `web/dev/host.html`, `web/dev/host.ts`

**Interfaces:**
- Consumes: `web/widget/hostStyles.ts` (`filterHostStyleVariables`)
- Produces:
  - `hostCaps` reactive ref (`{ message: boolean; openLinks: boolean; updateModelContext: boolean; serverTools: boolean }`) + `parseHostCapabilities(raw: unknown)` exported from `web/widget/hostStyles.ts` (or `web/widget/bridge.ts` re-exporting from `hostStyles.ts` so Node tests stay dependency-free!)
  - `npm.cmd run build:widget` building all 4 standalone HTML bundles into `internal/webui/widget/{player,composer,voices,clone}.html`
  - Quiet `.w-card` and `.w-head` classes in `web/widget/ui.css`

- [ ] **Step 1: Write failing unit tests for `parseHostCapabilities` in `web/widget/bridge.test.mjs`**
  - Assert `parseHostCapabilities(undefined)` returns `{ message: false, openLinks: false, updateModelContext: false, serverTools: false }`.
  - Assert `parseHostCapabilities({ message: {}, openLinks: {}, serverTools: {} })` returns `{ message: true, openLinks: true, updateModelContext: false, serverTools: true }`.
  - Keep existing `filterHostStyleVariables` assertions intact.

- [ ] **Step 2: Run widget unit tests to verify fail**
  - Run: `Push-Location web; node --test widget/bridge.test.mjs; Pop-Location`
  - Expected: FAIL (`parseHostCapabilities` not exported).

- [ ] **Step 3: Implement `parseHostCapabilities` in `web/widget/hostStyles.ts` and streamline `web/widget/bridge.ts`**
  - Add `HostCapabilities` type and `parseHostCapabilities(raw: unknown): HostCapabilities` in `web/widget/hostStyles.ts`.
  - In `web/widget/bridge.ts`:
    - Remove `View`, `TOOL_VIEWS`, and `initialView()`.
    - Add `export const hostCaps = ref<HostCapabilities>(parseHostCapabilities(undefined))` populated inside `connect()` from `app.getHostCapabilities()`.
    - Keep `connect()`, `connected`, `connectError`, `toolName`, `toolInput`, `toolResult`, `cancelled`, `call`, `voiceSample`, `generationAudio`, `synthesize`, `say`, `shareContext`, `has`, `claimPlayback`, `applyDocumentTheme`, `applyHostFonts`, and filtered `applyHostStyleVariables`.

- [ ] **Step 4: Refine `web/widget/ui.css` to the quiet inline studio surface**
  - Replace full-card `var(--mesh)` + `var(--grain)` `.w-card::before` noise with clean neutral-warm frosted card (`background: radial-gradient(60% 100% at 12% 0%, rgb(138 180 62 / 0.08), transparent 70%), var(--surface-solid)` in Light, `rgb(154 196 74 / 0.08)` in Dark), `border-radius: 14px`, `padding: 12px 14px`, `border: 1px solid var(--line)`.
  - Add reusable `.w-head` (`display: flex; align-items: center; gap: 8px; min-height: 22px`), `.w-head-title` (`font-size: 12.5px; font-weight: 600; color: var(--ink-2)`), `.w-head-meta` (`margin-left: auto; font-size: 11.5px; color: var(--ink-3)`).
  - Tone down inline `.tk-dir`, `.tk-sfx`, `.tk-scope` highlights in widget context so tags read softly without rainbow glare.

- [ ] **Step 5: Wire 4-entry Vite single-file build & dev harness**
  - Update `web/player.html` and create `web/composer.html`, `web/voices.html`, `web/clone.html` pointing to `/widget/entry-{player,composer,voices,clone}.ts`.
  - Create `web/widget/entry-{player,composer,voices,clone}.ts` (each importing `tokens.css`, `ui.css`, calling `void connect()`, and mounting its single panel component; create minimal stub `Composer.vue` / `Clone.vue` only if needed or defer running `build:widget` until Task 5 & 6 — wait: run `node --test widget/bridge.test.mjs` right now to verify Step 3 passes!).
  - Update `web/vite.widget.config.ts` to read `const entry = process.env.WIDGET_ENTRY || 'player'` and resolve `rollupOptions.input` to `${entry}.html` with `publicDir: false` and `emptyOutDir: false`.
  - Create `web/scripts/build-widgets.mjs` that removes stale `*.html` in `../internal/webui/widget/` (preserving `.keep`) and runs `vite build --config vite.widget.config.ts` for `['player', 'composer', 'voices', 'clone']`, printing each output size and failing if any file exceeds `450 * 1024` bytes!
  - Update `web/package.json`: `"build:widget": "node scripts/build-widgets.mjs"` and `"build": "vue-tsc --noEmit && vite build && node scripts/build-widgets.mjs"`.
  - Update `web/dev/host.html` and `web/dev/host.ts` to map `text_to_dialogue`/`text_to_speech` -> `/player.html`, `open_studio` -> `/composer.html`, `search_voices` -> `/voices.html`, `open_voice_lab` -> `/clone.html` (and pass mock `hostCapabilities` matching real hosts).

- [ ] **Step 6: Run widget unit tests to verify pass**
  - Run: `Push-Location web; node --test widget/bridge.test.mjs; Pop-Location`
  - Expected: PASS (all tests in `bridge.test.mjs`).

- [ ] **Step 7: Commit**
  - `git add web/widget/hostStyles.ts web/widget/bridge.ts web/widget/bridge.test.mjs web/widget/ui.css web/widget/entry-*.ts web/player.html web/composer.html web/voices.html web/clone.html web/vite.widget.config.ts web/scripts/build-widgets.mjs web/package.json web/dev`
  - `git commit -m "feat(widget): add quiet inline styles, host capability bridge, and 4-entry widget build"`

---

### Task 5: Streamlined `Player.vue` & Focused `Composer.vue` Inline Panels

**Files:**
- Modify: `web/widget/Player.vue`
- Create: `web/widget/Composer.vue`

**Interfaces:**
- Consumes: `bridge.ts` (`hostCaps`, `toolInput`, `toolResult`, `call`, `synthesize`, `generationAudio`, `say`, `shareContext`, `claimPlayback`), `BrandMark.vue`, `VoiceOrb.vue`, `Waveform.vue`, `MiniPlayer.vue`, `VoiceSelect.vue`, `tags.ts`
- Produces:
  - Standalone `Player.vue` (`ui://orbiq/player.html`, ~100–170 px resting)
  - Standalone `Composer.vue` (`ui://orbiq/composer.html`, strictly Voice + Script + `+ Tag` drawer + Generate + single compact take strip, silent sampling pass-through)

- [ ] **Step 1: Redesign `web/widget/Player.vue` into a compact, single-purpose audio card**
  - Remove `VoiceSelect` import, `swapOpen`, `voices`, `swapVoice`, `openSwap`, `applySwap` (no inline voice-swap form bloat!).
  - Compact layout inside `.w-wrap > .w-card`:
    - Top meta strip: overlapping `VoiceOrb`s (24 px, with `:name`) + speaker names + tabular `duration · speed× · model` + spacer + icon-only `Regenerate` button + icon-only `Open in Playground` button (gated on `hostCaps.openLinks && res?.playground_url`).
    - Audio row: 36 px circular Play/Pause button + interactive `Waveform` (`:height="34"`) + tabular clock.
    - Subtle transcript section: 1–2 muted lines directly below for short single-speaker text (`<= 140` chars), or compact `"Transcript (N turns)"` collapse toggle for dialogues/long scripts.
    - Clean `waiting` / `generating` / `error` inline states without bloated padding.

- [ ] **Step 2: Author focused `web/widget/Composer.vue`**
  - Strictly **Voice(s) + Script + `+ Tag` + Generate**:
    - Minimal `.w-head`: `<BrandMark :size="16" />` + `Composer` + muted `modelLabel`.
    - Compact offline notice only if `model && !model.ready`.
    - Speaker block(s): clean editor card with compact `VoiceSelect` pill + `×` remove (when `> 1` block) + tag-highlighted auto-growing textarea (`Ctrl/Cmd+Enter` to generate, `MAX = 10000`).
    - Single-row toolbar:
      - Left: `+ Tag` toggle button (when `has(model, 'audio_tags')`) + `+ Speaker` button (when `has(model, 'dialogue')`).
      - Right: quiet char count + primary `Generate` button.
    - Compact inline **Tag Drawer** (rendered ONLY when `tagsOpen === true`, closes on `Esc` or clicking `+ Tag` again): 3 clean rows (*Delivery* 8 items, *Sound* 6 items, *Scope* 5 items) with quiet neutral chips (`.tag-chip` using `--surface-2` + `1px solid var(--line)`, NOT rainbow backgrounds!).
    - **Silent sampling pass-through:** Capture optional `initial.sampling` overrides (e.g. `temperature`, `top_p`, `top_k`, `repetition_penalty`, `seed`) from `toolResult.structuredContent` and forward them in `synthesize(script, extra)`—rendering **zero** sliders, Seed inputs, or Settings panels!
    - **Compact result preview strip (rendered ONLY after generating):** One single sleek take strip (`MiniPlayer` autoplay + `duration · speed×` + optional tiny `Take N/M ‹ ›` switcher when `takes.length > 1` + `Share` button gated on `hostCaps.message`).
    - Handle initial data from `toolResult` (watching `toolResult` with fallback `call('open_studio')` only if opened with empty payload and no voices yet). Zero tab bar, zero links to Voices/Lab!

- [ ] **Step 3: Verify TypeScript compiles cleanly on `Player.vue` & `Composer.vue`**
  - Run: `Push-Location web; npm.cmd run typecheck; Pop-Location`
  - Expected: Exit code 0 (or zero errors in `Player.vue` and `Composer.vue`; finish Task 6 before full `build:widget` if `Clone.vue` is not created yet).

- [ ] **Step 4: Commit**
  - `git add web/widget/Player.vue web/widget/Composer.vue`
  - `git commit -m "feat(widget): create streamlined Player and focused Composer inline panels"`

---

### Task 6: Standalone `Voices.vue` & `Clone.vue` Panels + Retire Monolithic `Root.vue`

**Files:**
- Modify: `web/widget/Voices.vue`
- Create: `web/widget/Clone.vue`
- Delete: `web/widget/Root.vue`, `web/widget/Studio.vue`, `web/widget/Lab.vue`, `web/widget/main.ts`

**Interfaces:**
- Consumes: `bridge.ts` (`hostCaps`, `toolResult`, `call`, `voiceSample`, `generationAudio`, `synthesize`, `say`, `shareContext`, `claimPlayback`), `BrandMark.vue`, `VoiceOrb.vue`, `MiniPlayer.vue`, `audio.ts`, `samples.ts`, `format.ts`
- Produces:
  - Standalone `Voices.vue` (`ui://orbiq/voices.html`)
  - Standalone `Clone.vue` (`ui://orbiq/clone.html`)
  - Clean 4-bundle widget build passing size budget (`< 450 KB` raw / `< 140 KB` gzip each)

- [ ] **Step 1: Redesign `web/widget/Voices.vue` as a clean standalone voice browser**
  - Minimal `.w-head`: `<BrandMark :size="16" />` + `Voices` + count pill (`all.length`).
  - Compact search input + language filter chips (`All`, `Vietnamese`, `English`, ...).
  - Capped scrollable list (`max-height: 310px`):
    - Each row: interactive Play/Pause `VoiceOrb` button (34 px, monogram + subtle play/pause indicator + pulsing halo while playing, lazy-fetches `voiceSample(v.voice_id)` into a single shared `<audio>` element with `claimPlayback`) + voice name + muted language pill + `Selected` badge + 1-line truncated description + quiet reference duration (`0:08`) + right-aligned `Use` button (gated on `hostCaps.message || hostCaps.updateModelContext`).
    - Clicking row body expands compact **read-only** details: neutral tag chips + NFC `ref_text` quote.
  - **Delete** all `"Try a line"` trial inputs/generation, wide row `MiniPlayer` waveforms, `"Clone a voice"` button, `"Open in studio"` button, and `onActivated` `<KeepAlive>` hooks.
  - Hydrate from `toolResult.structuredContent` (falling back to `call('search_voices')` if needed).

- [ ] **Step 2: Author focused `web/widget/Clone.vue` (replacing `Lab.vue`)**
  - Minimal `.w-head`: `<BrandMark :size="16" />` + `Voice clone` + subtle `5–15 s` hint.
  - Step 1: `Upload` | `Record` toggle + dropzone/file input OR record bar with language-matched reading script, timer, level meter -> once loaded, compact `MiniPlayer` preview + quality pill + `×` clear.
  - Step 2: 2-column `Name` + `Language` row + 2-row `Transcript` textarea + error line + `Create voice` button (omit Description field for minimal height; pass `description: ''` to `create_voice`).
  - Created confirmation state: compact `VoiceOrb` + name/lang/duration + 1-line quick audition (`tryText` + `Test` → `MiniPlayer`) + `Use in chat` button (gated on `hostCaps.message`) + `Clone another` reset button.
  - Zero tab bar, zero `"Open in studio"` / `"Browse voices"` jump links!

- [ ] **Step 3: Delete retired monolithic widget files**
  - Remove `web/widget/Root.vue`, `web/widget/Studio.vue`, `web/widget/Lab.vue`, `web/widget/main.ts`.

- [ ] **Step 4: Run full Node tests, typecheck, and 4-entry widget build + size verification**
  - Run:
    ```powershell
    Push-Location web
    node --test src/lib/orb.test.mjs src/lib/sampling.test.mjs widget/bridge.test.mjs
    npm.cmd run build
    Pop-Location
    Get-ChildItem internal\webui\widget | Select-Object Name, Length
    ```
  - Expected:
    - All Node unit tests PASS.
    - `vue-tsc --noEmit`, Playground build, and `build-widgets.mjs` exit 0.
    - `internal/webui/widget/` contains `.keep`, `player.html`, `composer.html`, `voices.html`, `clone.html`, each `< 460800` bytes (`< 450 KB` raw) and zero references to `Root.vue` or `[Studio | Voices | Voice lab]`.

- [ ] **Step 5: Commit**
  - `git add web/widget internal/webui/widget`
  - `git commit -m "feat(widget): ship standalone Voices and Clone panels and retire tabbed Root shell"`

---

### Task 7: Playground `EngineView` Upgrade UI, Docs Sync, Full Build & Visual QA

**Files:**
- Modify: `web/src/lib/api.ts`
- Modify: `web/src/views/EngineView.vue`
- Modify: `README.md`
- Rebuild: `internal/webui/dist/`, `internal/webui/widget/`, `bin/orbiq-mcp.exe`

**Interfaces:**
- Consumes: `Readiness.engine_version`, `POST /api/setup` (`{upgrade_engine: true}`), `GET /api/engine/latest` (Task 1)
- Produces: Complete built Go binary with all 4 embedded standalone inline panels + updated Playground + verified visual screenshots

- [ ] **Step 1: Wire engine version & upgrade API in `web/src/lib/api.ts` and `web/src/views/EngineView.vue`**
  - In `web/src/lib/api.ts`:
    - Add `engine_version?: string` to `Readiness`.
    - Update `setup(upgradeEngine = false)` to POST `JSON.stringify({ upgrade_engine: upgradeEngine })` when `upgradeEngine` is true (keeping empty POST when false).
    - Add `latestEngine(): Promise<{ installed: string; latest: string; update_available: boolean }>` calling `GET /api/engine/latest`.
  - In `web/src/views/EngineView.vue`:
    - Show installed engine tag pill next to state/model stats when `r.engine_version` is present (e.g. `orbiq-engine v0.2.0`).
    - On mount (non-blocking, silent catch if offline), fetch `api.latestEngine()` when `!r?.external`. If `update_available && latest`, show a clean subtle `"Update to <latest>"` action button next to Start/Stop that calls `api.setup(true)` and refreshes status.

- [ ] **Step 2: Update `README.md` to match the 4 independent inline panels and `orbiq-engine v0.2.0`**
  - Replace the outdated `"Voices, Studio and Voice lab share one tabbed card"` and `"engine keeps only the most recently used reference voice"` / `"~2x real time"` bullets with accurate `v0.2.0` documentation (4 independent inline panels `Player`, `Composer`, `Voices`, `Voice clone`; native long-form + 4-voice LRU cache + `3.4×` RT; `upgrade_engine` option).

- [ ] **Step 3: Run full test suite, web + 4-widget build, Go build, and `mcpcheck`**
  - Run:
    ```powershell
    Push-Location web
    node --test src/lib/orb.test.mjs src/lib/sampling.test.mjs widget/bridge.test.mjs
    npm.cmd run build
    Pop-Location
    go vet ./...
    go test -count=1 ./... -v
    powershell -ExecutionPolicy Bypass -File .\scripts\build.ps1
    ```
  - Run `mcpcheck` against the built binary (on a test port with dummy external `ORBIQ_URL` so it doesn't touch GPU) to confirm all 4 `ui://` resources and tool metadata pass live MCP protocol inspection!

- [ ] **Step 4: Visual & Interactive QA across all 4 standalone MCP inline panels (Light & Dark)**
  - Start built `bin/orbiq-mcp.exe serve` on a test port (`17788`, dummy `ORBIQ_URL`) + Vite dev harness on `15173`.
  - Use the browser subagent to capture & inspect screenshots of ALL 4 standalone inline panels in both Light & Dark modes:
    - `?tool=text_to_dialogue` (`player.html`) — compact horizontal player, zero voice-swap form, crisp waveform + transcript toggle.
    - `?tool=open_studio` (`composer.html`) — strictly Voice + Script + `+ Tag` toggle drawer + `+ Speaker` + `Generate`; zero tabs, zero sliders/Settings, zero 2-row rainbow pills.
    - `?tool=search_voices` (`voices.html`) — standalone voice list, search/lang filter, crisp play button + `Use`, read-only expanded detail; zero tabs, zero "Try a line" studio.
    - `?tool=open_voice_lab` (`clone.html`) — focused Upload/Record + Name/Lang/Transcript + Create; zero tabs, zero cross-panel links.
  - Also verify Playground `EngineView` renders the engine version badge cleanly.

- [ ] **Step 5: Commit**
  - `git add web/src/lib/api.ts web/src/views/EngineView.vue README.md internal/webui`
  - `git commit -m "feat(ui,docs): add EngineView update indicator, sync README, and rebuild 4 modular widgets"`
