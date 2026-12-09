package synth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OrbiqLabs/orbiq-mcp/internal/engine"
	"github.com/OrbiqLabs/orbiq-mcp/internal/events"
	"github.com/OrbiqLabs/orbiq-mcp/internal/store"
	"github.com/OrbiqLabs/orbiq-mcp/internal/wav"
)

func TestJobUpdateEchoesClientJobID(t *testing.T) {
	bus := events.NewBus()
	ch, unsub := bus.Subscribe()
	defer unsub()

	s := &Service{
		Bus: bus,
		pending: []pendingJob{
			{id: "job_1", clientID: "pg-1"},
			{id: "job_2", clientID: "pg-2"},
			{id: "job_3", clientID: ""},
		},
	}

	// Dequeue job_1: remaining pending jobs must re-emit queued updates carrying their own client_job_id.
	s.dequeue("job_1")

	var got []JobUpdate
	for i := 0; i < 2; i++ {
		ev := <-ch
		if ev.Type != "job" {
			t.Fatalf("event %d type = %q, want job", i, ev.Type)
		}
		got = append(got, ev.Data.(JobUpdate))
	}

	if got[0].JobID != "job_2" || got[0].ClientJobID != "pg-2" || got[0].Position != 1 {
		t.Fatalf("first re-queued update = %+v, want job_2 / pg-2 / pos 1", got[0])
	}
	if got[1].JobID != "job_3" || got[1].ClientJobID != "" || got[1].Position != 2 {
		t.Fatalf("second re-queued update = %+v, want job_3 / empty / pos 2", got[1])
	}

	b1, err := json.Marshal(got[0])
	if err != nil {
		t.Fatal(err)
	}
	var m1 map[string]any
	_ = json.Unmarshal(b1, &m1)
	if m1["client_job_id"] != "pg-2" {
		t.Fatalf("expected client_job_id in JSON, got %s", b1)
	}

	b2, err := json.Marshal(got[1])
	if err != nil {
		t.Fatal(err)
	}
	var m2 map[string]any
	_ = json.Unmarshal(b2, &m2)
	if _, ok := m2["client_job_id"]; ok {
		t.Fatalf("expected empty client_job_id omitted from JSON, got %s", b2)
	}
}

type speechCall struct {
	Input   string `json:"input"`
	RefText string `json:"ref_text"`
}

func newTestSynthHarness(t *testing.T) (*Service, *store.Voices, func() []speechCall, func()) {
	t.Helper()
	var mu sync.Mutex
	var calls []speechCall
	sampleWav := wav.Encode(wav.Audio{Rate: wav.EngineRate, Samples: []float32{0.1, -0.1, 0.05, -0.05}})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok","abi_version":1}`))
		case "/v1/audio/speech":
			var req speechCall
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			mu.Lock()
			calls = append(calls, req)
			mu.Unlock()
			w.Header().Set("Content-Type", "audio/wav")
			w.Header().Set("X-Orbiq-RTF", "3.4")
			_, _ = w.Write(sampleWav)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	tmp := t.TempDir()
	voices, err := store.OpenVoices(tmp + "/voices")
	if err != nil {
		t.Fatal(err)
	}
	history, err := store.OpenHistory(tmp + "/history")
	if err != nil {
		t.Fatal(err)
	}
	sup := engine.NewSupervisor(nil)
	sup.UseExternal(srv.URL)
	t.Cleanup(sup.Stop)

	deadline := time.Now().Add(3 * time.Second)
	for !sup.Ready() {
		if time.Now().After(deadline) {
			t.Fatal("supervisor did not become ready")
		}
		time.Sleep(10 * time.Millisecond)
	}

	svc := NewService(voices, history, sup, events.NewBus())
	readCalls := func() []speechCall {
		mu.Lock()
		defer mu.Unlock()
		return append([]speechCall(nil), calls...)
	}
	resetCalls := func() {
		mu.Lock()
		calls = nil
		mu.Unlock()
	}
	return svc, voices, readCalls, resetCalls
}

func seedVoice(t *testing.T, voices *store.Voices, id, name, refText string) {
	t.Helper()
	refWav := wav.Encode(wav.Audio{Rate: wav.EngineRate, Samples: make([]float32, 441)})
	if _, err := voices.Create(store.Voice{ID: id, Name: name, RefText: refText, Duration: 0.01}, refWav); err != nil {
		t.Fatal(err)
	}
}

func TestNativeLongFormRoutingAndCJKFallback(t *testing.T) {
	svc, voices, readCalls, resetCalls := newTestSynthHarness(t)
	seedVoice(t, voices, "v_vi", "Bao", "ref_vi")
	seedVoice(t, voices, "v_zh", "Lan", "ref_zh")

	longVI := strings.TrimSpace(strings.Repeat("Xin chào mọi người, hôm nay trời rất đẹp và ấm áp. ", 10))
	longZH := strings.Repeat("那天晚上，整栋楼突然停电了。", 12)

	svc.NativeLongForm = func() bool { return true }

	if _, _, err := svc.Generate(context.Background(), Request{
		Blocks: []Block{{VoiceID: "v_vi", Text: longVI}},
	}); err != nil {
		t.Fatalf("long VI generate: %v", err)
	}
	gotVI := readCalls()
	if len(gotVI) != 1 {
		t.Fatalf("native long-form VI calls = %d, want 1 unchunked call", len(gotVI))
	}
	if gotVI[0].Input != longVI {
		t.Fatalf("native long-form VI input mismatch: got len %d, want len %d", len(gotVI[0].Input), len(longVI))
	}

	resetCalls()
	if _, _, err := svc.Generate(context.Background(), Request{
		Blocks: []Block{{VoiceID: "v_zh", Text: longZH}},
	}); err != nil {
		t.Fatalf("long ZH generate: %v", err)
	}
	gotZH := readCalls()
	if len(gotZH) < 2 {
		t.Fatalf("CJK fallback calls = %d, want >= 2 Go-chunked calls", len(gotZH))
	}

	resetCalls()
	svc.NativeLongForm = func() bool { return false }
	if _, _, err := svc.Generate(context.Background(), Request{
		Blocks: []Block{{VoiceID: "v_vi", Text: longVI}},
	}); err != nil {
		t.Fatalf("legacy VI generate: %v", err)
	}
	gotLegacyVI := readCalls()
	if len(gotLegacyVI) < 2 {
		t.Fatalf("legacy <v0.2.0 VI calls = %d, want >= 2 Go-chunked calls", len(gotLegacyVI))
	}
}

func TestDialogueFourVoiceLRUOrdering(t *testing.T) {
	newHarnessWith5Voices := func(t *testing.T) (*Service, func() []speechCall, func()) {
		svc, voices, readCalls, resetCalls := newTestSynthHarness(t)
		for _, v := range []struct{ id, name, ref string }{
			{"v_a", "A", "voice_A"},
			{"v_b", "B", "voice_B"},
			{"v_c", "C", "voice_C"},
			{"v_d", "D", "voice_D"},
			{"v_e", "E", "voice_E"},
		} {
			seedVoice(t, voices, v.id, v.name, v.ref)
		}
		return svc, readCalls, resetCalls
	}

	refOrder := func(calls []speechCall) []string {
		out := make([]string, len(calls))
		for i, c := range calls {
			out[i] = c.RefText
		}
		return out
	}

	t.Run("native <= 4 distinct voices keep natural script order", func(t *testing.T) {
		svc, readCalls, resetCalls := newHarnessWith5Voices(t)
		svc.NativeLongForm = func() bool { return true }

		if _, _, err := svc.Generate(context.Background(), Request{
			Blocks: []Block{
				{VoiceID: "v_a", Text: "Turn 1"},
				{VoiceID: "v_b", Text: "Turn 2"},
				{VoiceID: "v_c", Text: "Turn 3"},
				{VoiceID: "v_a", Text: "Turn 4"},
			},
		}); err != nil {
			t.Fatal(err)
		}
		want3 := []string{"voice_A", "voice_B", "voice_C", "voice_A"}
		if got := refOrder(readCalls()); !slices.Equal(got, want3) {
			t.Fatalf("3-voice order = %v, want %v", got, want3)
		}

		resetCalls()
		if _, _, err := svc.Generate(context.Background(), Request{
			Blocks: []Block{
				{VoiceID: "v_a", Text: "T1"},
				{VoiceID: "v_b", Text: "T2"},
				{VoiceID: "v_c", Text: "T3"},
				{VoiceID: "v_d", Text: "T4"},
				{VoiceID: "v_a", Text: "T5"},
			},
		}); err != nil {
			t.Fatal(err)
		}
		want4 := []string{"voice_A", "voice_B", "voice_C", "voice_D", "voice_A"}
		if got := refOrder(readCalls()); !slices.Equal(got, want4) {
			t.Fatalf("4-voice order = %v, want %v", got, want4)
		}
	})

	t.Run("native > 4 distinct voices group by voice", func(t *testing.T) {
		svc, readCalls, _ := newHarnessWith5Voices(t)
		svc.NativeLongForm = func() bool { return true }

		if _, _, err := svc.Generate(context.Background(), Request{
			Blocks: []Block{
				{VoiceID: "v_a", Text: "T1"},
				{VoiceID: "v_b", Text: "T2"},
				{VoiceID: "v_c", Text: "T3"},
				{VoiceID: "v_d", Text: "T4"},
				{VoiceID: "v_e", Text: "T5"},
				{VoiceID: "v_a", Text: "T6"},
			},
		}); err != nil {
			t.Fatal(err)
		}
		want := []string{"voice_A", "voice_A", "voice_B", "voice_C", "voice_D", "voice_E"}
		if got := refOrder(readCalls()); !slices.Equal(got, want) {
			t.Fatalf("5-voice order = %v, want %v", got, want)
		}
	})

	t.Run("legacy engine groups <= 4 voices by voice", func(t *testing.T) {
		svc, readCalls, _ := newHarnessWith5Voices(t)
		svc.NativeLongForm = func() bool { return false }

		if _, _, err := svc.Generate(context.Background(), Request{
			Blocks: []Block{
				{VoiceID: "v_a", Text: "T1"},
				{VoiceID: "v_b", Text: "T2"},
				{VoiceID: "v_a", Text: "T3"},
			},
		}); err != nil {
			t.Fatal(err)
		}
		want := []string{"voice_A", "voice_A", "voice_B"}
		if got := refOrder(readCalls()); !slices.Equal(got, want) {
			t.Fatalf("legacy order = %v, want %v", got, want)
		}
	})
}
