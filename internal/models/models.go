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

// Spec describes a model family served by orbiq-engine.
type Spec struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Vendor       string   `json:"vendor"`
	Summary      string   `json:"summary"`
	Params       string   `json:"params"`
	Languages    string   `json:"languages"`
	Features     []string `json:"features"` // audio_tags | voice_clone | dialogue
	SampleRate   int      `json:"sample_rate"`
	Repo         string   `json:"repo"`
	DefaultQuant string   `json:"default_quant"`
	Quants       []Quant  `json:"quants"`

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
		dir:          "drama-3-OMOE",
		weights:      "drama-3-%s.omoe",
		companions:   []string{"codec.pth", "tokenizer.json", "config.json"},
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
