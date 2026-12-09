// Package api is the daemon's REST + SSE surface used by the playground and the stdio proxy.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/OrbiqLabs/orbiq-mcp/internal/app"
	"github.com/OrbiqLabs/orbiq-mcp/internal/config"
	"github.com/OrbiqLabs/orbiq-mcp/internal/engine"
	"github.com/OrbiqLabs/orbiq-mcp/internal/models"
	"github.com/OrbiqLabs/orbiq-mcp/internal/store"
	"github.com/OrbiqLabs/orbiq-mcp/internal/synth"
)

type Server struct{ A *app.App }

// StatusResponse is GET /api/status.
type StatusResponse struct {
	Readiness app.Readiness  `json:"readiness"`
	Engine    engine.Status  `json:"engine"`
	GPU       *engine.GPU    `json:"gpu,omitempty"`
	Setup     app.SetupState `json:"setup"`
}

func (s *Server) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/status", s.status)
	mux.HandleFunc("GET /api/events", s.events)
	mux.HandleFunc("POST /api/setup", s.setup)
	mux.HandleFunc("POST /api/setup/cancel", s.setupCancel)
	mux.HandleFunc("POST /api/engine/start", s.engineStart)
	mux.HandleFunc("POST /api/engine/stop", s.engineStop)
	mux.HandleFunc("GET /api/engine/logs", s.engineLogs)
	mux.HandleFunc("GET /api/engine/latest", s.engineLatest)
	mux.HandleFunc("GET /api/config", s.getConfig)
	mux.HandleFunc("PATCH /api/config", s.patchConfig)

	mux.HandleFunc("GET /api/voices", s.listVoices)
	mux.HandleFunc("POST /api/voices", s.createVoice)
	mux.HandleFunc("GET /api/voices/{id}", s.getVoice)
	mux.HandleFunc("PATCH /api/voices/{id}", s.patchVoice)
	mux.HandleFunc("DELETE /api/voices/{id}", s.deleteVoice)
	mux.HandleFunc("GET /api/voices/{id}/audio", s.voiceAudio)

	mux.HandleFunc("POST /api/tts", s.tts)
	mux.HandleFunc("GET /api/history", s.listHistory)
	mux.HandleFunc("GET /api/history/{id}", s.getHistory)
	mux.HandleFunc("DELETE /api/history/{id}", s.deleteHistory)
	mux.HandleFunc("GET /api/history/{id}/audio", s.historyAudio)
}

// ---------------------------------------------------------------- helpers

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	if errors.Is(err, store.ErrNotFound) {
		code = http.StatusNotFound
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 8<<20))
	return dec.Decode(v)
}

// ---------------------------------------------------------------- status & engine

func (s *Server) Status(ctx context.Context) StatusResponse {
	out := StatusResponse{Readiness: s.A.Readiness(), Engine: s.A.Sup.Status(), Setup: s.A.SetupState()}
	if out.Engine.State != engine.StateExternal {
		if g, ok := engine.QueryGPU(ctx, s.A.Cfg.Get().CUDADevice); ok {
			out.GPU = &g
		}
	}
	return out
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.Status(r.Context()))
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	ch, unsub := s.A.Bus.Subscribe()
	defer unsub()
	send := func(typ string, v any) bool {
		b, _ := json.Marshal(v)
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", typ, b); err != nil {
			return false
		}
		fl.Flush()
		return true
	}
	if !send("engine", s.A.Sup.Status()) || !send("setup", s.A.SetupState()) {
		return
	}
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-ch:
			if !ok || !send(ev.Type, ev.Data) {
				return
			}
		case <-ping.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UpgradeEngine bool `json:"upgrade_engine"`
	}
	if r.Body != nil {
		if err := decode(r, &in); err != nil && !errors.Is(err, io.EOF) {
			writeErr(w, 400, err)
			return
		}
	}
	if err := s.A.RunSetupWithOptions(app.SetupOptions{UpgradeEngine: in.UpgradeEngine}); err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 202, s.A.SetupState())
}

func (s *Server) engineLatest(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	latest, err := engine.LatestReleaseTag(ctx, config.DefaultEngineRepo)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	installed := s.A.EngineVersion()
	updateAvail := installed != "" && latest != "" && engine.CompareSemver(latest, installed) > 0
	writeJSON(w, 200, map[string]any{
		"installed":        installed,
		"latest":           latest,
		"update_available": updateAvail,
	})
}

func (s *Server) setupCancel(w http.ResponseWriter, r *http.Request) {
	s.A.CancelSetup()
	writeJSON(w, 200, s.A.SetupState())
}

func (s *Server) engineStart(w http.ResponseWriter, r *http.Request) {
	if err := s.A.StartEngine(); err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 202, s.A.Sup.Status())
}

func (s *Server) engineStop(w http.ResponseWriter, r *http.Request) {
	s.A.Sup.Stop()
	writeJSON(w, 200, s.A.Sup.Status())
}

func (s *Server) engineLogs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"lines": s.A.Sup.Logs()})
}

// configView is the user-editable subset.
type configView struct {
	Model      *string `json:"model,omitempty"`
	ModelDir   *string `json:"model_dir,omitempty"`
	EngineDir  *string `json:"engine_dir,omitempty"`
	EngineURL  *string `json:"engine_url,omitempty"`
	OutputDir  *string `json:"output_dir,omitempty"`
	OutputMode *string `json:"output_mode,omitempty"`
	VRAMBudget *int    `json:"vram_budget_mb,omitempty"`
	CUDADevice *int    `json:"cuda_device,omitempty"`
	AutoStart  *bool   `json:"auto_start,omitempty"`
}

func (s *Server) getConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.A.Cfg.Get())
}

func (s *Server) patchConfig(w http.ResponseWriter, r *http.Request) {
	var v configView
	if err := decode(r, &v); err != nil {
		writeErr(w, 400, err)
		return
	}
	if v.OutputMode != nil && !validMode(*v.OutputMode) {
		writeErr(w, 400, errors.New("output_mode must be files, resources or both"))
		return
	}
	if v.Model != nil && !models.Known(strings.TrimSpace(*v.Model)) {
		writeErr(w, 400, errors.New("unknown model "+*v.Model))
		return
	}
	_, err := s.A.Cfg.Update(func(c *config.Config) {
		set := func(dst *string, src *string) {
			if src != nil {
				*dst = strings.TrimSpace(*src)
			}
		}
		set(&c.Model, v.Model) // a model change clears repo, quant and model_dir
		set(&c.ModelDir, v.ModelDir)
		set(&c.EngineDir, v.EngineDir)
		set(&c.EngineURL, v.EngineURL)
		set(&c.OutputDir, v.OutputDir)
		set(&c.OutputMode, v.OutputMode)
		if v.VRAMBudget != nil {
			c.VRAMBudget = max(0, *v.VRAMBudget)
		}
		if v.CUDADevice != nil {
			c.CUDADevice = max(0, *v.CUDADevice)
		}
		if v.AutoStart != nil {
			c.AutoStart = *v.AutoStart
		}
	})
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, s.A.Cfg.Get())
}

func validMode(m string) bool { return m == "files" || m == "resources" || m == "both" }

// ---------------------------------------------------------------- voices

func (s *Server) listVoices(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	vs := s.A.Voices.List(q.Get("search"), q.Get("sort"), q.Get("dir"))
	writeJSON(w, 200, map[string]any{"voices": vs})
}

func (s *Server) getVoice(w http.ResponseWriter, r *http.Request) {
	v, err := s.A.Voices.Get(r.PathValue("id"))
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	writeJSON(w, 200, v)
}

// createVoice accepts multipart: file (WAV), name, language, description, ref_text, tags (comma separated).
func (s *Server) createVoice(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		writeErr(w, 400, err)
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		writeErr(w, 400, errors.New("missing reference audio (WAV)"))
		return
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	refText := strings.TrimSpace(r.FormValue("ref_text"))
	if name == "" || refText == "" {
		writeErr(w, 400, errors.New("name and ref_text (exact transcript of the clip) are required"))
		return
	}
	var tags []string
	for _, t := range strings.Split(r.FormValue("tags"), ",") {
		if t = strings.TrimSpace(t); t != "" {
			tags = append(tags, t)
		}
	}
	v, err := s.A.ImportVoice(store.Voice{
		Name: name, Language: strings.TrimSpace(r.FormValue("language")),
		Description: strings.TrimSpace(r.FormValue("description")), RefText: refText, Tags: tags,
	}, raw)
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 201, v)
}

func (s *Server) patchVoice(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Name        *string  `json:"name"`
		Language    *string  `json:"language"`
		Description *string  `json:"description"`
		RefText     *string  `json:"ref_text"`
		Tags        []string `json:"tags"`
	}
	if err := decode(r, &p); err != nil {
		writeErr(w, 400, err)
		return
	}
	v, err := s.A.Voices.Update(r.PathValue("id"), func(v *store.Voice) {
		if p.Name != nil && strings.TrimSpace(*p.Name) != "" {
			v.Name = strings.TrimSpace(*p.Name)
		}
		if p.Language != nil {
			v.Language = strings.TrimSpace(*p.Language)
		}
		if p.Description != nil {
			v.Description = strings.TrimSpace(*p.Description)
		}
		if p.RefText != nil && strings.TrimSpace(*p.RefText) != "" {
			v.RefText = strings.TrimSpace(*p.RefText)
		}
		if p.Tags != nil {
			v.Tags = p.Tags
		}
	})
	if err != nil {
		writeErr(w, 400, err)
		return
	}
	s.A.Bus.Publish("voices", map[string]string{"updated": v.ID})
	writeJSON(w, 200, v)
}

func (s *Server) deleteVoice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.A.Voices.Delete(id); err != nil {
		writeErr(w, 400, err)
		return
	}
	s.A.Bus.Publish("voices", map[string]string{"deleted": id})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) voiceAudio(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.A.Voices.Get(id); err != nil {
		writeErr(w, 404, err)
		return
	}
	serveWav(w, r, s.A.Voices.RefPath(id), id+".wav")
}

// ---------------------------------------------------------------- synthesis & history

func (s *Server) tts(w http.ResponseWriter, r *http.Request) {
	var req synth.Request
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, err)
		return
	}
	if req.Source == "" {
		req.Source = "playground"
	}
	item, jobID, err := s.A.Synth.Generate(r.Context(), req)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		writeJSON(w, 400, map[string]string{"error": err.Error(), "job_id": jobID})
		return
	}
	writeJSON(w, 200, map[string]any{"job_id": jobID, "item": item})
}

func (s *Server) listHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	off, _ := strconv.Atoi(q.Get("offset"))
	lim, _ := strconv.Atoi(q.Get("limit"))
	if lim <= 0 || lim > 200 {
		lim = 50
	}
	items, total := s.A.History.List(q.Get("search"), max(off, 0), lim)
	writeJSON(w, 200, map[string]any{"items": items, "total": total})
}

func (s *Server) getHistory(w http.ResponseWriter, r *http.Request) {
	it, err := s.A.History.Get(r.PathValue("id"))
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	writeJSON(w, 200, it)
}

func (s *Server) deleteHistory(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.A.History.Delete(id); err != nil {
		writeErr(w, 400, err)
		return
	}
	s.A.Bus.Publish("history", map[string]string{"deleted": id})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) historyAudio(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	it, err := s.A.History.Get(id)
	if err != nil {
		writeErr(w, 404, err)
		return
	}
	name := DownloadName(it)
	serveWav(w, r, s.A.History.AudioPath(id), name)
}

// DownloadName builds "orbiq_<voice>_<yyyymmdd-hhmmss>.wav".
func DownloadName(it store.Item) string {
	voice := "voice"
	if len(it.Segments) > 0 {
		voice = it.Segments[0].VoiceName
	}
	if it.Kind == "dialogue" {
		voice = "dialogue"
	}
	return "orbiq_" + slug(voice) + "_" + it.CreatedAt.Local().Format("20060102-150405") + ".wav"
}

func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		return "voice"
	}
	return b.String()
}

func serveWav(w http.ResponseWriter, r *http.Request, path, name string) {
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(name)}))
	}
	http.ServeFile(w, r, path)
}

// ---------------------------------------------------------------- security

// LocalOnly blocks DNS-rebinding (non-loopback Host) and cross-site browser requests.
func LocalOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if !isLoopbackName(host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && r.Method != http.MethodGet && r.Method != http.MethodHead {
			u, err := url.Parse(o)
			if err != nil || !isLoopbackName(u.Hostname()) {
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func isLoopbackName(h string) bool {
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(h, "[]"))
	return ip != nil && ip.IsLoopback()
}
