package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/OrbiqLabs/orbiq-mcp/internal/api"
	"github.com/OrbiqLabs/orbiq-mcp/internal/app"
	"github.com/OrbiqLabs/orbiq-mcp/internal/store"
	"github.com/OrbiqLabs/orbiq-mcp/internal/synth"
)

// Backend is what the MCP tools need. LocalBackend runs inside the daemon;
// RemoteBackend proxies to a daemon over its REST API (stdio mode).
type Backend interface {
	Status(ctx context.Context) (api.StatusResponse, error)
	Voices(ctx context.Context, search, sort, dir string) ([]store.Voice, error)
	Voice(ctx context.Context, id string) (store.Voice, error)
	VoiceAudio(ctx context.Context, id string) ([]byte, error) // reference recording (WAV)
	CloneVoice(ctx context.Context, meta store.Voice, wavBytes []byte) (store.Voice, error)
	Generate(ctx context.Context, req synth.Request) (store.Item, error)
	Audio(ctx context.Context, historyID string) ([]byte, error)
	History(ctx context.Context, search string, limit int) ([]store.Item, error)
	Setup(ctx context.Context, upgradeEngine bool) error
	UIURL() string
	OutputDir() string
	OutputMode() string
}

// ---------------------------------------------------------------- local

type LocalBackend struct {
	A   *app.App
	API *api.Server
}

func (b *LocalBackend) Status(ctx context.Context) (api.StatusResponse, error) {
	return b.API.Status(ctx), nil
}

func (b *LocalBackend) Voices(_ context.Context, search, sort, dir string) ([]store.Voice, error) {
	return b.A.Voices.List(search, sort, dir), nil
}

func (b *LocalBackend) Voice(_ context.Context, id string) (store.Voice, error) {
	return b.A.Voices.Get(id)
}

func (b *LocalBackend) VoiceAudio(_ context.Context, id string) ([]byte, error) {
	if _, err := b.A.Voices.Get(id); err != nil {
		return nil, err
	}
	return b.A.Voices.RefWav(id)
}

func (b *LocalBackend) CloneVoice(_ context.Context, meta store.Voice, raw []byte) (store.Voice, error) {
	return b.A.ImportVoice(meta, raw)
}

func (b *LocalBackend) Generate(ctx context.Context, req synth.Request) (store.Item, error) {
	it, _, err := b.A.Synth.Generate(ctx, req)
	return it, err
}

func (b *LocalBackend) Audio(_ context.Context, id string) ([]byte, error) {
	if _, err := b.A.History.Get(id); err != nil {
		return nil, err
	}
	return os.ReadFile(b.A.History.AudioPath(id))
}

func (b *LocalBackend) History(_ context.Context, search string, limit int) ([]store.Item, error) {
	items, _ := b.A.History.List(search, 0, limit)
	return items, nil
}

func (b *LocalBackend) Setup(_ context.Context, upgradeEngine bool) error {
	return b.A.RunSetupWithOptions(app.SetupOptions{UpgradeEngine: upgradeEngine})
}

func (b *LocalBackend) UIURL() string      { return "http://" + b.A.Cfg.Get().Listen }
func (b *LocalBackend) OutputDir() string  { return b.A.Cfg.Get().OutputDir }
func (b *LocalBackend) OutputMode() string { return b.A.Cfg.Get().OutputMode }

// ---------------------------------------------------------------- remote

type RemoteBackend struct {
	Base    string // http://127.0.0.1:7788
	OutDir  string
	OutMode string
	hc      *http.Client
}

func NewRemote(base, outDir, outMode string) *RemoteBackend {
	return &RemoteBackend{Base: strings.TrimRight(base, "/"), OutDir: outDir, OutMode: outMode, hc: &http.Client{}}
}

func (b *RemoteBackend) do(ctx context.Context, method, path string, body io.Reader, ctype string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, b.Base+path, body)
	if err != nil {
		return err
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := b.hc.Do(req)
	if err != nil {
		return fmt.Errorf("orbiq daemon unreachable at %s: %w", b.Base, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &e) == nil && e.Error != "" {
			if resp.StatusCode == http.StatusNotFound {
				return fmt.Errorf("%w: %s", store.ErrNotFound, e.Error)
			}
			return errors.New(e.Error)
		}
		return fmt.Errorf("%s %s: %s", method, path, resp.Status)
	}
	if out == nil {
		return nil
	}
	if p, ok := out.(*[]byte); ok {
		*p = data
		return nil
	}
	return json.Unmarshal(data, out)
}

func (b *RemoteBackend) Status(ctx context.Context) (api.StatusResponse, error) {
	var s api.StatusResponse
	return s, b.do(ctx, http.MethodGet, "/api/status", nil, "", &s)
}

func (b *RemoteBackend) Voices(ctx context.Context, search, sort, dir string) ([]store.Voice, error) {
	q := url.Values{"search": {search}, "sort": {sort}, "dir": {dir}}
	var r struct {
		Voices []store.Voice `json:"voices"`
	}
	return r.Voices, b.do(ctx, http.MethodGet, "/api/voices?"+q.Encode(), nil, "", &r)
}

func (b *RemoteBackend) Voice(ctx context.Context, id string) (store.Voice, error) {
	var v store.Voice
	return v, b.do(ctx, http.MethodGet, "/api/voices/"+url.PathEscape(id), nil, "", &v)
}

func (b *RemoteBackend) VoiceAudio(ctx context.Context, id string) ([]byte, error) {
	var data []byte
	return data, b.do(ctx, http.MethodGet, "/api/voices/"+url.PathEscape(id)+"/audio", nil, "", &data)
}

func (b *RemoteBackend) CloneVoice(ctx context.Context, meta store.Voice, raw []byte) (store.Voice, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "ref.wav")
	_, _ = fw.Write(raw)
	_ = mw.WriteField("name", meta.Name)
	_ = mw.WriteField("language", meta.Language)
	_ = mw.WriteField("description", meta.Description)
	_ = mw.WriteField("ref_text", meta.RefText)
	_ = mw.WriteField("tags", strings.Join(meta.Tags, ","))
	_ = mw.Close()
	var v store.Voice
	return v, b.do(ctx, http.MethodPost, "/api/voices", &buf, mw.FormDataContentType(), &v)
}

func (b *RemoteBackend) Generate(ctx context.Context, req synth.Request) (store.Item, error) {
	body, _ := json.Marshal(req)
	var r struct {
		Item store.Item `json:"item"`
	}
	return r.Item, b.do(ctx, http.MethodPost, "/api/tts", bytes.NewReader(body), "application/json", &r)
}

func (b *RemoteBackend) Audio(ctx context.Context, id string) ([]byte, error) {
	var data []byte
	return data, b.do(ctx, http.MethodGet, "/api/history/"+url.PathEscape(id)+"/audio", nil, "", &data)
}

func (b *RemoteBackend) History(ctx context.Context, search string, limit int) ([]store.Item, error) {
	q := url.Values{"search": {search}, "limit": {fmt.Sprint(limit)}}
	var r struct {
		Items []store.Item `json:"items"`
	}
	return r.Items, b.do(ctx, http.MethodGet, "/api/history?"+q.Encode(), nil, "", &r)
}

func (b *RemoteBackend) Setup(ctx context.Context, upgradeEngine bool) error {
	body, _ := json.Marshal(struct {
		UpgradeEngine bool `json:"upgrade_engine"`
	}{UpgradeEngine: upgradeEngine})
	return b.do(ctx, http.MethodPost, "/api/setup", bytes.NewReader(body), "application/json", nil)
}

func (b *RemoteBackend) UIURL() string      { return b.Base }
func (b *RemoteBackend) OutputDir() string  { return b.OutDir }
func (b *RemoteBackend) OutputMode() string { return b.OutMode }

// Ping reports whether a daemon answers at base.
func Ping(base string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/api/status", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
