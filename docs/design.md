# orbiq-mcp: design

A local "ElevenLabs v4" for Orbiq Engine: one Go binary that ships an MCP server, an MCP App (inline UI in chat hosts) and a web playground, all driving a locally supervised `orbiq-server`.

Model-agnostic by design: everything model-specific (name, vendor, HF repo, file layout, quants, sample rate, capabilities such as `audio_tags` / `voice_clone` / `dialogue`) lives in the catalog in `internal/models`. Config selects a catalog id (`model`, default `drama-3`); status exposes the spec and the full catalog, the UI and MCP tools read names and capabilities from it, and history items record `<model>:<quant>`. Drama-3 (OQ2_M) is the first entry.

## Goals

- `npx`-free, single binary: `orbiq-mcp` (Go, no cgo). Vue UI embedded with `embed.FS`.
- Zero-setup engine: first run downloads the engine release (GitHub `OrbiqLabs/orbiq-engine`) and the model bundle (HF `OrbiqProject/drama-3-OMOE`), verifies sha256, starts `orbiq-server`, keeps the model warm.
- MCP tool surface modeled on the ElevenLabs MCP server (`text_to_speech`, `text_to_dialogue`, `search_voices`, `get_voice`, `voice_clone`, `list_models`, `check_status`, `play_audio`, ...), same env-var conventions (`ORBIQ_MCP_BASE_PATH`, `ORBIQ_MCP_OUTPUT_MODE=files|resources|both`).
- MCP Apps (spec 2026-01-26): `text_to_speech` / `text_to_dialogue` declare `_meta.ui.resourceUri = ui://orbiq/player.html`; the player fetches audio through an app-only tool so audio bytes never enter model context.
- Playground: ElevenLabs v4 layout (sidebar, editor with speaker blocks + audio tags, Settings/History panel, player bar), Claude-like minimalism, grainy mesh-gradient background, matte frosted surfaces, avocado-green palette.

## Non-goals (v1)

Speech-to-text, sound effects, music, agents, cloud accounts, multi-user auth.

## Architecture

```
orbiq-mcp (stdio, launched by Claude/Cursor)  ──HTTP──┐
                                                       ▼
orbiq-mcp serve  (daemon, 127.0.0.1:7788)
  ├─ /            Vue playground (embedded)
  ├─ /api/*       REST + SSE (voices, history, tts jobs, engine status, setup)
  ├─ /mcp         MCP over Streamable HTTP (same tools)
  ├─ job queue    single worker → serialises GPU work, splits long text, concatenates segments
  └─ supervisor   orbiq-server child on 127.0.0.1:7789 (model stays in VRAM)
```

- The stdio server is a thin proxy: it talks to the daemon's REST API and starts the daemon in the background if it is not running, so every chat reuses one warm model.
- `ORBIQ_URL` points the daemon at an existing `orbiq-server` (own build, LAN GPU, remote) and skips the supervisor.
- Data dir `~/.orbiq`: `engine/<version>/`, `models/drama-3-OMOE/`, `voices/<id>/{ref.wav,voice.json}`, `history/<id>.{wav,json}`, `config.json`.

## Synthesis

- Text is split at sentence boundaries into chunks of at most ~220 characters (engine caps a call at 512 audio frames ≈ 24 s); chunks are generated sequentially with the same voice and seed and joined with short silences.
- Dialogue = list of `{voice, text}` blocks; each block is synthesised with its own reference voice and joined with 280 ms gaps (engine accepts one reference per call). Drama-3 understands `[free-form directions]`, `<whisper>…</whisper>`-style scoped tags and inline sounds like `[laughs]`; text is passed through unchanged.
- Parameters exposed (engine names, friendly labels): temperature → "Expressiveness", top_p → "Variety", top_k, repetition_penalty, seed (random or fixed), speed is not supported by the engine and is not shown.

## Calls made without the user (can be revisited)

- Go module `github.com/OrbiqLabs/orbiq-mcp`, Go 1.27, `modelcontextprotocol/go-sdk` v1.9.
- Vue 3 + Vite + TypeScript, no UI kit; fonts Be Vietnam Pro (UI) + Newsreader (display), self-hosted.
- Ports 7788 (daemon) / 7789 (engine). Output WAV 44.1 kHz mono 16-bit (engine native).
- Preset voices: the five sample references from the HF bundle are imported on setup.
