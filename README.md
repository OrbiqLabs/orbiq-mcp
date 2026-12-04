# orbiq-mcp

Local text-to-speech for Claude and other MCP clients, running open speech models on your own NVIDIA GPU through [orbiq-engine](https://github.com/OrbiqLabs/orbiq-engine). Models come from a small built-in catalog, and the first one is Fish Audio **Drama-3**.
It is one Go binary that bundles three things:

- an **MCP server** (stdio and Streamable HTTP) whose tools follow the conventions of ElevenLabs' MCP server: `text_to_speech`, `text_to_dialogue`, `search_voices`, `voice_clone`, …;
- an **MCP App** with four inline views that render inside the chat:
  - **Player** (`ui://orbiq/player.html`): each generated take with a waveform, its transcript, Regenerate, Change voice and Open in playground;
  - **Voices** (`ui://orbiq/voices.html`): search and filter the library, play each reference, try a line in any voice, and hand the pick back to the chat;
  - **Studio** (`ui://orbiq/studio.html`): a multi-speaker editor with a voice picker per block, an audio-tag palette, temperature and seed, and a list of takes to compare;
  - **Voice lab** (`ui://orbiq/voice-lab.html`): upload or record a reference, listen back, name it, clone it and audition the new voice right away.

  Voices, Studio and Voice lab share one tabbed card, so the user can move between them without another prompt. Inline views show up in hosts that support MCP Apps, such as Claude Desktop, claude.ai and Antigravity; terminal clients such as Claude Code get the text result only;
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
| `search_voices` / `get_voice` | Browse the local voice library; renders the Voices view. |
| `open_studio` | Open the Studio view, optionally prefilled with text, a voice or dialogue turns. |
| `open_voice_lab` | Open the Voice lab to upload or record a reference and clone it. |
| `voice_clone` | Create a voice from a WAV file (2–30 s; 8–15 s works best) plus its exact transcript. |
| `list_models` | The model catalog, with the loaded model's quant, capabilities and memory tier. |
| `check_status` | Engine, GPU, setup progress and the playground URL. |
| `setup_engine` | Download the engine and model when they are missing. |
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
- Long text is split at sentence boundaries, and a leading `[direction]` is carried into each later chunk. Chunks are joined with short raised-cosine crossfades.
- The engine keeps only the most recently used reference voice encoded. Dialogue turns are therefore rendered grouped by voice, starting with the voice that is already warm, and put back in script order afterwards. This keeps voice switches, and their prefill cost, to a minimum.
- Generated audio is 44.1 kHz mono WAV.
- Adding a model means adding one entry to `internal/models`: its name, vendor, Hugging Face repo, file layout, quants and capabilities. The daemon, MCP tools, playground and player read everything model-specific from there, and each history item records the model that rendered it.

More detail is in [`docs/design.md`](docs/design.md).

## Build

You need Go 1.25+ and Node 20+.

```sh
cd web && npm ci && npm run build && cd ..   # playground -> internal/webui/dist, player -> internal/webui/widget
go build -o bin/orbiq-mcp ./cmd/orbiq-mcp
```

On Windows, `./scripts/build.ps1` does both steps, and `-Release vX.Y.Z` packages Windows, Linux and macOS zips into `dist/`.
The built UI is committed, so `go install github.com/OrbiqLabs/orbiq-mcp/cmd/orbiq-mcp@latest` gives a complete binary.

For UI development, run `npm run dev` in `web/` with a daemon on `:7788`. Vite proxies `/api` and `/mcp` to the daemon.
`web/dev/host.html` is a small MCP Apps host harness that forwards every tool call to the daemon's `/mcp`. Pick the view with `?tool=`: `text_to_dialogue` (replays the latest generation), `open_studio`, `search_voices` or `open_voice_lab`.
`go run ./tools/mcpcheck -stdio bin/orbiq-mcp.exe -gen` runs an end-to-end smoke test over either transport.

## License

Apache-2.0. Model weights are distributed under their own licenses; see each model's repository.
