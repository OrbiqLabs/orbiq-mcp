package mcpserver

// MCP App views. One single-file bundle serves every view; each view has its own
// ui:// resource whose HTML carries data-view on <html>, so the bundle knows what
// to render before any tool data arrives.

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/OrbiqLabs/orbiq-mcp/internal/engine"
	"github.com/OrbiqLabs/orbiq-mcp/internal/models"
	"github.com/OrbiqLabs/orbiq-mcp/internal/store"
	"github.com/OrbiqLabs/orbiq-mcp/internal/wav"
)

const (
	VoicesURI = "ui://orbiq/voices.html"
	StudioURI = "ui://orbiq/studio.html"
	LabURI    = "ui://orbiq/voice-lab.html"
)

type appView struct {
	uri, name, title, desc, view string
	meta                         map[string]any
}

var appViews = []appView{
	{PlayerURI, "orbiq-player", "Orbiq player", "Inline player for a generation: waveform, transcript, regenerate, switch voice.", "player", nil},
	{VoicesURI, "orbiq-voices", "Orbiq voices", "Voice browser: listen to references, try a line, pick a voice.", "voices", nil},
	{StudioURI, "orbiq-studio", "Orbiq studio", "Inline studio: multi-speaker script with audio tags, voice picker and generation.", "studio", nil},
	{LabURI, "orbiq-voice-lab", "Orbiq voice lab", "Clone a voice by uploading or recording a reference.", "lab",
		map[string]any{"permissions": map[string]any{"microphone": map[string]any{}}}},
}

func (h *handlers) registerApps(s *mcp.Server, bundle []byte) {
	for _, v := range appViews {
		html := withView(bundle, v.view)
		ui := map[string]any{"prefersBorder": false}
		for k, x := range v.meta {
			ui[k] = x
		}
		meta := mcp.Meta{"ui": ui}
		uri := v.uri
		s.AddResource(&mcp.Resource{URI: uri, Name: v.name, Title: v.title, Description: v.desc, MIMEType: AppMIME, Meta: meta},
			func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: AppMIME, Text: html, Meta: meta}}}, nil
			})
	}

	mcp.AddTool(s, &mcp.Tool{
		Name:  "open_studio",
		Title: "Open the speech studio",
		Description: `Open an interactive text-to-speech studio inline in the chat. The user writes or edits a script, picks a voice per speaker (multi-speaker dialogue), inserts audio tags, generates and listens to takes without leaving the conversation.
Use it when the user wants to experiment, compare voices or edit a script by hand. Optionally pre-fill it with text and a voice, or with dialogue turns.`,
		Meta:        viewMeta(StudioURI),
		Annotations: &mcp.ToolAnnotations{Title: "Open the speech studio", ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
	}, h.openStudio)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "open_voice_lab",
		Title:       "Open the voice lab",
		Description: `Open the voice lab inline: the user uploads or records 5-15 s of speech, types what was said, listens back and creates a cloned voice, then tries it on a line. Use it when the user wants to clone a voice but has no WAV path to give voice_clone.`,
		Meta:        viewMeta(LabURI),
		Annotations: &mcp.ToolAnnotations{Title: "Open the voice lab", ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
	}, h.openVoiceLab)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_voice_sample",
		Title:       "Get voice reference (views)",
		Description: "Used by the Orbiq views to play a voice's reference recording.",
		Meta:        appOnlyMeta(),
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
	}, h.getVoiceSample)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_voice",
		Title:       "Create voice (voice lab)",
		Description: "Used by the voice lab view to create a voice from recorded or uploaded audio.",
		Meta:        appOnlyMeta(),
		Annotations: &mcp.ToolAnnotations{OpenWorldHint: boolPtr(false), DestructiveHint: boolPtr(false)},
	}, h.createVoice)
}

// withView tags the bundle's <html> element with the view it should render.
func withView(bundle []byte, view string) string {
	return string(bytes.Replace(bundle, []byte("<html"), []byte(`<html data-view="`+view+`"`), 1))
}

// ---------------------------------------------------------------- studio

type StudioInput struct {
	Text      string         `json:"text,omitempty" jsonschema:"script to pre-fill (single speaker)"`
	VoiceName string         `json:"voice_name,omitempty" jsonschema:"voice for the pre-filled text"`
	VoiceID   string         `json:"voice_id,omitempty" jsonschema:"voice_id for the pre-filled text"`
	Turns     []DialogueTurn `json:"turns,omitempty" jsonschema:"pre-fill a dialogue instead: one entry per speaker turn"`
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
	msg := fmt.Sprintf("Opened the Orbiq studio inline with %d voices", len(vs))
	if len(blocks) > 0 {
		msg += fmt.Sprintf(" and a %d-block script", len(blocks))
	}
	msg += ". The user can edit, pick voices and generate there; generations also appear in get_history."
	r := textResult(msg)
	r.StructuredContent = map[string]any{
		"view": "studio", "voices": cards(vs), "blocks": blocks,
		"model": h.viewModel(ctx), "defaults": engine.DefaultParams(),
	}
	return r, nil, nil
}

func (h *handlers) openVoiceLab(ctx context.Context, _ *mcp.CallToolRequest, _ Empty) (*mcp.CallToolResult, any, error) {
	r := textResult("Opened the Orbiq voice lab inline. The user can upload or record a reference there and create a voice; ask them to tell you its name afterwards, or call search_voices.")
	r.StructuredContent = map[string]any{"view": "lab", "model": h.viewModel(ctx)}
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
