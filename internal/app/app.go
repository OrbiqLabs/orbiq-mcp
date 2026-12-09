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

var installEngine = engine.InstallEngine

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
	a.Sup.SetPIDFile(filepath.Join(cfg.DataDir(), "engine.pid"))
	a.Synth = synth.NewService(a.Voices, a.History, a.Sup, a.Bus)
	a.Synth.Model = func() string { c := cfg.Get(); return c.Model + ":" + c.Quant }
	a.Synth.NativeLongForm = a.EngineSupportsNativeLongForm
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
		tag string
		dir string
		mod time.Time
	}
	var cs []cand
	for _, e := range ents {
		d := filepath.Join(root, e.Name())
		if st, err := os.Stat(engine.ServerBinary(d)); err == nil && e.IsDir() {
			cs = append(cs, cand{e.Name(), d, st.ModTime()})
		}
	}
	sort.Slice(cs, func(i, j int) bool {
		if cmp := engine.CompareSemver(cs[i].tag, cs[j].tag); cmp != 0 {
			return cmp > 0
		}
		return cs[i].mod.After(cs[j].mod)
	})
	if len(cs) == 0 {
		return ""
	}
	return cs[0].dir
}

// EngineVersion returns the resolved managed engine tag (e.g. "v0.2.0"),
// or "" for external/custom engines or when no engine is installed.
func (a *App) EngineVersion() string {
	c := a.Cfg.Get()
	if c.EngineURL != "" || c.EngineDir != "" {
		return ""
	}
	ed := a.EngineDir()
	if ed == "" {
		return ""
	}
	root := filepath.Clean(filepath.Join(a.Cfg.DataDir(), "engine"))
	if filepath.Dir(filepath.Clean(ed)) != root {
		return ""
	}
	return filepath.Base(ed)
}

// EngineSupportsNativeLongForm reports whether the configured engine supports
// orbiq-engine v0.2.0 native long-form synthesis and 4-voice LRU caching.
func (a *App) EngineSupportsNativeLongForm() bool {
	if os.Getenv("ORBIQ_CLIENT_CHUNK") == "1" {
		return false
	}
	return !engine.IsLegacyEngineTag(a.EngineVersion())
}

// Readiness summarises what is installed.
type Readiness struct {
	External      bool          `json:"external"`
	EngineDir     string        `json:"engine_dir"`
	EngineOK      bool          `json:"engine_ok"`
	EngineVersion string        `json:"engine_version,omitempty"`
	ModelDir      string        `json:"model_dir"`
	ModelOK       bool          `json:"model_ok"`
	Model         models.Spec   `json:"model"`  // configured model (name, vendor, capabilities)
	Models        []models.Spec `json:"models"` // catalog of installable models
	VoiceCount    int           `json:"voice_count"`
	Quant         string        `json:"quant"`
	DataDir       string        `json:"data_dir"`
	OutputDir     string        `json:"output_dir"`
	ListenAddr    string        `json:"listen"`
	AppVersion    string        `json:"version"`
	QueueLength   int           `json:"queue_length"`
	HistoryCount  int           `json:"history_count"`
	Executable    string        `json:"executable"` // for MCP client config snippets
}

func (a *App) Readiness() Readiness {
	c := a.Cfg.Get()
	ed := a.EngineDir()
	md := a.Cfg.ModelDir()
	spec := models.Get(c.Model)
	_, total := a.History.List("", 0, 0)
	exe, _ := os.Executable()
	return Readiness{
		Executable:    exe,
		External:      c.EngineURL != "",
		EngineDir:     ed,
		EngineOK:      ed != "",
		EngineVersion: a.EngineVersion(),
		ModelDir:      md,
		ModelOK:       spec.Ready(md, c.Quant),
		Model:         spec,
		Models:        models.All(),
		VoiceCount:    a.Voices.Count(),
		Quant:         c.Quant,
		DataDir:       a.Cfg.DataDir(),
		OutputDir:     c.OutputDir,
		ListenAddr:    c.Listen,
		AppVersion:    Version,
		QueueLength:   a.Synth.QueueLength(),
		HistoryCount:  total,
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

// SetupOptions configures RunSetupWithOptions.
type SetupOptions struct {
	UpgradeEngine bool `json:"upgrade_engine,omitempty"`
}

// RunSetup installs whatever is missing (engine, model, preset voices) and starts the engine.
// It returns immediately; progress is published as "setup" events.
func (a *App) RunSetup() error {
	return a.RunSetupWithOptions(SetupOptions{})
}

// RunSetupWithOptions runs setup, optionally upgrading the managed engine to the latest release.
func (a *App) RunSetupWithOptions(opts SetupOptions) error {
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
		err := a.setupSteps(ctx, opts)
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

func (a *App) setupSteps(ctx context.Context, opts SetupOptions) error {
	c := a.Cfg.Get()
	prevDir := a.EngineDir()
	if c.EngineURL == "" && c.EngineDir == "" && (prevDir == "" || opts.UpgradeEngine) {
		reqTag := c.EngineTag
		if opts.UpgradeEngine {
			reqTag = ""
		}
		var last time.Time
		var lastDone int64
		_, tag, err := installEngine(ctx, config.DefaultEngineRepo, reqTag,
			filepath.Join(a.Cfg.DataDir(), "engine"), func(done, total int64) {
				a.updateSetup(func(s *SetupState) {
					s.Phase, s.File, s.Index, s.Count, s.Done, s.Total = "engine", "orbiq-engine", 0, 1, done, total
					s.BytesPerS = rate(&last, &lastDone, done)
				})
			})
		if err != nil {
			return err
		}
		if opts.UpgradeEngine && c.EngineTag != "" {
			if _, err := a.Cfg.Update(func(cfg *config.Config) { cfg.EngineTag = "" }); err != nil {
				return err
			}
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
	if opts.UpgradeEngine && a.EngineDir() != prevDir && a.Sup.Status().State != engine.StateStopped {
		if err := a.Sup.StopAndWait(8 * time.Second); err != nil {
			return err
		}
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
