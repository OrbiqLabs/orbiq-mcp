// Package config resolves the data directory and persisted settings.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

const (
	DefaultListen     = "127.0.0.1:7788"
	DefaultEnginePort = 7789
	DefaultModelRepo  = "OrbiqProject/drama-3-OMOE"
	DefaultQuant      = "OQ2_M"
	DefaultEngineRepo = "OrbiqLabs/orbiq-engine"
)

// Config is persisted to <data>/config.json. Environment variables override it.
type Config struct {
	Listen     string `json:"listen"`      // daemon address (UI + API + MCP over HTTP)
	EnginePort int    `json:"engine_port"` // supervised orbiq-server port
	EngineURL  string `json:"engine_url"`  // use an existing orbiq-server instead of supervising one
	EngineDir  string `json:"engine_dir"`  // directory holding bin/orbiq-server (empty = managed download)
	EngineTag  string `json:"engine_tag"`  // release tag of the managed engine ("" = latest)
	ModelDir   string `json:"model_dir"`   // model bundle directory (empty = <data>/models/drama-3-OMOE)
	ModelRepo  string `json:"model_repo"`
	Quant      string `json:"quant"`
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
		ModelRepo:  DefaultModelRepo,
		Quant:      DefaultQuant,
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
	env("ORBIQ_QUANT", &s.cfg.Quant)
	env("ORBIQ_MCP_BASE_PATH", &s.cfg.OutputDir)
	env("ORBIQ_MCP_OUTPUT_MODE", &s.cfg.OutputMode)
	if v, err := strconv.Atoi(os.Getenv("ORBIQ_ENGINE_PORT")); err == nil && v > 0 {
		s.cfg.EnginePort = v
	}
	return s, nil
}

func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *Store) DataDir() string { return s.data }

// Update applies fn and persists the result.
func (s *Store) Update(fn func(*Config)) (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.cfg)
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
	return filepath.Join(s.data, "models", "drama-3-OMOE")
}

func (s *Store) Sub(parts ...string) string {
	p := filepath.Join(append([]string{s.data}, parts...)...)
	_ = os.MkdirAll(p, 0o755)
	return p
}
