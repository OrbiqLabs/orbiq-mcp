// Package models is the catalog of speech models orbiq-mcp knows how to install and serve.
// Everything model-specific (names, Hugging Face repo, file layout, quants, capabilities)
// lives here so the daemon, MCP tools and UI stay model-agnostic.
package models

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Quant is one downloadable precision of a model.
type Quant struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	GB    float64 `json:"gb"` // approximate download size (weights + companions)
}

// ParamSpec describes one sampling knob exposed by a model's inference API.
type ParamSpec struct {
	Key             string   `json:"key"`
	Label           string   `json:"label"`
	Min             float64  `json:"min"`
	Max             float64  `json:"max"`
	Step            float64  `json:"step"`
	Default         float64  `json:"default"`
	Digits          int      `json:"digits"`
	RecommendedMin  float64  `json:"recommended_min"`
	RecommendedMax  float64  `json:"recommended_max"`
	LeftLabel       string   `json:"left_label,omitempty"`
	RightLabel      string   `json:"right_label,omitempty"`
	Summary         string   `json:"summary"`
	EngineNote      string   `json:"engine_note"`
	CautionLow      *float64 `json:"caution_low,omitempty"`
	CautionLowText  string   `json:"caution_low_text,omitempty"`
	CautionHigh     *float64 `json:"caution_high,omitempty"`
	CautionHighText string   `json:"caution_high_text,omitempty"`
}

// SamplingSpec is the model's sampling parameter schema and seed contract.
type SamplingSpec struct {
	Params   []ParamSpec `json:"params"`
	SeedMin  uint64      `json:"seed_min"`
	SeedNote string      `json:"seed_note"`
}

func floatPtr(v float64) *float64 { return &v }

// Spec describes a model family served by orbiq-engine.
type Spec struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Vendor       string       `json:"vendor"`
	Summary      string       `json:"summary"`
	Params       string       `json:"params"`
	Languages    string       `json:"languages"`
	Features     []string     `json:"features"` // audio_tags | voice_clone | dialogue
	SampleRate   int          `json:"sample_rate"`
	Repo         string       `json:"repo"`
	DefaultQuant string       `json:"default_quant"`
	Quants       []Quant      `json:"quants"`
	Sampling     SamplingSpec `json:"sampling"`

	dir        string   // default directory name under <data>/models
	weights    string   // weights file name; %s is the quant id
	companions []string // files besides the weights that must be present
}

var catalog = []Spec{
	{
		ID:           "drama-3",
		Name:         "Drama-3",
		Vendor:       "Fish Audio",
		Summary:      "Expressive multilingual TTS with inline audio tags and zero-shot cloning.",
		Params:       "35.9B MoE",
		Languages:    "80+ (best: English, Chinese, Japanese, Korean, Vietnamese, Spanish, French, German)",
		Features:     []string{"audio_tags", "voice_clone", "dialogue"},
		SampleRate:   44100,
		Repo:         "OrbiqProject/drama-3-OMOE",
		DefaultQuant: "OQ2_M",
		Quants:       []Quant{{ID: "OQ2_M", Label: "2-bit mixed", GB: 12}},
		Sampling: SamplingSpec{
			SeedMin:  1,
			SeedNote: "Reproducible GPU RNG for both semantic and acoustic streams. Same voice, text, params, and seed produce identical takes. Engine maps 0 to 42; use >= 1.",
			Params: []ParamSpec{
				{
					Key:             "temperature",
					Label:           "Temperature",
					Min:             0.05,
					Max:             1.20,
					Step:            0.05,
					Default:         0.70,
					Digits:          2,
					RecommendedMin:  0.50,
					RecommendedMax:  0.85,
					LeftLabel:       "Steady",
					RightLabel:      "Expressive",
					Summary:         "Controls randomness and vocal expressiveness across both the semantic prosody head and the 13-layer acoustic codebook predictor (MTP).",
					EngineNote:      "Scales both the Semantic LM head and the 13-layer Codebook-MTP predictor. C API default is 0.7; Orbiq benchmarks use 0.5 for crisp, stable reads.",
					CautionLow:      floatPtr(0.15),
					CautionLowText:  "Near-greedy decoding on Drama-3 risks silence loops and flat delivery.",
					CautionHigh:     floatPtr(1.05),
					CautionHighText: "Above 1.0 on 2-bit OQ2_M increases audio artifacts and pronunciation drift.",
				},
				{
					Key:            "top_p",
					Label:          "Top-p",
					Min:            0.10,
					Max:            1.00,
					Step:           0.05,
					Default:        0.80,
					Digits:         2,
					RecommendedMin: 0.70,
					RecommendedMax: 0.90,
					LeftLabel:      "Focused",
					RightLabel:     "Diverse",
					Summary:        "Nucleus sampling cutoff: keeps only the smallest set of audio tokens whose cumulative probability reaches top_p.",
					EngineNote:     "Applied to both semantic tokens and residual MTP codebooks. Set to 1.0 to disable nucleus truncation.",
					CautionLow:     floatPtr(0.35),
					CautionLowText: "Very narrow nucleus reduces vocal naturalness and can cause repetitive cadence.",
				},
				{
					Key:            "top_k",
					Label:          "Top-k",
					Min:            1,
					Max:            256,
					Step:           1,
					Default:        30,
					Digits:         0,
					RecommendedMin: 20,
					RecommendedMax: 60,
					LeftLabel:      "Strict",
					RightLabel:     "Open",
					Summary:        "Caps each sampling step to the k highest-probability semantic and acoustic tokens.",
					EngineNote:     "Orbiq's CUDA kernel runs exact GPU bitonic Top-K up to 256 across both semantic and residual codebook steps.",
					CautionLow:     floatPtr(1),
					CautionLowText: "top_k = 1 forces greedy argmax (same silence-loop risk as temperature = 0).",
				},
				{
					Key:             "repetition_penalty",
					Label:           "Repetition penalty",
					Min:             1.00,
					Max:             1.35,
					Step:            0.01,
					Default:         1.10,
					Digits:          2,
					RecommendedMin:  1.05,
					RecommendedMax:  1.15,
					LeftLabel:       "Off (1.0)",
					RightLabel:      "Strong",
					Summary:         "Penalizes recently generated semantic audio tokens to prevent loops and stuttering.",
					EngineNote:      "Applied only to semantic tokens over a 32-frame (~1.5 s) window (EOS exempt; not applied to residual MTP codebooks). 1.0 disables it. Orbiq also runs automatic RAS (16-frame window).",
					CautionHigh:     floatPtr(1.25),
					CautionHighText: "High penalty can clip held vowels or cause rushed, choppy syllables.",
				},
			},
		},
		dir:        "drama-3-OMOE",
		weights:    "drama-3-%s.omoe",
		companions: []string{"codec.pth", "tokenizer.json", "config.json"},
	},
}

// Default is the model used when none is configured.
const Default = "drama-3"

// All returns the catalog.
func All() []Spec { return append([]Spec(nil), catalog...) }

// Get looks a model up by id, falling back to the default.
func Get(id string) Spec {
	for _, s := range catalog {
		if s.ID == id {
			return s
		}
	}
	return catalog[0]
}

// Known reports whether id is in the catalog.
func Known(id string) bool {
	for _, s := range catalog {
		if s.ID == id {
			return true
		}
	}
	return false
}

// DirName is the managed directory name under <data>/models.
func (s Spec) DirName() string { return s.dir }

// WeightsFile is the weights file for quant.
func (s Spec) WeightsFile(quant string) string { return fmt.Sprintf(s.weights, quant) }

// Label is a display name including the quant, e.g. "Drama-3 · OQ2_M".
func (s Spec) Label(quant string) string {
	if quant == "" {
		return s.Name
	}
	return s.Name + " · " + quant
}

// LabelOf turns a "<model id>:<quant>" reference (as stored on history items) into a display label.
func LabelOf(ref string) string {
	if ref == "" {
		return ""
	}
	id, quant, _ := strings.Cut(ref, ":")
	if !Known(id) {
		return ref
	}
	return Get(id).Label(quant)
}

// QuantGB is the approximate download size of quant (0 if unknown).
func (s Spec) QuantGB(quant string) float64 {
	for _, q := range s.Quants {
		if q.ID == quant {
			return q.GB
		}
	}
	return 0
}

// Ready reports whether dir holds the quant's weights and every companion file.
func (s Spec) Ready(dir, quant string) bool {
	for _, f := range append([]string{s.WeightsFile(quant)}, s.companions...) {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			return false
		}
	}
	return true
}
