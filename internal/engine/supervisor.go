package engine

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

// State of the managed engine.
type State string

const (
	StateStopped  State = "stopped"
	StateStarting State = "starting"
	StateReady    State = "ready"
	StateError    State = "error"
	StateExternal State = "external" // ORBIQ_URL: someone else runs the engine
)

// LaunchSpec describes how to run orbiq-server.
type LaunchSpec struct {
	Binary     string
	ModelDir   string
	Quant      string
	Port       int
	CUDADevice int
	VRAMBudget int
}

// Status is a snapshot for the UI and MCP check_status.
type Status struct {
	State     State     `json:"state"`
	URL       string    `json:"url"`
	Error     string    `json:"error,omitempty"`
	StartedAt time.Time `json:"started_at,omitzero"`
	ReadyAt   time.Time `json:"ready_at,omitzero"`
	Health    *Health   `json:"health,omitempty"`
	PID       int       `json:"pid,omitempty"`
}

// Supervisor runs one orbiq-server child, restarts it on crash, and keeps its log tail.
type Supervisor struct {
	mu       sync.Mutex
	st       Status
	cmd      *exec.Cmd
	spec     LaunchSpec
	logs     []string
	stopping bool
	client   *Client
	onChange func(Status)
	external bool
}

const logTail = 400

func NewSupervisor(onChange func(Status)) *Supervisor {
	return &Supervisor{st: Status{State: StateStopped}, onChange: onChange}
}

// UseExternal points the supervisor at an engine it does not manage.
func (s *Supervisor) UseExternal(url string) {
	s.mu.Lock()
	s.external = true
	s.client = NewClient(url)
	s.st = Status{State: StateStarting, URL: url}
	s.mu.Unlock()
	go s.pollExternal()
}

func (s *Supervisor) pollExternal() {
	for {
		h, err := s.client.Health(context.Background())
		s.mu.Lock()
		if s.stopping {
			s.mu.Unlock()
			return
		}
		prev := s.st.State
		if err != nil {
			s.st.State, s.st.Error, s.st.Health = StateError, "engine unreachable: "+err.Error(), nil
		} else {
			s.st.State, s.st.Error, s.st.Health = StateExternal, "", h
		}
		changed := prev != s.st.State
		st := s.st
		s.mu.Unlock()
		if changed {
			s.emit(st)
		}
		time.Sleep(5 * time.Second)
	}
}

func (s *Supervisor) Client() *Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.client
}

func (s *Supervisor) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.st
}

// Ready reports whether synthesis requests can be sent.
func (s *Supervisor) Ready() bool {
	st := s.Status().State
	return st == StateReady || st == StateExternal
}

func (s *Supervisor) Logs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.logs...)
}

func (s *Supervisor) emit(st Status) {
	if s.onChange != nil {
		s.onChange(st)
	}
}

func (s *Supervisor) set(fn func(*Status)) {
	s.mu.Lock()
	fn(&s.st)
	st := s.st
	s.mu.Unlock()
	s.emit(st)
}

func (s *Supervisor) appendLog(line string) {
	s.mu.Lock()
	s.logs = append(s.logs, line)
	if len(s.logs) > logTail {
		s.logs = s.logs[len(s.logs)-logTail:]
	}
	s.mu.Unlock()
}

// Start launches the engine (no-op if it is already starting or ready).
func (s *Supervisor) Start(spec LaunchSpec) error {
	s.mu.Lock()
	if s.external {
		s.mu.Unlock()
		return errors.New("engine is external (ORBIQ_URL); start it where it runs")
	}
	if s.st.State == StateStarting || s.st.State == StateReady {
		s.mu.Unlock()
		return nil
	}
	s.spec = spec
	s.stopping = false
	s.client = NewClient("http://127.0.0.1:" + strconv.Itoa(spec.Port))
	s.mu.Unlock()

	if _, err := os.Stat(spec.Binary); err != nil {
		return fmt.Errorf("engine binary not found: %s", spec.Binary)
	}
	// A previous daemon may have left an engine running on our port: adopt it.
	if h, err := s.client.Health(context.Background()); err == nil {
		s.set(func(st *Status) {
			*st = Status{State: StateReady, URL: s.client.Base, Health: h, StartedAt: time.Now(), ReadyAt: time.Now()}
		})
		s.appendLog("adopted engine already listening on " + s.client.Base)
		return nil
	}
	go s.run(0)
	return nil
}

func (s *Supervisor) run(attempt int) {
	s.mu.Lock()
	spec := s.spec
	s.mu.Unlock()
	args := []string{"--model", spec.ModelDir, "--quant", spec.Quant, "--host", "127.0.0.1", "--port", strconv.Itoa(spec.Port)}
	if spec.CUDADevice > 0 {
		args = append(args, "--cuda-device", strconv.Itoa(spec.CUDADevice))
	}
	if spec.VRAMBudget > 0 {
		args = append(args, "--vram-budget-mb", strconv.Itoa(spec.VRAMBudget))
	}
	cmd := exec.Command(spec.Binary, args...)
	hideWindow(cmd)
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			s.appendLog(sc.Text())
		}
	}()
	s.set(func(st *Status) {
		*st = Status{State: StateStarting, URL: s.client.Base, StartedAt: time.Now()}
	})
	s.appendLog(fmt.Sprintf("$ %s %v", spec.Binary, args))
	if err := cmd.Start(); err != nil {
		pw.Close()
		s.set(func(st *Status) { st.State, st.Error = StateError, err.Error() })
		return
	}
	s.mu.Lock()
	s.cmd = cmd
	s.st.PID = cmd.Process.Pid
	s.mu.Unlock()

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait(); pw.Close() }()

	// Wait for /health; loading ~12 GB from disk can take minutes on a cold cache.
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	deadline := time.Now().Add(15 * time.Minute)
	for ready := false; !ready; {
		select {
		case err := <-exited:
			s.handleExit(err, attempt, false)
			return
		case <-tick.C:
			if h, err := s.client.Health(context.Background()); err == nil {
				s.set(func(st *Status) { st.State, st.Health, st.ReadyAt, st.Error = StateReady, h, time.Now(), "" })
				ready = true
			} else if time.Now().After(deadline) {
				_ = cmd.Process.Kill()
			}
		}
	}
	// Refresh health (VRAM) periodically while running.
	for {
		select {
		case err := <-exited:
			s.handleExit(err, attempt, true)
			return
		case <-time.After(10 * time.Second):
			if h, err := s.client.Health(context.Background()); err == nil {
				s.mu.Lock()
				s.st.Health = h
				s.mu.Unlock()
			}
		}
	}
}

func (s *Supervisor) handleExit(err error, attempt int, wasReady bool) {
	s.mu.Lock()
	stopping := s.stopping
	s.cmd = nil
	s.mu.Unlock()
	if stopping {
		s.set(func(st *Status) { *st = Status{State: StateStopped} })
		return
	}
	msg := "engine exited"
	if err != nil {
		msg += ": " + err.Error()
	}
	if tail := s.Logs(); len(tail) > 0 {
		msg += " — " + tail[len(tail)-1]
	}
	s.appendLog(msg)
	// Crash after a healthy run: restart (up to 3 times in a row).
	if wasReady && attempt < 3 {
		time.Sleep(3 * time.Second)
		go s.run(attempt + 1)
		return
	}
	s.set(func(st *Status) { st.State, st.Error, st.PID = StateError, msg, 0 })
}

// Stop terminates the managed engine.
func (s *Supervisor) Stop() {
	s.mu.Lock()
	s.stopping = true
	cmd := s.cmd
	s.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	} else {
		s.set(func(st *Status) {
			if st.State != StateExternal {
				*st = Status{State: StateStopped}
			}
		})
	}
}
