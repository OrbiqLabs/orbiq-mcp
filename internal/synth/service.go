package synth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"github.com/OrbiqLabs/orbiq-mcp/internal/engine"
	"github.com/OrbiqLabs/orbiq-mcp/internal/events"
	"github.com/OrbiqLabs/orbiq-mcp/internal/store"
	"github.com/OrbiqLabs/orbiq-mcp/internal/wav"
)

const (
	sentenceGap         = 0.16 // seconds between chunks of one speaker
	speakerGap          = 0.28 // seconds between dialogue turns
	maxChars            = 10000
	engineRefCacheSlots = 4 // orbiq-engine v0.2.0 keeps 4 voices hot in LRU RefPrefixCache
)

// Block is one speaker turn in the editor.
type Block struct {
	VoiceID string `json:"voice_id"`
	Text    string `json:"text"`
}

// Request is a generation job.
type Request struct {
	Blocks      []Block             `json:"blocks"`
	Params      engine.SpeechParams `json:"params"`
	RandomSeed  bool                `json:"random_seed"`
	Source      string              `json:"source"`
	ClientJobID string              `json:"client_job_id,omitempty"`
}

// JobUpdate is published on the bus as "job".
type JobUpdate struct {
	JobID       string      `json:"job_id"`
	ClientJobID string      `json:"client_job_id,omitempty"`
	State       string      `json:"state"` // queued | running | done | error | cancelled
	Position    int         `json:"position,omitempty"`
	Done        int         `json:"done"`
	Total       int         `json:"total"`
	Error       string      `json:"error,omitempty"`
	Item        *store.Item `json:"item,omitempty"`
}

type pendingJob struct {
	id       string
	clientID string
}

type job struct {
	id     string
	ctx    context.Context
	req    Request
	result chan jobResult
}

type jobResult struct {
	item store.Item
	err  error
}

// Service serialises GPU work: one engine call at a time, FIFO.
type Service struct {
	Voices  *store.Voices
	History *store.History
	Sup     *engine.Supervisor
	Bus     *events.Bus
	// Model reports the "<model id>:<quant>" in use; recorded on every history item.
	Model func() string
	// NativeLongForm reports whether the engine handles long-form synthesis natively
	// and keeps a 4-voice LRU reference cache (nil defaults to true).
	NativeLongForm func() bool

	queue   chan *job
	mu      sync.Mutex
	pending []pendingJob
	warm    string // voice whose reference the engine encoded last
}

func (s *Service) nativeLongForm() bool {
	if s.NativeLongForm == nil {
		return true
	}
	return s.NativeLongForm()
}

func (s *Service) modelID() string {
	if s.Model == nil {
		return ""
	}
	return s.Model()
}

func (s *Service) warmVoice() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.warm
}

func (s *Service) setWarmVoice(id string) {
	s.mu.Lock()
	s.warm = id
	s.mu.Unlock()
}

// voiceOrder lists distinct voices in first-appearance order, with the warm voice moved first.
func voiceOrder[T any](items []T, key func(T) string, warm string) []string {
	seen := map[string]bool{}
	var out []string
	for _, it := range items {
		if k := key(it); !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	for i, k := range out {
		if k == warm && i > 0 {
			copy(out[1:i+1], out[:i])
			out[0] = warm
			break
		}
	}
	return out
}

func NewService(v *store.Voices, h *store.History, sup *engine.Supervisor, bus *events.Bus) *Service {
	s := &Service{Voices: v, History: h, Sup: sup, Bus: bus, queue: make(chan *job, 256)}
	go s.worker()
	return s
}

func (s *Service) publish(u JobUpdate) { s.Bus.Publish("job", u) }

// Validate resolves voices and checks limits before queueing.
func (s *Service) Validate(r *Request) error {
	if len(r.Blocks) == 0 {
		return errors.New("nothing to synthesise")
	}
	total := 0
	for i := range r.Blocks {
		b := &r.Blocks[i]
		b.Text = strings.TrimSpace(b.Text)
		if b.Text == "" {
			return fmt.Errorf("block %d is empty", i+1)
		}
		total += len([]rune(b.Text))
		if b.VoiceID == "" {
			return fmt.Errorf("block %d has no voice", i+1)
		}
		if _, err := s.Voices.Get(b.VoiceID); err != nil {
			return fmt.Errorf("voice %q not found", b.VoiceID)
		}
	}
	if total > maxChars {
		return fmt.Errorf("text is %d characters; the limit is %d", total, maxChars)
	}
	p := &r.Params
	d := engine.DefaultParams()
	if p.Temperature <= 0 {
		p.Temperature = d.Temperature
	}
	if p.TopP <= 0 || p.TopP > 1 {
		p.TopP = d.TopP
	}
	if p.TopK <= 0 {
		p.TopK = d.TopK
	}
	if p.RepetitionPenalty <= 0 {
		p.RepetitionPenalty = d.RepetitionPenalty
	}
	if r.RandomSeed {
		p.Seed = rand.Uint64N(1 << 31)
	}
	return nil
}

// Generate queues the request and blocks until it finishes or ctx ends.
func (s *Service) Generate(ctx context.Context, r Request) (store.Item, string, error) {
	if err := s.Validate(&r); err != nil {
		return store.Item{}, "", err
	}
	if !s.Sup.Ready() {
		return store.Item{}, "", errors.New("engine is not running yet; open the Engine page or wait for it to finish loading")
	}
	j := &job{id: store.NewID("job"), ctx: ctx, req: r, result: make(chan jobResult, 1)}
	s.mu.Lock()
	s.pending = append(s.pending, pendingJob{id: j.id, clientID: r.ClientJobID})
	pos := len(s.pending)
	s.mu.Unlock()
	s.publish(JobUpdate{JobID: j.id, ClientJobID: r.ClientJobID, State: "queued", Position: pos})
	select {
	case s.queue <- j:
	default:
		s.dequeue(j.id)
		return store.Item{}, j.id, errors.New("queue is full")
	}
	select {
	case res := <-j.result:
		return res.item, j.id, res.err
	case <-ctx.Done():
		return store.Item{}, j.id, ctx.Err()
	}
}

func (s *Service) dequeue(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, p := range s.pending {
		if p.id == id {
			s.pending = append(s.pending[:i], s.pending[i+1:]...)
			break
		}
	}
	for i, p := range s.pending {
		s.publish(JobUpdate{JobID: p.id, ClientJobID: p.clientID, State: "queued", Position: i + 1})
	}
}

// QueueLength is the number of jobs waiting or running.
func (s *Service) QueueLength() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.pending)
}

func (s *Service) worker() {
	for j := range s.queue {
		if j.ctx.Err() != nil {
			s.dequeue(j.id)
			s.publish(JobUpdate{JobID: j.id, ClientJobID: j.req.ClientJobID, State: "cancelled"})
			continue
		}
		item, err := s.run(j)
		s.dequeue(j.id)
		switch {
		case err == nil:
			s.publish(JobUpdate{JobID: j.id, ClientJobID: j.req.ClientJobID, State: "done", Item: &item})
			s.Bus.Publish("history", map[string]string{"added": item.ID})
		case j.ctx.Err() != nil:
			s.publish(JobUpdate{JobID: j.id, ClientJobID: j.req.ClientJobID, State: "cancelled"})
		default:
			s.publish(JobUpdate{JobID: j.id, ClientJobID: j.req.ClientJobID, State: "error", Error: err.Error()})
		}
		j.result <- jobResult{item, err}
	}
}

func (s *Service) run(j *job) (store.Item, error) {
	client := s.Sup.Client()
	if client == nil || !s.Sup.Ready() {
		return store.Item{}, errors.New("engine is not running")
	}
	type plan struct {
		voice  store.Voice
		ref    []byte
		chunks []string
		text   string
	}
	native := s.nativeLongForm()
	var plans []plan
	total := 0
	distinct := make(map[string]struct{}, len(j.req.Blocks))
	for _, b := range j.req.Blocks {
		v, err := s.Voices.Get(b.VoiceID)
		if err != nil {
			return store.Item{}, err
		}
		ref, err := s.Voices.RefWav(v.ID)
		if err != nil {
			return store.Item{}, fmt.Errorf("voice %s: %w", v.Name, err)
		}
		var c []string
		if native && !HasCJK(b.Text) {
			// Delegate VI/EN/Latin long-form chunking, rolling [Reference 2] prosody, and DecodeGuard to v0.2.0.
			c = []string{b.Text}
		} else {
			c = Chunk(b.Text)
		}
		total += len(c)
		distinct[v.ID] = struct{}{}
		plans = append(plans, plan{voice: v, ref: ref, chunks: c, text: b.Text})
	}
	start := time.Now()
	done := 0
	var rtfSum float64
	s.publish(JobUpdate{JobID: j.id, ClientJobID: j.req.ClientJobID, State: "running", Done: 0, Total: total})

	// On v0.2.0+, keep natural script turn order whenever <= 4 distinct voices stay hot in the
	// 4-slot LRU RefPrefixCache; otherwise group by voice (starting with the warm one) to avoid evictions.
	order := make([]int, 0, len(plans))
	if native && len(distinct) <= engineRefCacheSlots {
		for i := range plans {
			order = append(order, i)
		}
	} else {
		for _, vid := range voiceOrder(plans, func(p plan) string { return p.voice.ID }, s.warmVoice()) {
			for i, p := range plans {
				if p.voice.ID == vid {
					order = append(order, i)
				}
			}
		}
	}

	parts := make([][]wav.Audio, len(plans))
	for i, p := range plans {
		parts[i] = make([]wav.Audio, len(p.chunks))
	}
	for _, i := range order {
		p := plans[i]
		for k, c := range p.chunks {
			a, tel, err := client.Speech(j.ctx, c, p.ref, p.voice.RefText, j.req.Params, 0)
			if err != nil {
				return store.Item{}, err
			}
			s.setWarmVoice(p.voice.ID)
			if a.Rate != wav.EngineRate {
				a = wav.Resample(a, wav.EngineRate)
			}
			slog.Debug("chunk", "voice", p.voice.Name, "chars", len(c), "audio_s", a.Duration(),
				"prefill_ms", tel.PrefillMs, "decode_ms", tel.DecodeMs, "wall_ms", tel.WallMs)
			parts[i][k] = a
			rtfSum += tel.RTF
			done++
			s.publish(JobUpdate{JobID: j.id, ClientJobID: j.req.ClientJobID, State: "running", Done: done, Total: total})
		}
	}
	turns := make([]wav.Audio, len(plans))
	for i := range plans {
		turns[i] = wav.Concat(parts[i], sentenceGap)
	}
	out := wav.Concat(turns, speakerGap)
	segs := make([]store.Segment, len(plans))
	chars := 0
	for i, p := range plans {
		segs[i] = store.Segment{VoiceID: p.voice.ID, VoiceName: p.voice.Name, Text: p.text}
		chars += len([]rune(p.text))
	}
	kind := "tts"
	if len(plans) > 1 {
		kind = "dialogue"
	}
	src := j.req.Source
	if src == "" {
		src = "api"
	}
	item := store.Item{
		Kind:     kind,
		Source:   src,
		Model:    s.modelID(),
		Segments: segs,
		Params:   j.req.Params,
		Duration: out.Duration(),
		WallMs:   float64(time.Since(start).Milliseconds()),
		RTF:      rtfSum / float64(max(done, 1)),
		Chars:    chars,
		Peaks:    wav.Peaks(out, 160),
	}
	return s.History.Add(item, wav.Encode(out))
}
