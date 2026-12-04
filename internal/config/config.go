// Package config resolves the data directory and persisted settings.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/OrbiqLabs/orbiq-mcp/internal/models"
)

const (
	DefaultListen     = "127.0.0.1:7788"
	DefaultEnginePort = 7789
	DefaultEngineRepo = "OrbiqLabs/orbiq-engine"
)

// Config is persisted to <data>/config.json. Environment variables override it.
type Config struct {
	Listen     string `json:"listen"`      // daemon address (UI + API + MCP over HTTP)
	EnginePort int    `json:"engine_port"` // supervised orbiq-server port
	EngineURL  string `json:"engine_url"`  // use an existing orbiq-server instead of supervising one
	EngineDir  string `json:"engine_dir"`  // directory holding bin/orbiq-server (empty = managed download)
	EngineTag  string `json:"engine_tag"`  // release tag of the managed engine ("" = latest)
	Model      string `json:"model"`       // catalog id (internal/models); empty = models.Default
	ModelDir   string `json:"model_dir"`   // model bundle directory (empty = <data>/models/<model dir>)
	ModelRepo  string `json:"model_repo"`  // Hugging Face repo override (empty = the model's own)
	Quant      string `json:"quant"`       // empty = the model's default quant
	CUDADevice int    `json:"cuda_device"`
	VRAMBudget int    `json:"vram_budget_mb"` // 0 = engine auto
	OutputDir  string `json:"output_dir"`     // where MCP text_to_speech saves files
	OutputMode string `json:"output_mode"`    // files | resources | both
	AutoStart  bool   `json:"auto_start"`     // start the engine when the daemon starts
}

type Store struct {
	mu   sync.RWMutex
	path string
	cfg  Config
	data string
}

// DataDir is ORBIQ_HOME or ~/.orbiq.
func DataDir() string {
	if d := os.Getenv("ORBIQ_HOME"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".orbiq"
	}
	return filepath.Join(home, ".orbiq")
}

func defaults(data string) Config {
	home, _ := os.UserHomeDir()
	out := filepath.Join(home, "Desktop")
	if st, err := os.Stat(out); err != nil || !st.IsDir() {
		out = filepath.Join(data, "outputs")
	}
	return Config{
		Listen:     DefaultListen,
		EnginePort: DefaultEnginePort,
		Model:      models.Default,
		OutputDir:  out,
		OutputMode: "files",
		AutoStart:  true,
	}
}

// Load reads config.json (if any) and applies environment overrides.
func Load() (*Store, error) {
	data := DataDir()
	if err := os.MkdirAll(data, 0o755); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(data, "config.json"), data: data, cfg: defaults(data)}
	if b, err := os.ReadFile(s.path); err == nil {
		if err := json.Unmarshal(b, &s.cfg); err != nil {
			return nil, errors.New("config.json: " + err.Error())
		}
	}
	env := func(k string, dst *string) {
		if v := os.Getenv(k); v != "" {
			*dst = v
		}
	}
	env("ORBIQ_LISTEN", &s.cfg.Listen)
	env("ORBIQ_URL", &s.cfg.EngineURL)
	env("ORBIQ_ENGINE_DIR", &s.cfg.EngineDir)
	env("ORBIQ_MODEL_DIR", &s.cfg.ModelDir)
	env("ORBIQ_MODEL", &s.cfg.Model)
	env("ORBIQ_QUANT", &s.cfg.Quant)
	env("ORBIQ_MCP_BASE_PATH", &s.cfg.OutputDir)
	env("ORBIQ_MCP_OUTPUT_MODE", &s.cfg.OutputMode)
	if v, err := strconv.Atoi(os.Getenv("ORBIQ_ENGINE_PORT")); err == nil && v > 0 {
		s.cfg.EnginePort = v
	}
	return s, nil
}

// Get returns the effective configuration: model, repo and quant are resolved
// against the model catalog, so callers never see empty values for them.
func (s *Store) Get() Config {
	s.mu.RLock()
	c := s.cfg
	s.mu.RUnlock()
	if !models.Known(c.Model) {
		c.Model = models.Default
	}
	spec := models.Get(c.Model)
	if c.ModelRepo == "" {
		c.ModelRepo = spec.Repo
	}
	if c.Quant == "" {
		c.Quant = spec.DefaultQuant
	}
	return c
}

// Spec is the catalog entry of the configured model.
func (s *Store) Spec() models.Spec { return models.Get(s.Get().Model) }

func (s *Store) DataDir() string { return s.data }

// Update applies fn and persists the result.
func (s *Store) Update(fn func(*Config)) (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.cfg.Model
	fn(&s.cfg)
	if s.cfg.Model != prev {
		// Repo, quant and directory belong to the previous model.
		s.cfg.ModelRepo, s.cfg.Quant, s.cfg.ModelDir = "", "", ""
	}
	b, _ := json.MarshalIndent(s.cfg, "", "  ")
	if err := os.WriteFile(s.path, b, 0o644); err != nil {
		return s.cfg, err
	}
	return s.cfg, nil
}

// ModelDir returns the effective model bundle directory.
func (s *Store) ModelDir() string {
	c := s.Get()
	if c.ModelDir != "" {
		return c.ModelDir
	}
	return filepath.Join(s.data, "models", s.Spec().DirName())
}

func (s *Store) Sub(parts ...string) string {
	p := filepath.Join(append([]string{s.data}, parts...)...)
	_ = os.MkdirAll(p, 0o755)
	return p
}
