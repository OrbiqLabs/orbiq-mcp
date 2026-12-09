# orbiq-mcp

Local text-to-speech for Claude and other MCP clients, running open speech models on your own NVIDIA GPU through [orbiq-engine](https://github.com/OrbiqLabs/orbiq-engine). Models come from a small built-in catalog, and the first one is Fish Audio **Drama-3**.
It is one Go binary that bundles three things:

- an **MCP server** (stdio and Streamable HTTP) whose tools follow the conventions of ElevenLabs' MCP server: `text_to_speech`, `text_to_dialogue`, `search_voices`, `voice_clone`, …;
- an **MCP App** with four independent, single-purpose inline panels that render inside the chat:
  - **Player** (`ui://orbiq/player.html`): compact waveform player for `text_to_speech` and `text_to_dialogue`, with speaker orbs, tabular telemetry, Regenerate, Open in playground, and a collapsible transcript;
  - **Composer** (`ui://orbiq/composer.html`): focused inline script composer (`open_studio`) with a voice selector per speaker block, an expandable `+ Tag` drawer, `+ Speaker`, and a compact take preview strip;
  - **Voices** (`ui://orbiq/voices.html`): standalone voice library browser (`search_voices`) with search and language filters, inline reference playback, read-only transcript details, and `Use`;
  - **Voice clone** (`ui://orbiq/clone.html`): upload or record 5–15 s of clean speech (`open_voice_lab`), transcribe, create, and audition a cloned voice.

  Each panel renders directly in chat with no tab bar or cross-panel links. Metadata tools (`get_voice`, `check_status`, `list_models`, `get_history`) stay headless JSON/text. Inline views show up in hosts that support MCP Apps, such as Claude Desktop, claude.ai and Antigravity; terminal clients such as Claude Code get the text result only;
- a **web playground** at `http://127.0.0.1:7788` with a multi-speaker editor, audio tags, a voice library with cloning, history and engine management.

Nothing leaves your machine. Neither the playground nor the MCP server needs an API key, and there is no per-character billing.

## Quick start

1. Download `orbiq-mcp` for your platform from [Releases](https://github.com/OrbiqLabs/orbiq-mcp/releases), or build it yourself (see [Build](#build)).
2. Run the setup:

   ```sh
   orbiq-mcp setup
   ```

   The setup does three things:
   - it downloads the [orbiq-engine](https://github.com/OrbiqLabs/orbiq-engine) runtime;
   - it downloads the configured model (by default Drama-3 `OQ2_M`, about 12 GB, one time, resumable and checksum-verified);
   - it installs five sample voices (EN, VI, ES, ZH, JA).

   You can also skip this step and use **Engine → Start setup** in the playground.
3. Open the playground:

   ```sh
   orbiq-mcp serve --open
   ```

Requirements: an NVIDIA GPU and a recent driver; Drama-3 needs 6 GB or more VRAM. The engine picks a memory tier (S/M/H) to fit the GPU. Windows x64 and Linux x64 are supported.

## Use it from Claude

**Claude Desktop**: add this to `claude_desktop_config.json` (Settings → Developer → Edit config), then restart Claude:

```json
{
  "mcpServers": {
    "orbiq": { "command": "C:\\path\\to\\orbiq-mcp.exe", "args": [] }
  }
}
```

**Claude Code**:

```sh
claude mcp add orbiq -- /path/to/orbiq-mcp
# or, against a running daemon:
claude mcp add --transport http orbiq http://127.0.0.1:7788/mcp
```

The stdio server is a thin client. On first use it starts the `orbiq-mcp serve` daemon in the background, so the model stays loaded in VRAM between chats and the playground shows everything Claude generates.

Try asking:

> Read this paragraph as a calm late-night radio host, then make Sunny and Bảo argue about it as a short dialogue.

### Tools

| Tool | What it does |
| --- | --- |
| `text_to_speech` | Speak text with one voice. Saves a WAV (and/or returns it inline) and renders the inline player. |
| `text_to_dialogue` | Multi-speaker dialogue from `inputs: [{text, voice_name}]`, rendered turn by turn and joined. |
| `search_voices` | Browse and filter the local voice library; renders the inline **Voices** panel. |
| `get_voice` | Get details and `ref_text` of one voice by `voice_id` (headless JSON, no UI panel). |
| `open_studio` | Open the inline **Composer** panel (`ui://orbiq/composer.html`), optionally prefilled with text, voice, turns, or silent sampling defaults. |
| `open_voice_lab` | Open the inline **Voice clone** panel (`ui://orbiq/clone.html`) to upload or record a reference and clone it. |
| `voice_clone` | Create a voice from a WAV file (2–30 s; 8–15 s works best) plus its exact transcript. |
| `list_models` | The model catalog, with the loaded model's quant, capabilities, memory tier, VRAM use, and engine version. |
| `check_status` | Engine state, installed engine version, GPU, setup progress, and the playground URL. |
| `setup_engine` | Download missing engine/model/voices, or pass `upgrade_engine: true` to upgrade the managed `orbiq-engine` to the latest release. |
| `get_history` | Recent generations. |
| `play_audio` | Play a WAV through the system speakers. |

Sampling options (`temperature`, `top_p`, `top_k`, `repetition_penalty`, `seed`) are optional on the generation tools. The same text with the same seed and settings reproduces the same take.

## Audio tags

Models with the `audio_tags` capability (Drama-3 among them) follow direction written inline, the same way ElevenLabs v3 does. The playground hides tags and **Add speaker** when the loaded model lacks those capabilities.

| Syntax | Example | Effect |
| --- | --- | --- |
| `[direction]` | `[excited]`, `[barely holding back tears]` | Free-form delivery for the words that follow. Any wording works. |
| `[sound]` | `[laughs]`, `[sighs]`, `[clears throat]`, `[short pause]` | A non-verbal sound placed where it happens. |
| `<scope>…</scope>` | `<whisper>…</whisper>`, `<emphasis>`, `<soft>`, `<fast>`, `<slow>` | Changes only the enclosed words. |

Each speaker block in the playground has its own voice. **Add speaker** turns the script into a dialogue.

## Configuration

Settings live in `~/.orbiq/config.json` and can be changed on the Engine page. Environment variables override them:

| Variable | Default | |
| --- | --- | --- |
| `ORBIQ_HOME` | `~/.orbiq` | data directory (engine, model, voices, history) |
| `ORBIQ_LISTEN` | `127.0.0.1:7788` | daemon address (playground, `/api`, `/mcp`) |
| `ORBIQ_MODEL` | `drama-3` | model id from the catalog (`internal/models`) |
| `ORBIQ_MODEL_DIR` | `<home>/models/<model>` | use an existing model bundle |
| `ORBIQ_ENGINE_DIR` | managed | use an existing engine build (`bin/orbiq-server`) |
| `ORBIQ_URL` | — | attach to an orbiq-server you run yourself |
| `ORBIQ_QUANT` | the model's default | model quant |
| `ORBIQ_MCP_BASE_PATH` | `~/Desktop` | where MCP tools save WAV files |
| `ORBIQ_MCP_OUTPUT_MODE` | `files` | `files`, `resources` (inline audio) or `both` |

The daemon only accepts loopback connections, and it rejects cross-origin writes.

## How it works

```
Claude ──stdio──▶ orbiq-mcp (stdio) ──HTTP──▶ orbiq-mcp serve :7788 ──HTTP──▶ orbiq-server :7789 (GPU)
                                               ├─ /        playground (Vue, embedded)
                                               ├─ /api     REST + SSE events
                                               └─ /mcp     MCP over Streamable HTTP
```

- One FIFO worker serialises GPU work, and every client shares the same queue and history.
- On `orbiq-engine v0.2.0+` (`~3.4×` real time on a 6 GB GPU), VI/EN/Latin single-speaker blocks are sent directly to the engine's native `LongFormSynthesizer` (rolling `[Reference 2]` prosody continuity, `DecodeGuard` anti-loop retries, and cosine crossfades). CJK scripts and legacy `< v0.2.0` engines (or `ORBIQ_CLIENT_CHUNK=1`) still use Go-side sentence chunking with raised-cosine crossfades.
- `orbiq-engine v0.2.0` caches up to **4 reference voices** in its LRU `RefPrefixCache`. Multi-speaker dialogues with `<= 4` distinct voices run in natural turn order without forced voice grouping; dialogues with `> 4` voices (or on `< v0.2.0` engines) group turns by voice first to minimize prefill overhead.
- Generated audio is 44.1 kHz mono WAV.
- Adding a model means adding one entry to `internal/models`: its name, vendor, Hugging Face repo, file layout, quants and capabilities. The daemon, MCP tools, playground and player read everything model-specific from there, and each history item records the model that rendered it.

More detail is in [`docs/design.md`](docs/design.md).

## Build

You need Go 1.25+ and Node 20+.

```sh
cd web && npm ci && npm run build && cd ..   # playground -> internal/webui/dist, 4 inline widgets -> internal/webui/widget
go build -o bin/orbiq-mcp ./cmd/orbiq-mcp
```

On Windows, `./scripts/build.ps1` does both steps, and `-Release vX.Y.Z` packages Windows, Linux and macOS zips into `dist/`.
The built UI is committed, so `go install github.com/OrbiqLabs/orbiq-mcp/cmd/orbiq-mcp@latest` gives a complete binary.

For UI development, run `npm run dev` in `web/` with a daemon on `:7788`. Vite proxies `/api` and `/mcp` to the daemon.
`web/dev/host.html` is a small MCP Apps host harness that routes each tool to its standalone widget HTML and forwards tool calls to the daemon's `/mcp` (with mock fallback when offline). Pick the panel with `?tool=`: `text_to_speech`, `text_to_dialogue` (replays the latest generation), `open_studio`, `search_voices`, or `open_voice_lab`.
`go run ./tools/mcpcheck -stdio bin/orbiq-mcp.exe -gen` runs an end-to-end smoke test over either transport.

## License

Apache-2.0. Model weights are distributed under their own licenses; see each model's repository.
