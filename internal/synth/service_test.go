package synth

import (
	"encoding/json"
	"testing"

	"github.com/OrbiqLabs/orbiq-mcp/internal/events"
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
