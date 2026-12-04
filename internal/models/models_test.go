package models

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGetFallsBackToDefault(t *testing.T) {
	if Get("nope").ID != Default {
		t.Fatal("unknown id should resolve to the default model")
	}
	if Known("nope") || !Known(Default) {
		t.Fatal("Known is wrong")
	}
}

func TestLabelOf(t *testing.T) {
	for ref, want := range map[string]string{
		"":              "",
		"drama-3:OQ2_M": "Drama-3 · OQ2_M",
		"drama-3":       "Drama-3",
		"future-x:Q4":   "future-x:Q4",
	} {
		if got := LabelOf(ref); got != want {
			t.Errorf("LabelOf(%q) = %q, want %q", ref, got, want)
		}
	}
}

func TestReady(t *testing.T) {
	s := Get(Default)
	dir := t.TempDir()
	if s.Ready(dir, s.DefaultQuant) {
		t.Fatal("empty dir reported ready")
	}
	for _, f := range append([]string{s.WeightsFile(s.DefaultQuant)}, s.companions...) {
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if !s.Ready(dir, s.DefaultQuant) {
		t.Fatal("complete dir not ready")
	}
	if s.Ready(dir, "OTHER") {
		t.Fatal("other quant reported ready")
	}
}
