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

func TestDrama3SamplingSpec(t *testing.T) {
	s := Get(Default)
	sp := s.Sampling
	if sp.SeedMin != 1 {
		t.Fatalf("SeedMin = %d, want 1", sp.SeedMin)
	}
	if sp.SeedNote == "" {
		t.Fatal("SeedNote must not be empty")
	}
	wantKeys := []string{"temperature", "top_p", "top_k", "repetition_penalty"}
	if len(sp.Params) != len(wantKeys) {
		t.Fatalf("len(Params) = %d, want %d", len(sp.Params), len(wantKeys))
	}
	byKey := map[string]ParamSpec{}
	for i, p := range sp.Params {
		if p.Key != wantKeys[i] {
			t.Errorf("Params[%d].Key = %q, want %q", i, p.Key, wantKeys[i])
		}
		if p.Step <= 0 {
			t.Errorf("%s: Step = %v, want > 0", p.Key, p.Step)
		}
		if !(p.Min <= p.RecommendedMin && p.RecommendedMin <= p.Default && p.Default <= p.RecommendedMax && p.RecommendedMax <= p.Max) {
			t.Errorf("%s: invalid ordering min=%v recMin=%v def=%v recMax=%v max=%v",
				p.Key, p.Min, p.RecommendedMin, p.Default, p.RecommendedMax, p.Max)
		}
		if p.Summary == "" || p.EngineNote == "" {
			t.Errorf("%s: Summary and EngineNote must be populated", p.Key)
		}
		byKey[p.Key] = p
	}

	temp := byKey["temperature"]
	if temp.Min != 0.05 || temp.Max != 1.2 || temp.Default != 0.7 || temp.RecommendedMin != 0.5 || temp.RecommendedMax != 0.85 {
		t.Errorf("temperature bounds mismatch: %+v", temp)
	}
	if temp.CautionLow == nil || *temp.CautionLow != 0.15 || temp.CautionHigh == nil || *temp.CautionHigh != 1.05 {
		t.Errorf("temperature caution thresholds mismatch: low=%v high=%v", temp.CautionLow, temp.CautionHigh)
	}

	topP := byKey["top_p"]
	if topP.Min != 0.1 || topP.Max != 1.0 || topP.Default != 0.8 || topP.RecommendedMin != 0.7 || topP.RecommendedMax != 0.9 {
		t.Errorf("top_p bounds mismatch: %+v", topP)
	}
	if topP.CautionLow == nil || *topP.CautionLow != 0.35 {
		t.Errorf("top_p caution_low mismatch: %v", topP.CautionLow)
	}

	topK := byKey["top_k"]
	if topK.Min != 1 || topK.Max != 256 || topK.Step != 1 || topK.Digits != 0 || topK.Default != 30 || topK.RecommendedMin != 20 || topK.RecommendedMax != 60 {
		t.Errorf("top_k bounds mismatch: %+v", topK)
	}
	if topK.CautionLow == nil || *topK.CautionLow != 1 {
		t.Errorf("top_k caution_low mismatch: %v", topK.CautionLow)
	}

	rep := byKey["repetition_penalty"]
	if rep.Min != 1.0 || rep.Max != 1.35 || rep.Default != 1.1 || rep.RecommendedMin != 1.05 || rep.RecommendedMax != 1.15 {
		t.Errorf("repetition_penalty bounds mismatch: %+v", rep)
	}
	if rep.CautionHigh == nil || *rep.CautionHigh != 1.25 {
		t.Errorf("repetition_penalty caution_high mismatch: %v", rep.CautionHigh)
	}
}
