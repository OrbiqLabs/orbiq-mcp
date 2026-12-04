// Package store persists voices and generation history as plain files under the data dir.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/OrbiqLabs/orbiq-mcp/internal/engine"
)

var ErrNotFound = errors.New("not found")

func NewID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ---------------------------------------------------------------- voices

type Voice struct {
	ID          string    `json:"voice_id"`
	Name        string    `json:"name"`
	Language    string    `json:"language"`
	Description string    `json:"description"`
	Tags        []string  `json:"tags"`
	RefText     string    `json:"ref_text"`
	Duration    float64   `json:"duration"`
	Preset      bool      `json:"preset"`
	Peaks       []float32 `json:"peaks,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type Voices struct {
	mu   sync.RWMutex
	dir  string
	byID map[string]*Voice
}

func OpenVoices(dir string) (*Voices, error) {
	v := &Voices{dir: dir, byID: map[string]*Voice{}}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name(), "voice.json"))
		if err != nil {
			continue
		}
		var x Voice
		if json.Unmarshal(b, &x) == nil && x.ID == e.Name() {
			v.byID[x.ID] = &x
		}
	}
	return v, nil
}

// List returns voices matching search (name/description/language/tags), sorted.
func (v *Voices) List(search, sortBy, dir string) []Voice {
	v.mu.RLock()
	defer v.mu.RUnlock()
	q := strings.ToLower(strings.TrimSpace(search))
	out := make([]Voice, 0, len(v.byID))
	for _, x := range v.byID {
		if q != "" {
			hay := strings.ToLower(x.Name + " " + x.Description + " " + x.Language + " " + strings.Join(x.Tags, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, *x)
	}
	sort.Slice(out, func(i, j int) bool {
		less := false
		if sortBy == "created_at" {
			less = out[i].CreatedAt.Before(out[j].CreatedAt)
		} else {
			less = strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		}
		if dir == "desc" {
			return !less
		}
		return less
	})
	return out
}

func (v *Voices) Get(id string) (Voice, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if x, ok := v.byID[id]; ok {
		return *x, nil
	}
	return Voice{}, ErrNotFound
}

// FindByName matches case-insensitively, exact first, then prefix.
func (v *Voices) FindByName(name string) (Voice, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	n := strings.ToLower(strings.TrimSpace(name))
	var prefix *Voice
	for _, x := range v.byID {
		ln := strings.ToLower(x.Name)
		if ln == n {
			return *x, nil
		}
		if prefix == nil && strings.HasPrefix(ln, n) {
			prefix = x
		}
	}
	if prefix != nil {
		return *prefix, nil
	}
	return Voice{}, ErrNotFound
}

func (v *Voices) RefPath(id string) string { return filepath.Join(v.dir, id, "ref.wav") }

func (v *Voices) RefWav(id string) ([]byte, error) { return os.ReadFile(v.RefPath(id)) }

// Create stores a new voice from engine-native WAV bytes.
func (v *Voices) Create(x Voice, refWav []byte) (Voice, error) {
	if x.ID == "" {
		x.ID = NewID("v")
	}
	if x.CreatedAt.IsZero() {
		x.CreatedAt = time.Now().UTC()
	}
	if x.Tags == nil {
		x.Tags = []string{}
	}
	d := filepath.Join(v.dir, x.ID)
	if err := os.MkdirAll(d, 0o755); err != nil {
		return Voice{}, err
	}
	if err := os.WriteFile(filepath.Join(d, "ref.wav"), refWav, 0o644); err != nil {
		return Voice{}, err
	}
	if err := writeJSON(filepath.Join(d, "voice.json"), x); err != nil {
		return Voice{}, err
	}
	v.mu.Lock()
	v.byID[x.ID] = &x
	v.mu.Unlock()
	return x, nil
}

// Update edits metadata (name, description, language, tags, ref_text).
func (v *Voices) Update(id string, fn func(*Voice)) (Voice, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	x, ok := v.byID[id]
	if !ok {
		return Voice{}, ErrNotFound
	}
	c := *x
	fn(&c)
	c.ID = id
	if err := writeJSON(filepath.Join(v.dir, id, "voice.json"), c); err != nil {
		return Voice{}, err
	}
	*x = c
	return c, nil
}

func (v *Voices) Delete(id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, ok := v.byID[id]; !ok {
		return ErrNotFound
	}
	delete(v.byID, id)
	return os.RemoveAll(filepath.Join(v.dir, id))
}

func (v *Voices) Count() int {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return len(v.byID)
}

// ---------------------------------------------------------------- history

type Segment struct {
	VoiceID   string `json:"voice_id"`
	VoiceName string `json:"voice_name"`
	Text      string `json:"text"`
}

type Item struct {
	ID        string              `json:"id"`
	CreatedAt time.Time           `json:"created_at"`
	Kind      string              `json:"kind"`            // tts | dialogue
	Source    string              `json:"source"`          // playground | mcp | api
	Model     string              `json:"model,omitempty"` // "<model id>:<quant>" that rendered it
	Segments  []Segment           `json:"segments"`
	Params    engine.SpeechParams `json:"params"`
	Duration  float64             `json:"duration"`
	WallMs    float64             `json:"wall_ms"`
	RTF       float64             `json:"rtf"`
	Chars     int                 `json:"chars"`
	Peaks     []float32           `json:"peaks"`
}

// Title is a short human label (first segment text).
func (it Item) Title() string {
	if len(it.Segments) == 0 {
		return ""
	}
	t := it.Segments[0].Text
	if r := []rune(t); len(r) > 80 {
		t = string(r[:80]) + "…"
	}
	return t
}

type History struct {
	mu    sync.RWMutex
	dir   string
	items []*Item // newest first
}

func OpenHistory(dir string) (*History, error) {
	h := &History{dir: dir}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if filepath.Ext(e.Name()) != ".json" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var it Item
		if json.Unmarshal(b, &it) == nil && it.ID != "" {
			h.items = append(h.items, &it)
		}
	}
	sort.Slice(h.items, func(i, j int) bool { return h.items[i].CreatedAt.After(h.items[j].CreatedAt) })
	return h, nil
}

func (h *History) AudioPath(id string) string { return filepath.Join(h.dir, id+".wav") }

func (h *History) Add(it Item, wavBytes []byte) (Item, error) {
	if it.ID == "" {
		it.ID = NewID("h")
	}
	if it.CreatedAt.IsZero() {
		it.CreatedAt = time.Now().UTC()
	}
	if err := os.WriteFile(h.AudioPath(it.ID), wavBytes, 0o644); err != nil {
		return Item{}, err
	}
	if err := writeJSON(filepath.Join(h.dir, it.ID+".json"), it); err != nil {
		return Item{}, err
	}
	h.mu.Lock()
	h.items = append([]*Item{&it}, h.items...)
	h.mu.Unlock()
	return it, nil
}

func (h *History) List(search string, offset, limit int) ([]Item, int) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	q := strings.ToLower(strings.TrimSpace(search))
	var match []Item
	for _, it := range h.items {
		if q != "" {
			hay := ""
			for _, s := range it.Segments {
				hay += " " + s.Text + " " + s.VoiceName
			}
			if !strings.Contains(strings.ToLower(hay), q) {
				continue
			}
		}
		match = append(match, *it)
	}
	total := len(match)
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < total {
		end = offset + limit
	}
	return match[offset:end], total
}

func (h *History) Get(id string) (Item, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, it := range h.items {
		if it.ID == id {
			return *it, nil
		}
	}
	return Item{}, ErrNotFound
}

func (h *History) Delete(id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, it := range h.items {
		if it.ID == id {
			h.items = append(h.items[:i], h.items[i+1:]...)
			_ = os.Remove(h.AudioPath(id))
			return os.Remove(filepath.Join(h.dir, id+".json"))
		}
	}
	return ErrNotFound
}
