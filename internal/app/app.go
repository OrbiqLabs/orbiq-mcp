// Package app wires configuration, storage, the engine supervisor and the synthesis queue.
package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/OrbiqLabs/orbiq-mcp/internal/config"
	"github.com/OrbiqLabs/orbiq-mcp/internal/engine"
	"github.com/OrbiqLabs/orbiq-mcp/internal/events"
	"github.com/OrbiqLabs/orbiq-mcp/internal/models"
	"github.com/OrbiqLabs/orbiq-mcp/internal/store"
	"github.com/OrbiqLabs/orbiq-mcp/internal/synth"
	"github.com/OrbiqLabs/orbiq-mcp/internal/wav"
)

// Version is overridden at release time with -ldflags "-X .../internal/app.Version=x.y.z".
var Version = "0.1.0"

type App struct {
	Cfg     *config.Store
	Bus     *events.Bus
	Voices  *store.Voices
	History *store.History
	Sup     *engine.Supervisor
	Synth   *synth.Service

	setupMu sync.Mutex
	setup   SetupState
	cancel  context.CancelFunc
}

// SetupState drives the onboarding screen.
type SetupState struct {
	Running   bool    `json:"running"`
	Phase     string  `json:"phase"` // engine | model | voices | starting | done
	File      string  `json:"file,omitempty"`
	Index     int     `json:"index"`
	Count     int     `json:"count"`
	Done      int64   `json:"done"`
	Total     int64   `json:"total"`
	BytesPerS float64 `json:"bytes_per_s"`
	Error     string  `json:"error,omitempty"`
}

func New() (*App, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	a := &App{Cfg: cfg, Bus: events.NewBus()}
	if a.Voices, err = store.OpenVoices(cfg.Sub("voices")); err != nil {
		return nil, err
	}
	if a.History, err = store.OpenHistory(cfg.Sub("history")); err != nil {
		return nil, err
	}
	a.Sup = engine.NewSupervisor(func(st engine.Status) { a.Bus.Publish("engine", st) })
	a.Synth = synth.NewService(a.Voices, a.History, a.Sup, a.Bus)
	a.Synth.Model = func() string { c := cfg.Get(); return c.Model + ":" + c.Quant }
	return a, nil
}

// EngineDir returns the engine directory in use ("" if none is installed).
func (a *App) EngineDir() string {
	c := a.Cfg.Get()
	if c.EngineDir != "" {
		return c.EngineDir
	}
	root := filepath.Join(a.Cfg.DataDir(), "engine")
	if c.EngineTag != "" {
		d := filepath.Join(root, c.EngineTag)
		if _, err := os.Stat(engine.ServerBinary(d)); err == nil {
			return d
		}
		return ""
	}
	ents, _ := os.ReadDir(root)
	type cand struct {
		dir string
		mod time.Time
	}
	var cs []cand
	for _, e := range ents {
		d := filepath.Join(root, e.Name())
		if st, err := os.Stat(engine.ServerBinary(d)); err == nil && e.IsDir() {
			cs = append(cs, cand{d, st.ModTime()})
		}
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].mod.After(cs[j].mod) })
	if len(cs) == 0 {
		return ""
	}
	return cs[0].dir
}

// Readiness summarises what is installed.
type Readiness struct {
	External     bool          `json:"external"`
	EngineDir    string        `json:"engine_dir"`
	EngineOK     bool          `json:"engine_ok"`
	ModelDir     string        `json:"model_dir"`
	ModelOK      bool          `json:"model_ok"`
	Model        models.Spec   `json:"model"`  // configured model (name, vendor, capabilities)
	Models       []models.Spec `json:"models"` // catalog of installable models
	VoiceCount   int           `json:"voice_count"`
	Quant        string        `json:"quant"`
	DataDir      string        `json:"data_dir"`
	OutputDir    string        `json:"output_dir"`
	ListenAddr   string        `json:"listen"`
	AppVersion   string        `json:"version"`
	QueueLength  int           `json:"queue_length"`
	HistoryCount int           `json:"history_count"`
	Executable   string        `json:"executable"` // for MCP client config snippets
}

func (a *App) Readiness() Readiness {
	c := a.Cfg.Get()
	ed := a.EngineDir()
	md := a.Cfg.ModelDir()
	spec := models.Get(c.Model)
	_, total := a.History.List("", 0, 0)
	exe, _ := os.Executable()
	return Readiness{
		Executable:   exe,
		External:     c.EngineURL != "",
		EngineDir:    ed,
		EngineOK:     ed != "",
		ModelDir:     md,
		ModelOK:      spec.Ready(md, c.Quant),
		Model:        spec,
		Models:       models.All(),
		VoiceCount:   a.Voices.Count(),
		Quant:        c.Quant,
		DataDir:      a.Cfg.DataDir(),
		OutputDir:    c.OutputDir,
		ListenAddr:   c.Listen,
		AppVersion:   Version,
		QueueLength:  a.Synth.QueueLength(),
		HistoryCount: total,
	}
}

// Boot starts the engine when everything is in place (or attaches to ORBIQ_URL).
func (a *App) Boot() {
	c := a.Cfg.Get()
	if c.EngineURL != "" {
		a.Sup.UseExternal(c.EngineURL)
		go a.ensurePresets(context.Background())
		return
	}
	r := a.Readiness()
	if c.AutoStart && r.EngineOK && r.ModelOK {
		go a.ensurePresets(context.Background())
		_ = a.StartEngine()
	}
}

func (a *App) StartEngine() error {
	r := a.Readiness()
	if !r.EngineOK {
		return errors.New("engine is not installed")
	}
	if !r.ModelOK {
		return errors.New("model is not downloaded")
	}
	c := a.Cfg.Get()
	return a.Sup.Start(engine.LaunchSpec{
		Binary:     engine.ServerBinary(r.EngineDir),
		ModelDir:   r.ModelDir,
		Quant:      c.Quant,
		Port:       c.EnginePort,
		CUDADevice: c.CUDADevice,
		VRAMBudget: c.VRAMBudget,
	})
}

func (a *App) SetupState() SetupState {
	a.setupMu.Lock()
	defer a.setupMu.Unlock()
	return a.setup
}

func (a *App) updateSetup(fn func(*SetupState)) {
	a.setupMu.Lock()
	fn(&a.setup)
	st := a.setup
	a.setupMu.Unlock()
	a.Bus.Publish("setup", st)
}

// RunSetup installs whatever is missing (engine, model, preset voices) and starts the engine.
// It returns immediately; progress is published as "setup" events.
func (a *App) RunSetup() error {
	a.setupMu.Lock()
	if a.setup.Running {
		a.setupMu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.setup = SetupState{Running: true, Phase: "engine"}
	a.setupMu.Unlock()
	go func() {
		err := a.setupSteps(ctx)
		a.updateSetup(func(s *SetupState) {
			s.Running = false
			if err != nil {
				s.Error = err.Error()
			} else {
				s.Phase, s.Error = "done", ""
			}
		})
	}()
	return nil
}

func (a *App) CancelSetup() {
	a.setupMu.Lock()
	if a.cancel != nil {
		a.cancel()
	}
	a.setupMu.Unlock()
}

func (a *App) setupSteps(ctx context.Context) error {
	c := a.Cfg.Get()
	if c.EngineURL == "" && a.EngineDir() == "" {
		var last time.Time
		var lastDone int64
		_, tag, err := engine.InstallEngine(ctx, config.DefaultEngineRepo, c.EngineTag,
			filepath.Join(a.Cfg.DataDir(), "engine"), func(done, total int64) {
				a.updateSetup(func(s *SetupState) {
					s.Phase, s.File, s.Index, s.Count, s.Done, s.Total = "engine", "orbiq-engine", 0, 1, done, total
					s.BytesPerS = rate(&last, &lastDone, done)
				})
			})
		if err != nil {
			return err
		}
		a.updateSetup(func(s *SetupState) { s.File = "orbiq-engine " + tag })
	}
	if c.EngineURL == "" && !models.Get(c.Model).Ready(a.Cfg.ModelDir(), c.Quant) {
		var last time.Time
		var lastDone int64
		var lastFile string
		err := engine.InstallModel(ctx, c.ModelRepo, c.Quant, a.Cfg.ModelDir(),
			func(file string, i, n int, done, total int64) {
				if file != lastFile {
					lastFile, lastDone, last = file, 0, time.Time{}
				}
				a.updateSetup(func(s *SetupState) {
					s.Phase, s.File, s.Index, s.Count, s.Done, s.Total = "model", file, i, n, done, total
					s.BytesPerS = rate(&last, &lastDone, done)
				})
			})
		if err != nil {
			return err
		}
	}
	a.updateSetup(func(s *SetupState) { s.Phase, s.File, s.Done, s.Total = "voices", "", 0, 0 })
	if err := a.ensurePresets(ctx); err != nil {
		return err
	}
	if c.EngineURL != "" {
		return nil
	}
	a.updateSetup(func(s *SetupState) { s.Phase = "starting" })
	return a.StartEngine()
}

// rate is an exponential moving average of bytes per second.
func rate(last *time.Time, lastDone *int64, done int64) float64 {
	now := time.Now()
	if last.IsZero() {
		*last, *lastDone = now, done
		return 0
	}
	dt := now.Sub(*last).Seconds()
	if dt <= 0 {
		return 0
	}
	r := float64(done-*lastDone) / dt
	*last, *lastDone = now, done
	return r
}

// ImportVoice normalises any WAV to engine format and stores it.
func (a *App) ImportVoice(meta store.Voice, raw []byte) (store.Voice, error) {
	norm, audio, err := wav.Normalize(raw)
	if err != nil {
		return store.Voice{}, err
	}
	d := audio.Duration()
	if d < 2 {
		return store.Voice{}, errors.New("reference is too short: use 5-15 seconds of clean speech")
	}
	if d > 30 {
		return store.Voice{}, errors.New("reference is too long: trim it to 5-15 seconds")
	}
	meta.Duration = d
	meta.Peaks = wav.Peaks(audio, 64)
	v, err := a.Voices.Create(meta, norm)
	if err == nil {
		a.Bus.Publish("voices", map[string]string{"added": v.ID})
	}
	return v, err
}
