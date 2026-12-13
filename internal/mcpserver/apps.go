package mcpserver

// MCP App views. Four independent single-file bundles under internal/webui/widget/
// serve one focused purpose each with zero tab bars or cross-panel navigation.

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/OrbiqLabs/orbiq-mcp/internal/engine"
	"github.com/OrbiqLabs/orbiq-mcp/internal/models"
	"github.com/OrbiqLabs/orbiq-mcp/internal/store"
	"github.com/OrbiqLabs/orbiq-mcp/internal/wav"
)

const (
	ComposerURI = "ui://orbiq/composer.html"
	VoicesURI   = "ui://orbiq/voices.html"
	CloneURI    = "ui://orbiq/clone.html"
)

type appView struct {
	key, uri, name, title, desc string
	meta                        map[string]any
}

var appViews = []appView{
	{"player", PlayerURI, "orbiq-player", "Orbiq player", "Compact inline audio player for generated speech and dialogue.", nil},
	{"composer", ComposerURI, "orbiq-composer", "Orbiq composer", "Focused inline speech composer: speaker selection, script editor, audio tags and generation.", nil},
	{"voices", VoicesURI, "orbiq-voices", "Orbiq voices", "Standalone voice library browser: preview reference clips and pick a voice.", nil},
	{"clone", CloneURI, "orbiq-clone", "Orbiq voice clone", "Zero-shot voice cloning card: upload or record 5-15 s of speech and create a voice.",
		map[string]any{"permissions": map[string]any{"microphone": map[string]any{}}}},
}

func (h *handlers) registerApps(s *mcp.Server, widgets map[string][]byte) {
	for _, v := range appViews {
		bundle := widgets[v.key]
		if len(bundle) == 0 {
			continue
		}
		ui := map[string]any{"prefersBorder": false}
		if origins := h.mediaOrigins(); len(origins) > 0 {
			// Like ElevenLabs' hosted server (media on elevenlabsusercontent.com), views play
			// generated audio straight from a URL, so hosts that do not let views call tools
			// can still play it. Declare the playground origin as a media source.
			ui["csp"] = map[string]any{"resourceDomains": origins, "connectDomains": origins}
		}
		for k, x := range v.meta {
			ui[k] = x
		}
		meta := mcp.Meta{"ui": ui}
		uri := v.uri
		html := string(bundle)
		s.AddResource(&mcp.Resource{URI: uri, Name: v.name, Title: v.title, Description: v.desc, MIMEType: AppMIME, Meta: meta},
			func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: AppMIME, Text: html, Meta: meta}}}, nil
			})
	}

	if len(widgets["composer"]) > 0 {
		mcp.AddTool(s, &mcp.Tool{
			Name:  "open_studio",
			Title: "Speech composer",
			Description: `Open a focused text-to-speech composer inline in the chat. The user picks a voice per speaker (single or multi-speaker dialogue), writes or edits a script, inserts audio tags and generates takes without leaving the conversation.
Use it when the user wants to compose or tweak a script interactively. Optionally pre-fill it with text and a voice, dialogue turns, or optional sampling parameters.`,
			Meta:        viewMeta(ComposerURI),
			Annotations: &mcp.ToolAnnotations{Title: "Speech composer", ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
		}, h.openStudio)
	}
	if len(widgets["clone"]) > 0 {
		mcp.AddTool(s, &mcp.Tool{
			Name:        "open_voice_lab",
			Title:       "Voice clone",
			Description: `Open the voice clone panel inline: the user uploads or records 5-15 s of clean speech, enters the transcript, creates a cloned voice and can audition it. Use it when the user wants to clone a voice without passing a local WAV path to voice_clone.`,
			Meta:        viewMeta(CloneURI),
			Annotations: &mcp.ToolAnnotations{Title: "Voice clone", ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
		}, h.openVoiceLab)
		mcp.AddTool(s, &mcp.Tool{
			Name:        "create_voice",
			Title:       "Create voice (voice clone)",
			Description: "Used by the voice clone panel to create a voice from recorded or uploaded audio.",
			Meta:        appOnlyMeta(),
			Annotations: &mcp.ToolAnnotations{OpenWorldHint: boolPtr(false), DestructiveHint: boolPtr(false)},
		}, h.createVoice)
	}
	if len(widgets["voices"]) > 0 || len(widgets["composer"]) > 0 {
		mcp.AddTool(s, &mcp.Tool{
			Name:        "get_voice_sample",
			Title:       "Get voice reference (views)",
			Description: "Used by the Orbiq views to play a voice's reference recording.",
			Meta:        appOnlyMeta(),
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
		}, h.getVoiceSample)
	}
}

// ---------------------------------------------------------------- composer

type StudioInput struct {
	Text      string         `json:"text,omitempty" jsonschema:"script to pre-fill (single speaker)"`
	VoiceName string         `json:"voice_name,omitempty" jsonschema:"voice for the pre-filled text"`
	VoiceID   string         `json:"voice_id,omitempty" jsonschema:"voice_id for the pre-filled text"`
	Turns     []DialogueTurn `json:"turns,omitempty" jsonschema:"pre-fill a dialogue instead: one entry per speaker turn"`
	SamplingInput
}

type studioBlock struct {
	VoiceID string `json:"voice_id"`
	Text    string `json:"text"`
}

// viewModel is the model information every view shows and gates features on.
type viewModel struct {
	Name     string               `json:"name"`
	Label    string               `json:"label"`
	Features []string             `json:"features"`
	Ready    bool                 `json:"ready"`
	Sampling *models.SamplingSpec `json:"sampling,omitempty"`
}

func (h *handlers) viewModel(ctx context.Context) viewModel {
	st, err := h.b.Status(ctx)
	if err != nil {
		return viewModel{Name: "Orbiq", Label: "Orbiq"}
	}
	r := st.Readiness
	ready := st.Engine.State == engine.StateReady || st.Engine.State == engine.StateExternal
	sampling := r.Model.Sampling
	return viewModel{Name: r.Model.Name, Label: r.Model.Label(r.Quant), Features: r.Model.Features, Ready: ready, Sampling: &sampling}
}

func (h *handlers) openStudio(ctx context.Context, _ *mcp.CallToolRequest, in StudioInput) (*mcp.CallToolResult, any, error) {
	vs, err := h.b.Voices(ctx, "", "name", "asc")
	if err != nil {
		return errResult(err), nil, nil
	}
	var blocks []studioBlock
	if len(in.Turns) > 0 {
		for i, t := range in.Turns {
			v, err := h.resolveVoice(ctx, t.VoiceID, t.VoiceName)
			if err != nil {
				return errResult(fmt.Errorf("turn %d: %w", i+1, err)), nil, nil
			}
			blocks = append(blocks, studioBlock{v.ID, t.Text})
		}
	} else if in.Text != "" || in.VoiceID != "" || in.VoiceName != "" {
		v, err := h.resolveVoice(ctx, in.VoiceID, in.VoiceName)
		if err != nil {
			return errResult(err), nil, nil
		}
		blocks = []studioBlock{{v.ID, in.Text}}
	}
	msg := fmt.Sprintf("Opened the Orbiq speech composer inline with %d voices", len(vs))
	if len(blocks) > 0 {
		msg += fmt.Sprintf(" and a %d-block script", len(blocks))
	}
	msg += ". The user can edit, pick voices and generate there; generations also appear in get_history."
	r := textResult(msg)
	sc := map[string]any{
		"voices":   cards(vs),
		"blocks":   blocks,
		"model":    h.viewModel(ctx),
		"defaults": engine.DefaultParams(),
	}
	if sampling := in.overrides(); sampling != nil {
		sc["sampling"] = sampling
	}
	r.StructuredContent = sc
	return r, nil, nil
}

func (h *handlers) openVoiceLab(ctx context.Context, _ *mcp.CallToolRequest, _ Empty) (*mcp.CallToolResult, any, error) {
	r := textResult("Opened the Orbiq voice clone panel inline. The user can upload or record a reference there and create a voice; ask them to tell you its name afterwards, or call search_voices.")
	r.StructuredContent = map[string]any{"model": h.viewModel(ctx)}
	return r, nil, nil
}

// ---------------------------------------------------------------- app-only helpers

type sampleResult struct {
	VoiceID  string    `json:"voice_id"`
	MIMEType string    `json:"mime_type"`
	Data     string    `json:"data"`
	Duration float64   `json:"duration_s"`
	Peaks    []float32 `json:"peaks"`
}

func (h *handlers) getVoiceSample(ctx context.Context, _ *mcp.CallToolRequest, in VoiceIDInput) (*mcp.CallToolResult, any, error) {
	data, err := h.b.VoiceAudio(ctx, in.VoiceID)
	if err != nil {
		return errResult(err), nil, nil
	}
	a, err := wav.Decode(data)
	if err != nil {
		return errResult(err), nil, nil
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: "voice sample " + in.VoiceID}},
		StructuredContent: sampleResult{in.VoiceID, "audio/wav", base64.StdEncoding.EncodeToString(data),
			round(a.Duration(), 2), wav.Peaks(a, 120)},
	}, nil, nil
}

type CreateVoiceInput struct {
	Name        string   `json:"name" jsonschema:"display name"`
	RefText     string   `json:"ref_text" jsonschema:"exact transcript of the recording"`
	AudioBase64 string   `json:"audio_base64" jsonschema:"WAV file, base64"`
	Language    string   `json:"language,omitempty"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

// maxRefBytes bounds an uploaded reference (30 s of 48 kHz stereo 16-bit is ~5.8 MB).
const maxRefBytes = 12 << 20

func (h *handlers) createVoice(ctx context.Context, _ *mcp.CallToolRequest, in CreateVoiceInput) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.RefText) == "" {
		return errResult(errors.New("name and transcript are required")), nil, nil
	}
	if base64.StdEncoding.DecodedLen(len(in.AudioBase64)) > maxRefBytes {
		return errResult(errors.New("recording is too large; keep it under 30 seconds")), nil, nil
	}
	raw, err := base64.StdEncoding.DecodeString(in.AudioBase64)
	if err != nil {
		return errResult(fmt.Errorf("audio is not valid base64: %w", err)), nil, nil
	}
	v, err := h.b.CloneVoice(ctx, store.Voice{
		Name: strings.TrimSpace(in.Name), Language: in.Language, Description: strings.TrimSpace(in.Description),
		RefText: strings.TrimSpace(in.RefText), Tags: in.Tags,
	}, raw)
	if err != nil {
		return errResult(err), nil, nil
	}
	r := textResult(fmt.Sprintf("Voice created: %s (voice_id %s, %.1f s reference).", v.Name, v.ID, v.Duration))
	r.StructuredContent = map[string]any{"voice": card(v)}
	return r, nil, nil
}

// mediaOrigins lists the origins the views load generated audio from: the playground's HTTP
// server, under both the configured host and its loopback aliases.
func (h *handlers) mediaOrigins() []string {
	u, err := url.Parse(h.b.UIURL())
	if err != nil || u.Host == "" {
		return nil
	}
	out := []string{u.Scheme + "://" + u.Host}
	host, port := u.Hostname(), u.Port()
	for _, alias := range []string{"127.0.0.1", "localhost"} {
		if alias != host && (host == "127.0.0.1" || host == "localhost") {
			out = append(out, u.Scheme+"://"+net.JoinHostPort(alias, port))
		}
	}
	return out
}
