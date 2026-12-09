package app

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/OrbiqLabs/orbiq-mcp/internal/config"
	"github.com/OrbiqLabs/orbiq-mcp/internal/engine"
)

func makeDummyEngine(t *testing.T, root, tag string, mod time.Time) string {
	t.Helper()
	dir := filepath.Join(root, tag)
	bin := engine.ServerBinary(dir)
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("dummy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !mod.IsZero() {
		if err := os.Chtimes(bin, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestEngineDirPrefersHighestSemver(t *testing.T) {
	home := t.TempDir()
	t.Setenv("ORBIQ_HOME", home)
	t.Setenv("ORBIQ_URL", "")
	t.Setenv("ORBIQ_ENGINE_DIR", "")
	t.Setenv("ORBIQ_CLIENT_CHUNK", "")

	a, err := New()
	if err != nil {
		t.Fatalf("New(): %v", err)
	}
	engineRoot := filepath.Join(home, "engine")
	now := time.Now()
	makeDummyEngine(t, engineRoot, "v0.2.0", now.Add(-2*time.Hour))
	makeDummyEngine(t, engineRoot, "v0.1.0", now)
	makeDummyEngine(t, engineRoot, "v0.1.1", now.Add(-1*time.Hour))

	gotDir := a.EngineDir()
	wantDir := filepath.Join(engineRoot, "v0.2.0")
	if gotDir != wantDir {
		t.Fatalf("EngineDir() = %q, want %q", gotDir, wantDir)
	}
	if got := a.EngineVersion(); got != "v0.2.0" {
		t.Fatalf("EngineVersion() = %q, want %q", got, "v0.2.0")
	}
	if got := a.Readiness().EngineVersion; got != "v0.2.0" {
		t.Fatalf("Readiness().EngineVersion = %q, want %q", got, "v0.2.0")
	}
	if !a.EngineSupportsNativeLongForm() {
		t.Fatal("EngineSupportsNativeLongForm() = false, want true for v0.2.0")
	}

	t.Setenv("ORBIQ_CLIENT_CHUNK", "1")
	if a.EngineSupportsNativeLongForm() {
		t.Fatal("EngineSupportsNativeLongForm() = true with ORBIQ_CLIENT_CHUNK=1, want false")
	}
}

func TestLegacyAndExternalEngineLongFormSupport(t *testing.T) {
	t.Run("legacy v0.1.0 disables native long-form", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("ORBIQ_HOME", home)
		t.Setenv("ORBIQ_URL", "")
		t.Setenv("ORBIQ_ENGINE_DIR", "")
		t.Setenv("ORBIQ_CLIENT_CHUNK", "")

		a, err := New()
		if err != nil {
			t.Fatal(err)
		}
		makeDummyEngine(t, filepath.Join(home, "engine"), "v0.1.0", time.Now())

		if got := a.EngineVersion(); got != "v0.1.0" {
			t.Fatalf("EngineVersion() = %q, want v0.1.0", got)
		}
		if a.EngineSupportsNativeLongForm() {
			t.Fatal("EngineSupportsNativeLongForm() = true for legacy v0.1.0, want false")
		}
	})

	t.Run("external ORBIQ_URL leaves version empty and enables native long-form", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("ORBIQ_HOME", home)
		t.Setenv("ORBIQ_URL", "http://127.0.0.1:19999")
		t.Setenv("ORBIQ_ENGINE_DIR", "")
		t.Setenv("ORBIQ_CLIENT_CHUNK", "")

		a, err := New()
		if err != nil {
			t.Fatal(err)
		}
		if got := a.EngineVersion(); got != "" {
			t.Fatalf("EngineVersion() = %q, want empty for external", got)
		}
		if !a.EngineSupportsNativeLongForm() {
			t.Fatal("EngineSupportsNativeLongForm() = false for external, want true")
		}
	})

	t.Run("custom ORBIQ_ENGINE_DIR leaves version empty and enables native long-form", func(t *testing.T) {
		home := t.TempDir()
		custom := filepath.Join(t.TempDir(), "custom-engine")
		t.Setenv("ORBIQ_HOME", home)
		t.Setenv("ORBIQ_URL", "")
		t.Setenv("ORBIQ_ENGINE_DIR", custom)
		t.Setenv("ORBIQ_CLIENT_CHUNK", "")

		a, err := New()
		if err != nil {
			t.Fatal(err)
		}
		if got := a.EngineVersion(); got != "" {
			t.Fatalf("EngineVersion() = %q, want empty for custom dir", got)
		}
		if !a.EngineSupportsNativeLongForm() {
			t.Fatal("EngineSupportsNativeLongForm() = false for custom dir, want true")
		}
	})
}

func TestRunSetupUpgradeClearsPinnedTagAndStopsOldEngine(t *testing.T) {
	home := t.TempDir()
	t.Setenv("ORBIQ_HOME", home)
	t.Setenv("ORBIQ_URL", "")
	t.Setenv("ORBIQ_ENGINE_DIR", "")
	t.Setenv("ORBIQ_CLIENT_CHUNK", "")

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","abi_version":1}`))
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	t.Setenv("ORBIQ_ENGINE_PORT", strconv.Itoa(port))

	a, err := New()
	if err != nil {
		t.Fatal(err)
	}

	// Pin engine_tag to v0.1.0 and install v0.1.0 on disk.
	if _, err := a.Cfg.Update(func(c *config.Config) {
		c.EngineTag = "v0.1.0"
	}); err != nil {
		t.Fatal(err)
	}
	v1Dir := makeDummyEngine(t, filepath.Join(home, "engine"), "v0.1.0", time.Now())

	// Mark presets and model ready so setupSteps does not hit HuggingFace.
	if err := os.MkdirAll(filepath.Join(home, "voices"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "voices", ".presets"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	modelDir := a.Cfg.ModelDir()
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		t.Fatal(err)
	}
	spec := a.Cfg.Spec()
	files := append([]string{spec.WeightsFile(a.Cfg.Get().Quant)}, "codec.pth", "tokenizer.json", "config.json")
	for _, f := range files {
		fp := filepath.Join(modelDir, f)
		if err := os.MkdirAll(filepath.Dir(fp), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fp, []byte("ok"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Adopt the unmanaged server on port as v0.1.0.
	if err := a.Sup.Start(engine.LaunchSpec{Binary: engine.ServerBinary(v1Dir), Port: port}); err != nil {
		t.Fatal(err)
	}

	var gotTag string
	origInstall := installEngine
	installEngine = func(ctx context.Context, repo, tag, root string, progress engine.ProgressFunc) (string, string, error) {
		gotTag = tag
		d := makeDummyEngine(t, root, "v0.2.0", time.Now())
		return d, "v0.2.0", nil
	}
	t.Cleanup(func() { installEngine = origInstall })

	// Upgrading while an unmanaged listener holds the port must:
	// 1. Query latest release (tag == "") instead of stale pinned EngineTag.
	// 2. Clear EngineTag to "" so EngineDir resolves to v0.2.0.
	// 3. Fail StopAndWait with an actionable "unmanaged" port error instead of silently adopting v0.1.0.
	err = a.setupSteps(context.Background(), SetupOptions{UpgradeEngine: true})
	if err == nil {
		t.Fatal("expected unmanaged port error during upgrade")
	}
	if !strings.Contains(err.Error(), "unmanaged") {
		t.Fatalf("setupSteps error = %q, want mention of unmanaged", err.Error())
	}
	if gotTag != "" {
		t.Fatalf("installEngine received tag = %q, want empty string for upgrade", gotTag)
	}
	if a.Cfg.Get().EngineTag != "" {
		t.Fatalf("EngineTag = %q after upgrade, want cleared", a.Cfg.Get().EngineTag)
	}
	if a.EngineVersion() != "v0.2.0" {
		t.Fatalf("EngineVersion() = %q after upgrade, want v0.2.0", a.EngineVersion())
	}
}
