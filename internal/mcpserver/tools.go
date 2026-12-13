// Package mcpserver exposes Orbiq as MCP tools (modeled on the ElevenLabs MCP server) plus an
// MCP App player (ui://orbiq/player.html, spec 2026-01-26).
package mcpserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/OrbiqLabs/orbiq-mcp/internal/api"
	"github.com/OrbiqLabs/orbiq-mcp/internal/app"
	"github.com/OrbiqLabs/orbiq-mcp/internal/engine"
	"github.com/OrbiqLabs/orbiq-mcp/internal/models"
	"github.com/OrbiqLabs/orbiq-mcp/internal/store"
	"github.com/OrbiqLabs/orbiq-mcp/internal/synth"
	"github.com/OrbiqLabs/orbiq-mcp/internal/wav"
)

const (
	PlayerURI     = "ui://orbiq/player.html"
	AppMIME       = "text/html;profile=mcp-app"
	audioResource = "orbiq://history/"
)

const instructions = `Orbiq runs open speech models locally on the user's NVIDIA GPU through orbiq-engine: expressive text-to-speech, multi-speaker dialogue and zero-shot voice cloning, with no cloud and no per-character cost. list_models says which model is loaded and what it supports.

Writing for Orbiq models (same style as ElevenLabs v3/v4 audio tags):
- Put free-form delivery directions in square brackets before the words they apply to: "[whispers] Keep it down.", "[excited] We did it!", "[barely holding it together, forcing a smile] I'm fine."
- Non-verbal sounds go where they happen: [laughs], [sighs], [short pause], [clears throat], [shaky breath].
- Scoped tags change only the enclosed words: <whisper>…</whisper>, <emphasis>…</emphasis>, <soft>…</soft>, <fast>…</fast>, <slow>…</slow>.
- Punctuation shapes rhythm: ellipses for hesitation, exclamation marks for energy.
- For conversations use text_to_dialogue with one voice per turn.
Call search_voices to find voice_ids. A new voice needs a 5–15 s clean WAV and its exact transcript (voice_clone). Generated files are saved locally; mention the path to the user. Generation runs on the local GPU at roughly 3x real time on a 6 GB GPU, with native long-form synthesis (rolling prosody continuity and anti-loop protection) and a 4-voice reference cache for smooth multi-speaker dialogue.
text_to_speech and text_to_dialogue open an interactive inline audio player directly in chat — stop after calling them and do NOT follow up with play_audio (extra tool calls collapse the inline player; reserve play_audio for headless/CLI hosts without inline UI or when explicitly asked to play a local WAV file on system speakers).`

// Options configure tool registration.
type Options struct {
	Widgets    map[string][]byte // keys: "player", "composer", "voices", "clone"
	PlayerHTML []byte            // legacy fallback if Widgets is nil/empty
}

func boolPtr(b bool) *bool { return &b }

func uiMeta() mcp.Meta { return viewMeta(PlayerURI) }

// viewMeta links a tool to one of the MCP App views.
func viewMeta(uri string) mcp.Meta {
	return mcp.Meta{"ui": map[string]any{"resourceUri": uri}}
}

// appOnlyMeta marks a helper tool that only the views may call (hidden from the model).
func appOnlyMeta() mcp.Meta {
	return mcp.Meta{"ui": map[string]any{"visibility": []string{"app"}}}
}

// New builds an MCP server bound to backend b.
func New(b Backend, opt Options) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{
		Name:       "orbiq",
		Title:      "Orbiq — local text-to-speech",
		Version:    app.Version,
		WebsiteURL: "https://github.com/OrbiqLabs/orbiq-mcp",
	}, &mcp.ServerOptions{Instructions: instructions})
	h := &handlers{b: b}

	widgets := make(map[string][]byte, 4)
	for k, v := range opt.Widgets {
		if len(v) > 0 {
			widgets[k] = v
		}
	}
	if len(widgets) == 0 && len(opt.PlayerHTML) > 0 {
		widgets["player"] = opt.PlayerHTML
	}
	hasPlayer := len(widgets["player"]) > 0
	hasComposer := len(widgets["composer"]) > 0
	hasVoices := len(widgets["voices"]) > 0

	ttsTool := &mcp.Tool{
		Name:  "text_to_speech",
		Title: "Text to speech",
		Description: `Convert text to speech with a voice from the library and save it as a WAV file. Supports audio tags ([excited], [whispers], [laughs], <whisper>…</whisper>). Give voice_name or voice_id (not both); defaults to the first voice. Runs on the local GPU.

⚠️ Uses the user's GPU (~3x real time on a 6 GB GPU; native long-form synthesis with rolling prosody & anti-loop protection on orbiq-engine v0.2.0+). Returns the saved file path and opens an interactive inline audio player in chat — do NOT call play_audio afterwards.`,
		Annotations: &mcp.ToolAnnotations{Title: "Text to speech", OpenWorldHint: boolPtr(false), DestructiveHint: boolPtr(false)},
	}
	dialogueTool := &mcp.Tool{
		Name:        "text_to_dialogue",
		Title:       "Text to dialogue",
		Description: `Generate a multi-speaker conversation: each input is one turn with its own voice. Turns are rendered in natural script order (up to 4 voices kept hot in the v0.2.0+ reference cache) and joined into one WAV with natural gaps. Audio tags work inside each turn. Opens an interactive inline audio player in chat — do NOT call play_audio afterwards.`,
		Annotations: &mcp.ToolAnnotations{Title: "Text to dialogue", OpenWorldHint: boolPtr(false), DestructiveHint: boolPtr(false)},
	}
	if hasPlayer {
		ttsTool.Meta = uiMeta()
		dialogueTool.Meta = uiMeta()
	}
	mcp.AddTool(s, ttsTool, h.textToSpeech)
	mcp.AddTool(s, dialogueTool, h.textToDialogue)

	searchTool := &mcp.Tool{
		Name:        "search_voices",
		Title:       "Search voices",
		Description: "Search the local voice library by name, description, language or tag. Returns voice_id, name, language and description, and shows the standalone voice browser (preview reference clips and pick a voice) inline.",
		Annotations: &mcp.ToolAnnotations{Title: "Search voices", ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
	}
	getVoiceTool := &mcp.Tool{
		Name:        "get_voice",
		Title:       "Get voice",
		Description: "Get details of one voice by voice_id, including its reference transcript.",
		Annotations: &mcp.ToolAnnotations{Title: "Get voice", ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
	}
	if hasVoices {
		searchTool.Meta = viewMeta(VoicesURI)
	}
	mcp.AddTool(s, searchTool, h.searchVoices)
	mcp.AddTool(s, getVoiceTool, h.getVoice)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "voice_clone",
		Title:       "Clone a voice",
		Description: `Create a new voice from a reference recording (zero-shot, no training). file_path must be a WAV of 5–15 s of clean speech (any sample rate, mono or stereo); ref_text must be the exact words spoken in it. The quality of the clone follows the quality of the reference.`,
		Annotations: &mcp.ToolAnnotations{Title: "Clone a voice", OpenWorldHint: boolPtr(false), DestructiveHint: boolPtr(false)},
	}, h.voiceClone)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_models",
		Title:       "List models",
		Description: "List the speech models orbiq can run, marking the one loaded on the local engine with its quant, capabilities, memory tier and VRAM use.",
		Annotations: &mcp.ToolAnnotations{Title: "List models", ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
	}, h.listModels)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "check_status",
		Title:       "Check engine status",
		Description: "Report whether the engine and model are installed and running, GPU name and memory, queue length and the playground URL.",
		Annotations: &mcp.ToolAnnotations{Title: "Check engine status", ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
	}, h.checkStatus)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "setup_engine",
		Title:       "Set up engine",
		Description: `Download whatever is missing (engine binaries from GitHub, the configured model's weights from Hugging Face, sample voices) and start the engine. Pass upgrade_engine: true to update an existing managed engine to the latest GitHub release (e.g. v0.2.0). Returns immediately; poll check_status for progress. Only call this when check_status says something is missing/outdated and the user agrees to the download.`,
		Annotations: &mcp.ToolAnnotations{Title: "Set up engine", OpenWorldHint: boolPtr(true), DestructiveHint: boolPtr(false), IdempotentHint: true},
	}, h.setupEngine)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_history",
		Title:       "Generation history",
		Description: "List recent generations (newest first) with text, voices, duration and history_id.",
		Annotations: &mcp.ToolAnnotations{Title: "Generation history", ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
	}, h.getHistory)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "play_audio",
		Title:       "Play audio",
		Description: "Play an existing local WAV file on the user's speakers. Reserve for headless/CLI hosts without an inline player or when the user explicitly asks to play a local file — do NOT call after text_to_speech or text_to_dialogue, which already render an interactive inline audio player.",
		Annotations: &mcp.ToolAnnotations{Title: "Play audio", OpenWorldHint: boolPtr(false), DestructiveHint: boolPtr(false)},
	}, h.playAudio)

	if hasPlayer || hasComposer {
		mcp.AddTool(s, &mcp.Tool{
			Name:        "get_audio_clip",
			Title:       "Get audio clip (player)",
			Description: "Used by the Orbiq player and composer views to fetch the audio of a generation.",
			Meta:        appOnlyMeta(),
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
		}, h.getAudioClip)
	}
	if len(widgets) > 0 {
		h.registerApps(s, widgets)
	}
	s.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: audioResource + "{id}.wav",
		Name:        "generation-audio",
		Title:       "Generated audio",
		MIMEType:    "audio/wav",
	}, h.readAudio)
	return s
}

type handlers struct{ b Backend }

// ---------------------------------------------------------------- inputs

type SamplingInput struct {
	Temperature       *float64 `json:"temperature,omitempty" jsonschema:"expressiveness, 0.05-1.2 (default 0.7; recommended 0.5-0.85)"`
	TopP              *float64 `json:"top_p,omitempty" jsonschema:"nucleus sampling, 0.1-1.0 (default 0.8; recommended 0.7-0.9)"`
	TopK              *int     `json:"top_k,omitempty" jsonschema:"top-k sampling, 1-256 (default 30; recommended 20-60)"`
	RepetitionPenalty *float64 `json:"repetition_penalty,omitempty" jsonschema:"1.0-1.35 (default 1.1; recommended 1.05-1.15; 1.0 disables)"`
	Seed              *int64   `json:"seed,omitempty" jsonschema:"positive integer >= 1 for reproducible takes (0 maps to 42 in engine); omit for a fresh take"`
}

func (s SamplingInput) params() (engine.SpeechParams, bool) {
	p := engine.DefaultParams()
	if s.Temperature != nil {
		p.Temperature = clamp(*s.Temperature, 0.05, 1.5)
	}
	if s.TopP != nil {
		p.TopP = clamp(*s.TopP, 0.05, 1)
	}
	if s.TopK != nil {
		p.TopK = int(clamp(float64(*s.TopK), 1, 500))
	}
	if s.RepetitionPenalty != nil {
		p.RepetitionPenalty = clamp(*s.RepetitionPenalty, 0.8, 2)
	}
	random := s.Seed == nil
	if s.Seed != nil {
		p.Seed = uint64(max(*s.Seed, 0))
	}
	return p, random
}

func (s SamplingInput) overrides() map[string]any {
	m := map[string]any{}
	if s.Temperature != nil {
		m["temperature"] = clamp(*s.Temperature, 0.05, 1.5)
	}
	if s.TopP != nil {
		m["top_p"] = clamp(*s.TopP, 0.05, 1)
	}
	if s.TopK != nil {
		m["top_k"] = int(clamp(float64(*s.TopK), 1, 500))
	}
	if s.RepetitionPenalty != nil {
		m["repetition_penalty"] = clamp(*s.RepetitionPenalty, 0.8, 2)
	}
	if s.Seed != nil {
		m["seed"] = max(*s.Seed, 0)
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

func clamp(v, lo, hi float64) float64 { return min(max(v, lo), hi) }

type TTSInput struct {
	Text            string `json:"text" jsonschema:"text to speak; may contain audio tags like [excited] or <whisper>…</whisper>"`
	VoiceName       string `json:"voice_name,omitempty" jsonschema:"voice name from search_voices"`
	VoiceID         string `json:"voice_id,omitempty" jsonschema:"voice_id from search_voices"`
	OutputDirectory string `json:"output_directory,omitempty" jsonschema:"directory to save the WAV in (default: ORBIQ_MCP_BASE_PATH, usually the Desktop)"`
	SamplingInput
}

type DialogueTurn struct {
	Text      string `json:"text" jsonschema:"what this speaker says; audio tags allowed"`
	VoiceName string `json:"voice_name,omitempty" jsonschema:"voice name"`
	VoiceID   string `json:"voice_id,omitempty" jsonschema:"voice_id"`
}

type DialogueInput struct {
	Inputs          []DialogueTurn `json:"inputs" jsonschema:"conversation turns in order"`
	OutputDirectory string         `json:"output_directory,omitempty" jsonschema:"directory to save the WAV in"`
	SamplingInput
}

type SearchInput struct {
	Search        string `json:"search,omitempty" jsonschema:"text to match against name, description, language and tags"`
	Sort          string `json:"sort,omitempty" jsonschema:"name or created_at (default name)"`
	SortDirection string `json:"sort_direction,omitempty" jsonschema:"asc or desc (default asc)"`
}

type VoiceIDInput struct {
	VoiceID string `json:"voice_id" jsonschema:"voice_id from search_voices"`
}

type CloneInput struct {
	Name        string   `json:"name" jsonschema:"display name for the new voice"`
	FilePath    string   `json:"file_path" jsonschema:"absolute path to a WAV with 5-15 s of clean speech"`
	RefText     string   `json:"ref_text" jsonschema:"exact transcript of the recording"`
	Description string   `json:"description,omitempty" jsonschema:"what the voice sounds like"`
	Language    string   `json:"language,omitempty" jsonschema:"main language, e.g. English, Vietnamese"`
	Tags        []string `json:"tags,omitempty" jsonschema:"keywords such as calm, narration"`
}

type HistoryInput struct {
	Search string `json:"search,omitempty" jsonschema:"filter by text or voice name"`
	Limit  int    `json:"limit,omitempty" jsonschema:"max items (default 10, max 50)"`
}

type PlayInput struct {
	InputFilePath string `json:"input_file_path" jsonschema:"path to a WAV file"`
}

type ClipInput struct {
	HistoryID string `json:"history_id" jsonschema:"history_id of the generation"`
}

type SetupInput struct {
	UpgradeEngine bool `json:"upgrade_engine,omitempty" jsonschema:"upgrade the managed orbiq-engine binary to the latest GitHub release"`
}

type Empty struct{}

// ---------------------------------------------------------------- helpers

func textResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: msg}}}
}

func errResult(err error) *mcp.CallToolResult {
	r := textResult("Error: " + err.Error())
	r.IsError = true
	return r
}

func (h *handlers) resolveVoice(ctx context.Context, id, name string) (store.Voice, error) {
	if id != "" && name != "" {
		return store.Voice{}, errors.New("give voice_id or voice_name, not both")
	}
	if id != "" {
		return h.b.Voice(ctx, id)
	}
	vs, err := h.b.Voices(ctx, "", "name", "asc")
	if err != nil {
		return store.Voice{}, err
	}
	if len(vs) == 0 {
		return store.Voice{}, errors.New("the voice library is empty; run setup_engine or voice_clone first")
	}
	if name == "" {
		return vs[0], nil
	}
	n := strings.ToLower(strings.TrimSpace(name))
	for _, v := range vs {
		if strings.ToLower(v.Name) == n {
			return v, nil
		}
	}
	for _, v := range vs {
		if strings.HasPrefix(strings.ToLower(v.Name), n) || strings.Contains(strings.ToLower(v.Name), n) {
			return v, nil
		}
	}
	names := make([]string, len(vs))
	for i, v := range vs {
		names[i] = v.Name
	}
	return store.Voice{}, fmt.Errorf("no voice named %q; available: %s", name, strings.Join(names, ", "))
}

// GenResult is the structured payload the player view consumes.
type GenResult struct {
	HistoryID  string    `json:"history_id"`
	Kind       string    `json:"kind"`
	Voices     []string  `json:"voices"`
	Text       string    `json:"text"`
	Duration   float64   `json:"duration_s"`
	WallMs     float64   `json:"wall_ms"`
	RTF        float64   `json:"rtf"`
	Seed       uint64    `json:"seed"`
	FilePath   string    `json:"file_path,omitempty"`
	Playground string    `json:"playground_url"`
	AudioURL   string    `json:"audio_url,omitempty"` // the take's WAV on the playground server, for views
	Peaks      []float32 `json:"peaks"`
	Turns      []Turn    `json:"turns"`
	Model      string    `json:"model,omitempty"` // display label of the model that rendered it
}

// Turn is one speaker block, for the player's transcript view.
type Turn struct {
	Voice   string `json:"voice"`
	VoiceID string `json:"voice_id"`
	Text    string `json:"text"`
}

func (h *handlers) finish(ctx context.Context, it store.Item, outDir string, prefix string) (*mcp.CallToolResult, error) {
	mode := strings.ToLower(h.b.OutputMode())
	if mode == "" {
		mode = "files"
	}
	gr := GenResult{
		HistoryID: it.ID, Kind: it.Kind, Duration: round(it.Duration, 2), WallMs: it.WallMs,
		RTF: round(it.RTF, 2), Seed: it.Params.Seed, Playground: h.b.UIURL() + "/#/history?id=" + it.ID,
		AudioURL: h.b.UIURL() + "/api/history/" + it.ID + "/audio",
		Peaks:    it.Peaks, Model: models.LabelOf(it.Model),
	}
	var texts []string
	seen := map[string]bool{}
	for _, s := range it.Segments {
		if !seen[s.VoiceName] {
			gr.Voices = append(gr.Voices, s.VoiceName)
			seen[s.VoiceName] = true
		}
		texts = append(texts, s.Text)
		gr.Turns = append(gr.Turns, Turn{Voice: s.VoiceName, VoiceID: s.VoiceID, Text: s.Text})
	}
	gr.Text = strings.Join(texts, "\n")
	var content []mcp.Content
	data, err := h.b.Audio(ctx, it.ID)
	if err != nil {
		return errResult(err), nil
	}
	if mode == "files" || mode == "both" {
		dir := outDir
		if dir == "" {
			dir = h.b.OutputDir()
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return errResult(err), nil
		}
		// tts_<voice>_<time>.wav / dialogue_<time>.wav, like ElevenLabs' MCP server.
		name := strings.TrimPrefix(api.DownloadName(it), "orbiq_")
		name = prefix + "_" + strings.TrimPrefix(name, prefix+"_")
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return errResult(err), nil
		}
		gr.FilePath = path
		content = append(content, &mcp.TextContent{Text: fmt.Sprintf(
			"Success. File saved as: %s. Voice used: %s. Duration %.1f s, generated in %.1f s.",
			path, strings.Join(gr.Voices, ", "), gr.Duration, gr.WallMs/1000)})
	} else {
		content = append(content, &mcp.TextContent{Text: fmt.Sprintf(
			"Success. Generated %.1f s of audio with %s (history_id %s).", gr.Duration, strings.Join(gr.Voices, ", "), it.ID)})
	}
	if mode == "resources" || mode == "both" {
		content = append(content, &mcp.EmbeddedResource{Resource: &mcp.ResourceContents{
			URI: audioResource + it.ID + ".wav", MIMEType: "audio/wav", Blob: data,
		}})
	}
	r := &mcp.CallToolResult{Content: content, StructuredContent: gr}
	if clip, ok := inlineClip(data); ok {
		// _meta reaches the player view but not the model, so the clip does not cost context.
		r.Meta = mcp.Meta{inlineAudioKey: clip}
	}
	return r, nil
}

// inlineAudioKey is the _meta key that carries a preview clip for the player view, so it can
// play without calling back into the server (some hosts do not let views call tools).
const inlineAudioKey = "orbiq/audio"

// inlineMaxBase64Bytes keeps the embedded preview safely below MCP App hosts' 1 MiB
// CallToolResult cap (leaving >= 256 KiB for structuredContent and text); longer takes
// omit _meta["orbiq/audio"] and play via audio_url or get_audio_clip.
const (
	inlineMaxBase64Bytes = 768 * 1024
	inlineMaxSeconds     = 18
)

// inlineClip downsamples a generation to a compact preview WAV (24 kHz up to 12 s, 16 kHz
// up to inlineMaxSeconds) and returns it as a data-URL-ready payload when it fits within
// inlineMaxBase64Bytes. The saved file keeps full quality.
func inlineClip(data []byte) (map[string]any, bool) {
	a, err := wav.Decode(data)
	if err != nil || a.Duration() > inlineMaxSeconds {
		return nil, false
	}
	rate := 24000
	if a.Duration() > 12 {
		rate = 16000
	}
	if a.Rate < rate {
		rate = a.Rate
	}
	b64 := base64.StdEncoding.EncodeToString(wav.Encode(wav.Resample(a, rate)))
	if len(b64) > inlineMaxBase64Bytes {
		return nil, false
	}
	return map[string]any{
		"mime_type":  "audio/wav",
		"data":       b64,
		"duration_s": round(a.Duration(), 2),
	}, true
}

func round(v float64, n int) float64 {
	p := 1.0
	for i := 0; i < n; i++ {
		p *= 10
	}
	return float64(int64(v*p+0.5)) / p
}

// ---------------------------------------------------------------- handlers

func (h *handlers) textToSpeech(ctx context.Context, _ *mcp.CallToolRequest, in TTSInput) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(in.Text) == "" {
		return errResult(errors.New("text is empty")), nil, nil
	}
	v, err := h.resolveVoice(ctx, in.VoiceID, in.VoiceName)
	if err != nil {
		return errResult(err), nil, nil
	}
	p, random := in.params()
	it, err := h.b.Generate(ctx, synth.Request{
		Blocks: []synth.Block{{VoiceID: v.ID, Text: in.Text}}, Params: p, RandomSeed: random, Source: "mcp",
	})
	if err != nil {
		return errResult(err), nil, nil
	}
	r, err := h.finish(ctx, it, in.OutputDirectory, "tts")
	return r, nil, err
}

func (h *handlers) textToDialogue(ctx context.Context, _ *mcp.CallToolRequest, in DialogueInput) (*mcp.CallToolResult, any, error) {
	if len(in.Inputs) == 0 {
		return errResult(errors.New("inputs is empty")), nil, nil
	}
	var blocks []synth.Block
	for i, t := range in.Inputs {
		v, err := h.resolveVoice(ctx, t.VoiceID, t.VoiceName)
		if err != nil {
			return errResult(fmt.Errorf("turn %d: %w", i+1, err)), nil, nil
		}
		blocks = append(blocks, synth.Block{VoiceID: v.ID, Text: t.Text})
	}
	p, random := in.params()
	it, err := h.b.Generate(ctx, synth.Request{Blocks: blocks, Params: p, RandomSeed: random, Source: "mcp"})
	if err != nil {
		return errResult(err), nil, nil
	}
	r, err := h.finish(ctx, it, in.OutputDirectory, "dialogue")
	return r, nil, err
}

type voiceSummary struct {
	VoiceID     string   `json:"voice_id"`
	Name        string   `json:"name"`
	Language    string   `json:"language"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Duration    float64  `json:"reference_seconds"`
	Preset      bool     `json:"preset"`
}

func summarize(v store.Voice) voiceSummary {
	return voiceSummary{v.ID, v.Name, v.Language, v.Description, v.Tags, round(v.Duration, 1), v.Preset}
}

// voiceCard is what the views get: the summary plus the reference waveform and transcript.
// It only goes into structuredContent, so the model's context stays small.
type voiceCard struct {
	voiceSummary
	RefText string    `json:"ref_text"`
	Peaks   []float32 `json:"peaks,omitempty"`
}

func card(v store.Voice) voiceCard {
	return voiceCard{summarize(v), v.RefText, v.Peaks}
}

func cards(vs []store.Voice) []voiceCard {
	out := make([]voiceCard, len(vs))
	for i, v := range vs {
		out[i] = card(v)
	}
	return out
}

// textAndStructured shows text (as JSON) to the model and structured to the views.
func textAndStructured(text, structured any) *mcp.CallToolResult {
	b, _ := json.MarshalIndent(text, "", "  ")
	r := textResult(string(b))
	r.StructuredContent = structured
	return r
}

func jsonResult(v any) *mcp.CallToolResult {
	b, _ := json.MarshalIndent(v, "", "  ")
	r := textResult(string(b))
	r.StructuredContent = v
	return r
}

func (h *handlers) searchVoices(ctx context.Context, _ *mcp.CallToolRequest, in SearchInput) (*mcp.CallToolResult, any, error) {
	vs, err := h.b.Voices(ctx, in.Search, in.Sort, in.SortDirection)
	if err != nil {
		return errResult(err), nil, nil
	}
	out := make([]voiceSummary, len(vs))
	for i, v := range vs {
		out[i] = summarize(v)
	}
	return textAndStructured(map[string]any{"voices": out},
		map[string]any{"search": in.Search, "voices": cards(vs), "model": h.viewModel(ctx)}), nil, nil
}

func (h *handlers) getVoice(ctx context.Context, _ *mcp.CallToolRequest, in VoiceIDInput) (*mcp.CallToolResult, any, error) {
	v, err := h.b.Voice(ctx, in.VoiceID)
	if err != nil {
		return errResult(err), nil, nil
	}
	return jsonResult(map[string]any{"voice": summarize(v), "ref_text": v.RefText, "created_at": v.CreatedAt}), nil, nil
}

func (h *handlers) voiceClone(ctx context.Context, _ *mcp.CallToolRequest, in CloneInput) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.RefText) == "" {
		return errResult(errors.New("name and ref_text are required")), nil, nil
	}
	if !strings.EqualFold(filepath.Ext(in.FilePath), ".wav") {
		return errResult(errors.New("file_path must be a .wav file (convert other formats first)")), nil, nil
	}
	raw, err := os.ReadFile(in.FilePath)
	if err != nil {
		return errResult(err), nil, nil
	}
	if _, err := wav.Decode(raw); err != nil {
		return errResult(fmt.Errorf("not a readable WAV: %w", err)), nil, nil
	}
	v, err := h.b.CloneVoice(ctx, store.Voice{
		Name: strings.TrimSpace(in.Name), Language: in.Language, Description: in.Description,
		RefText: strings.TrimSpace(in.RefText), Tags: in.Tags,
	}, raw)
	if err != nil {
		return errResult(err), nil, nil
	}
	r := jsonResult(map[string]any{"voice": summarize(v)})
	r.Content = append([]mcp.Content{&mcp.TextContent{Text: fmt.Sprintf(
		"Voice cloned: %s (voice_id %s, %.1f s reference). Use it with text_to_speech.", v.Name, v.ID, v.Duration)}}, r.Content...)
	return r, nil, nil
}

func (h *handlers) listModels(ctx context.Context, _ *mcp.CallToolRequest, _ Empty) (*mcp.CallToolResult, any, error) {
	st, err := h.b.Status(ctx)
	if err != nil {
		return errResult(err), nil, nil
	}
	r := st.Readiness
	catalog := r.Models
	if len(catalog) == 0 {
		catalog = []models.Spec{r.Model}
	}
	var out []any
	for _, spec := range catalog {
		m := map[string]any{
			"model_id":    spec.ID,
			"name":        spec.Name,
			"vendor":      spec.Vendor,
			"summary":     spec.Summary,
			"params":      spec.Params,
			"languages":   spec.Languages,
			"features":    spec.Features,
			"sample_rate": spec.SampleRate,
			"quants":      spec.Quants,
			"active":      spec.ID == r.Model.ID,
		}
		if spec.ID == r.Model.ID {
			m["quant"] = r.Quant
			m["installed"] = r.ModelOK
			m["engine"] = st.Engine.State
			if r.EngineVersion != "" {
				m["engine_version"] = r.EngineVersion
			}
			if hl := st.Engine.Health; hl != nil {
				m["tier"] = tierName(hl.ActiveTier)
				m["vram_used_mib"] = hl.VRAMUsedBytes >> 20
				m["vram_budget_mib"] = hl.VRAMBudgetBytes >> 20
			}
		}
		out = append(out, m)
	}
	return jsonResult(map[string]any{"models": out}), nil, nil
}

func tierName(t int) string {
	switch t {
	case 1:
		return "S"
	case 2:
		return "M"
	case 3:
		return "H"
	}
	return fmt.Sprint(t)
}

func (h *handlers) checkStatus(ctx context.Context, _ *mcp.CallToolRequest, _ Empty) (*mcp.CallToolResult, any, error) {
	st, err := h.b.Status(ctx)
	if err != nil {
		return errResult(err), nil, nil
	}
	var lines []string
	r := st.Readiness
	lines = append(lines, "Engine: "+string(st.Engine.State))
	if st.Engine.Error != "" {
		lines = append(lines, "Engine error: "+st.Engine.Error)
	}
	if !r.External {
		engVer := ""
		if r.EngineVersion != "" {
			engVer = " (" + r.EngineVersion + ")"
		}
		lines = append(lines, fmt.Sprintf("Engine installed: %v%s · Model %s downloaded: %v", r.EngineOK, engVer, r.Model.Label(r.Quant), r.ModelOK))
	}
	if st.GPU != nil {
		g := fmt.Sprintf("GPU: %s · %d/%d MiB used", st.GPU.Name, st.GPU.MemUsedMiB, st.GPU.MemTotalMiB)
		if st.GPU.TempC > 0 {
			g += fmt.Sprintf(" · %d°C", st.GPU.TempC)
		}
		lines = append(lines, g)
	}
	if st.Setup.Running {
		pct := 0.0
		if st.Setup.Total > 0 {
			pct = 100 * float64(st.Setup.Done) / float64(st.Setup.Total)
		}
		lines = append(lines, fmt.Sprintf("Setup running: %s %s %.0f%% (file %d/%d)", st.Setup.Phase, st.Setup.File, pct, st.Setup.Index+1, max(st.Setup.Count, 1)))
	} else if st.Setup.Error != "" {
		lines = append(lines, "Last setup error: "+st.Setup.Error)
	}
	lines = append(lines, fmt.Sprintf("Voices: %d · Queue: %d · Playground: %s", r.VoiceCount, r.QueueLength, h.b.UIURL()))
	if !r.External && (!r.EngineOK || !r.ModelOK) && !st.Setup.Running {
		lines = append(lines, "Next step: ask the user, then call setup_engine (downloads "+sizeHint(r.Model, r.Quant)+" once).")
	}
	res := textResult(strings.Join(lines, "\n"))
	res.StructuredContent = st
	return res, nil, nil
}

func (h *handlers) setupEngine(ctx context.Context, _ *mcp.CallToolRequest, in SetupInput) (*mcp.CallToolResult, any, error) {
	if err := h.b.Setup(ctx, in.UpgradeEngine); err != nil {
		return errResult(err), nil, nil
	}
	verb := "Setup"
	if in.UpgradeEngine {
		verb = "Engine upgrade / setup"
	}
	msg := verb + " started. It downloads the engine (~7 MB), the model weights and sample voices, then loads the model into VRAM. Progress: check_status, or open " + h.b.UIURL()
	if st, err := h.b.Status(ctx); err == nil {
		r := st.Readiness
		msg = fmt.Sprintf("%s started. It downloads the engine (~7 MB), %s (%s, resumable) and sample voices, then loads the model into VRAM. Progress: check_status, or open %s",
			verb, r.Model.Label(r.Quant), sizeHint(r.Model, r.Quant), h.b.UIURL())
	}
	return textResult(msg), nil, nil
}

func sizeHint(spec models.Spec, quant string) string {
	if gb := spec.QuantGB(quant); gb > 0 {
		return fmt.Sprintf("about %.0f GB", gb)
	}
	return "several GB"
}

func (h *handlers) getHistory(ctx context.Context, _ *mcp.CallToolRequest, in HistoryInput) (*mcp.CallToolResult, any, error) {
	lim := in.Limit
	if lim <= 0 {
		lim = 10
	}
	items, err := h.b.History(ctx, in.Search, min(lim, 50))
	if err != nil {
		return errResult(err), nil, nil
	}
	type row struct {
		HistoryID string    `json:"history_id"`
		CreatedAt time.Time `json:"created_at"`
		Kind      string    `json:"kind"`
		Voices    []string  `json:"voices"`
		Text      string    `json:"text"`
		Duration  float64   `json:"duration_s"`
	}
	out := make([]row, len(items))
	for i, it := range items {
		var vs []string
		for _, s := range it.Segments {
			vs = append(vs, s.VoiceName)
		}
		out[i] = row{it.ID, it.CreatedAt, it.Kind, vs, it.Title(), round(it.Duration, 1)}
	}
	return jsonResult(map[string]any{"items": out}), nil, nil
}

func playAudioCommand(ctx context.Context, goos, path string) *exec.Cmd {
	switch goos {
	case "windows":
		// Pass path via env var so PowerShell -Command never concatenates trailing args
		// into the script string or breaks on spaces, quotes, or Unicode characters.
		cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command",
			"(New-Object Media.SoundPlayer $env:ORBIQ_PLAY_PATH).PlaySync()")
		cmd.Env = append(os.Environ(), "ORBIQ_PLAY_PATH="+path)
		return cmd
	case "darwin":
		return exec.CommandContext(ctx, "afplay", path)
	default:
		player := "paplay"
		if _, err := exec.LookPath(player); err != nil {
			player = "aplay"
		}
		return exec.CommandContext(ctx, player, path)
	}
}

func (h *handlers) playAudio(ctx context.Context, _ *mcp.CallToolRequest, in PlayInput) (*mcp.CallToolResult, any, error) {
	p := in.InputFilePath
	if _, err := os.Stat(p); err != nil {
		return errResult(err), nil, nil
	}
	if !strings.EqualFold(filepath.Ext(p), ".wav") {
		return errResult(errors.New("only .wav files can be played")), nil, nil
	}
	cmd := playAudioCommand(ctx, runtime.GOOS, p)
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return errResult(fmt.Errorf("playback failed: %w: %s", err, msg)), nil, nil
		}
		return errResult(fmt.Errorf("playback failed: %w", err)), nil, nil
	}
	return textResult("Played " + p), nil, nil
}

type clipResult struct {
	HistoryID string    `json:"history_id"`
	MIMEType  string    `json:"mime_type"`
	Data      string    `json:"data"`
	Duration  float64   `json:"duration_s"`
	Peaks     []float32 `json:"peaks"`
}

func (h *handlers) getAudioClip(ctx context.Context, _ *mcp.CallToolRequest, in ClipInput) (*mcp.CallToolResult, any, error) {
	data, err := h.b.Audio(ctx, in.HistoryID)
	if err != nil {
		return errResult(err), nil, nil
	}
	a, err := wav.Decode(data)
	if err != nil {
		return errResult(err), nil, nil
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: "audio clip " + in.HistoryID}},
		StructuredContent: clipResult{
			HistoryID: in.HistoryID, MIMEType: "audio/wav", Data: base64.StdEncoding.EncodeToString(data),
			Duration: round(a.Duration(), 2), Peaks: wav.Peaks(a, 160),
		},
	}, nil, nil
}

func (h *handlers) readAudio(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
	uri := req.Params.URI
	id := strings.TrimSuffix(strings.TrimPrefix(uri, audioResource), ".wav")
	data, err := h.b.Audio(ctx, id)
	if err != nil {
		return nil, mcp.ResourceNotFoundError(uri)
	}
	return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: "audio/wav", Blob: data}}}, nil
}
