package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/OrbiqLabs/orbiq-mcp/internal/api"
	"github.com/OrbiqLabs/orbiq-mcp/internal/app"
	"github.com/OrbiqLabs/orbiq-mcp/internal/engine"
	"github.com/OrbiqLabs/orbiq-mcp/internal/models"
	"github.com/OrbiqLabs/orbiq-mcp/internal/store"
	"github.com/OrbiqLabs/orbiq-mcp/internal/synth"
)

type fakeBackend struct {
	voices        []store.Voice
	setupCalls    int
	upgradeEngine bool
}

func (f *fakeBackend) Status(context.Context) (api.StatusResponse, error) {
	spec := models.Get(models.Default)
	return api.StatusResponse{
		Readiness: app.Readiness{
			EngineDir:     "/tmp/engine/v0.2.0",
			EngineOK:      true,
			EngineVersion: "v0.2.0",
			ModelOK:       true,
			Model:         spec,
			Models:        []models.Spec{spec},
			VoiceCount:    len(f.voices),
			Quant:         spec.DefaultQuant,
		},
		Engine: engine.Status{State: engine.StateReady},
	}, nil
}

func (f *fakeBackend) Voices(context.Context, string, string, string) ([]store.Voice, error) {
	return append([]store.Voice(nil), f.voices...), nil
}

func (f *fakeBackend) Voice(_ context.Context, id string) (store.Voice, error) {
	for _, v := range f.voices {
		if v.ID == id {
			return v, nil
		}
	}
	return store.Voice{}, store.ErrNotFound
}

func (f *fakeBackend) VoiceAudio(context.Context, string) ([]byte, error) { return nil, nil }

func (f *fakeBackend) CloneVoice(_ context.Context, meta store.Voice, _ []byte) (store.Voice, error) {
	return meta, nil
}

func (f *fakeBackend) Generate(context.Context, synth.Request) (store.Item, error) {
	return store.Item{}, nil
}

func (f *fakeBackend) Audio(context.Context, string) ([]byte, error) { return nil, nil }

func (f *fakeBackend) History(context.Context, string, int) ([]store.Item, error) {
	return nil, nil
}

func (f *fakeBackend) Setup(_ context.Context, upgradeEngine bool) error {
	f.setupCalls++
	f.upgradeEngine = upgradeEngine
	return nil
}

func (f *fakeBackend) UIURL() string      { return "http://127.0.0.1:7788" }
func (f *fakeBackend) OutputDir() string  { return "/tmp/out" }
func (f *fakeBackend) OutputMode() string { return "files" }

func newTestClientSession(t *testing.T, fb Backend) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	srv := New(fb, Options{
		Widgets: map[string][]byte{
			"player":   []byte("<html><body>player</body></html>"),
			"composer": []byte("<html><body>composer</body></html>"),
			"voices":   []byte("<html><body>voices</body></html>"),
			"clone":    []byte("<html><body>clone</body></html>"),
		},
	})
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })

	cli := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil)
	cs, err := cli.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func TestModularMCPAppResourcesAndToolMetadata(t *testing.T) {
	fb := &fakeBackend{
		voices: []store.Voice{
			{ID: "v_1", Name: "Sunny", Language: "English", RefText: "Hello!", Duration: 5.0, CreatedAt: time.Now()},
		},
	}
	cs := newTestClientSession(t, fb)
	ctx := context.Background()

	resList, err := cs.ListResources(ctx, nil)
	if err != nil {
		t.Fatalf("ListResources: %v", err)
	}
	wantHTML := map[string]string{
		"ui://orbiq/player.html":   "<html><body>player</body></html>",
		"ui://orbiq/composer.html": "<html><body>composer</body></html>",
		"ui://orbiq/voices.html":   "<html><body>voices</body></html>",
		"ui://orbiq/clone.html":    "<html><body>clone</body></html>",
	}
	if len(resList.Resources) != len(wantHTML) {
		t.Fatalf("ListResources count = %d, want %d", len(resList.Resources), len(wantHTML))
	}
	seenURIs := map[string]bool{}
	for _, r := range resList.Resources {
		seenURIs[r.URI] = true
		if r.MIMEType != AppMIME {
			t.Errorf("resource %s MIME = %q, want %q", r.URI, r.MIMEType, AppMIME)
		}
		ui, ok := r.Meta["ui"].(map[string]any)
		if !ok || ui["prefersBorder"] != false {
			t.Errorf("resource %s meta.ui = %#v, want prefersBorder:false", r.URI, r.Meta["ui"])
		}
		if r.URI == "ui://orbiq/clone.html" {
			perms, _ := ui["permissions"].(map[string]any)
			if _, ok := perms["microphone"]; !ok {
				t.Errorf("clone.html missing microphone permission: %#v", ui)
			}
		}
		rr, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: r.URI})
		if err != nil {
			t.Fatalf("ReadResource(%s): %v", r.URI, err)
		}
		if len(rr.Contents) != 1 || rr.Contents[0].Text != wantHTML[r.URI] || rr.Contents[0].MIMEType != AppMIME {
			t.Errorf("ReadResource(%s) unexpected contents: %+v", r.URI, rr.Contents)
		}
	}
	for uri := range wantHTML {
		if !seenURIs[uri] {
			t.Errorf("missing UI resource %s", uri)
		}
	}

	toolsRes, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	byName := map[string]*mcp.Tool{}
	for _, tl := range toolsRes.Tools {
		byName[tl.Name] = tl
	}

	wantUI := map[string]string{
		"text_to_speech":   "ui://orbiq/player.html",
		"text_to_dialogue": "ui://orbiq/player.html",
		"open_studio":      "ui://orbiq/composer.html",
		"search_voices":    "ui://orbiq/voices.html",
		"open_voice_lab":   "ui://orbiq/clone.html",
	}
	for name, uri := range wantUI {
		tl := byName[name]
		if tl == nil {
			t.Fatalf("missing tool %s", name)
		}
		ui, _ := tl.Meta["ui"].(map[string]any)
		if ui["resourceUri"] != uri {
			t.Errorf("tool %s resourceUri = %v, want %s", name, ui["resourceUri"], uri)
		}
	}
	if byName["open_studio"].Title != "Speech composer" {
		t.Errorf("open_studio Title = %q, want %q", byName["open_studio"].Title, "Speech composer")
	}
	if byName["open_voice_lab"].Title != "Voice clone" {
		t.Errorf("open_voice_lab Title = %q, want %q", byName["open_voice_lab"].Title, "Voice clone")
	}

	headless := []string{"get_voice", "voice_clone", "list_models", "check_status", "setup_engine", "get_history", "play_audio"}
	for _, name := range headless {
		tl := byName[name]
		if tl == nil {
			t.Fatalf("missing tool %s", name)
		}
		if ui, ok := tl.Meta["ui"].(map[string]any); ok {
			if _, hasURI := ui["resourceUri"]; hasURI {
				t.Errorf("headless tool %s must not have ui.resourceUri (got %v)", name, ui["resourceUri"])
			}
		}
	}

	appOnly := []string{"get_audio_clip", "get_voice_sample", "create_voice"}
	for _, name := range appOnly {
		tl := byName[name]
		if tl == nil {
			t.Fatalf("missing app-only tool %s", name)
		}
		ui, ok := tl.Meta["ui"].(map[string]any)
		if !ok {
			t.Fatalf("app-only tool %s missing meta.ui", name)
		}
		if _, hasURI := ui["resourceUri"]; hasURI {
			t.Errorf("app-only tool %s must NOT carry resourceUri (got %v)", name, ui["resourceUri"])
		}
		visRaw, _ := ui["visibility"].([]any)
		var vis []string
		for _, v := range visRaw {
			if s, ok := v.(string); ok {
				vis = append(vis, s)
			}
		}
		if !slices.Equal(vis, []string{"app"}) {
			t.Errorf("app-only tool %s visibility = %v, want [app]", name, ui["visibility"])
		}
	}
}

func TestOpenStudioSamplingPassthroughAndSetupUpgrade(t *testing.T) {
	fb := &fakeBackend{
		voices: []store.Voice{
			{ID: "v_1", Name: "Sunny", Language: "English", RefText: "Hello!", Duration: 5.0, CreatedAt: time.Now()},
		},
	}
	cs := newTestClientSession(t, fb)
	ctx := context.Background()

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name: "open_studio",
		Arguments: map[string]any{
			"text":        "Hello",
			"temperature": 0.55,
			"seed":        99,
		},
	})
	if err != nil {
		t.Fatalf("open_studio call: %v", err)
	}
	if res.IsError {
		t.Fatalf("open_studio returned error: %+v", res.Content)
	}
	sc, ok := res.StructuredContent.(map[string]any)
	if !ok {
		t.Fatalf("open_studio StructuredContent = %T, want map", res.StructuredContent)
	}
	blocks, _ := sc["blocks"].([]any)
	if len(blocks) != 1 {
		t.Fatalf("open_studio blocks = %v, want 1 block", sc["blocks"])
	}
	sampling, ok := sc["sampling"].(map[string]any)
	if !ok {
		t.Fatalf("open_studio missing StructuredContent.sampling: %#v", sc)
	}
	if sampling["temperature"] != json.Number("0.55") || sampling["seed"] != json.Number("99") {
		t.Fatalf("open_studio sampling = %#v, want temperature=0.55 seed=99", sampling)
	}
	if _, hasTopP := sampling["top_p"]; hasTopP {
		t.Fatalf("open_studio unexpected unset top_p in sampling: %#v", sampling)
	}

	plainRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "open_studio",
		Arguments: map[string]any{"text": "Plain text"},
	})
	if err != nil {
		t.Fatalf("open_studio plain call: %v", err)
	}
	plainSC, _ := plainRes.StructuredContent.(map[string]any)
	if _, hasSampling := plainSC["sampling"]; hasSampling {
		t.Fatalf("open_studio without overrides should omit sampling, got %#v", plainSC["sampling"])
	}

	gvRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_voice",
		Arguments: map[string]any{"voice_id": "v_1"},
	})
	if err != nil || gvRes.IsError {
		t.Fatalf("get_voice failed: err=%v res=%+v", err, gvRes)
	}
	gvSC, _ := gvRes.StructuredContent.(map[string]any)
	if gvSC["ref_text"] != "Hello!" {
		t.Fatalf("get_voice ref_text = %v, want Hello!", gvSC["ref_text"])
	}
	if _, hasView := gvSC["view"]; hasView {
		t.Fatalf("detached get_voice must not carry view key, got %#v", gvSC)
	}

	svRes, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "search_voices"})
	if err != nil {
		t.Fatalf("search_voices call: %v", err)
	}
	svSC, _ := svRes.StructuredContent.(map[string]any)
	if _, ok := svSC["voices"]; !ok {
		t.Fatalf("search_voices missing voices in StructuredContent: %#v", svSC)
	}
	modelObj, ok := svSC["model"].(map[string]any)
	if !ok || modelObj["name"] == "" {
		t.Fatalf("search_voices missing model viewModel in StructuredContent: %#v", svSC)
	}

	stRes, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "check_status"})
	if err != nil {
		t.Fatalf("check_status: %v", err)
	}
	if txt, ok := stRes.Content[0].(*mcp.TextContent); !ok || !strings.Contains(txt.Text, "v0.2.0") {
		t.Fatalf("check_status text missing v0.2.0: %+v", stRes.Content)
	}

	lmRes, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_models"})
	if err != nil {
		t.Fatalf("list_models: %v", err)
	}
	lmSC, _ := lmRes.StructuredContent.(map[string]any)
	modelsList, _ := lmSC["models"].([]any)
	if len(modelsList) == 0 {
		t.Fatalf("list_models empty: %#v", lmSC)
	}
	firstModel, _ := modelsList[0].(map[string]any)
	if firstModel["engine_version"] != "v0.2.0" {
		t.Fatalf("list_models active model missing engine_version v0.2.0: %#v", firstModel)
	}

	if _, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "setup_engine",
		Arguments: map[string]any{"upgrade_engine": true},
	}); err != nil {
		t.Fatalf("setup_engine: %v", err)
	}
	if fb.setupCalls != 1 || !fb.upgradeEngine {
		t.Fatalf("Setup calls=%d upgradeEngine=%v, want 1 and true", fb.setupCalls, fb.upgradeEngine)
	}
}

func TestRemoteBackendSetupPassesUpgradeFlag(t *testing.T) {
	var got struct {
		UpgradeEngine bool `json:"upgrade_engine"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/setup" {
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	rb := NewRemote(srv.URL, "", "")
	if err := rb.Setup(context.Background(), true); err != nil {
		t.Fatalf("RemoteBackend.Setup: %v", err)
	}
	if !got.UpgradeEngine {
		t.Fatal("RemoteBackend.Setup did not send upgrade_engine=true")
	}
}
