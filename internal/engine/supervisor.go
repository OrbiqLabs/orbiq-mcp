package engine

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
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
	stopCh   chan struct{}
	runDone  chan struct{}
	client   *Client
	onChange func(Status)
	external bool
	pidFile  string
}

func closeOnce(ch chan struct{}) {
	if ch == nil {
		return
	}
	select {
	case <-ch:
	default:
		close(ch)
	}
}

func isClosed(ch chan struct{}) bool {
	if ch == nil {
		return false
	}
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

type pidRecord struct {
	PID    int    `json:"pid"`
	Port   int    `json:"port"`
	Binary string `json:"binary"`
}

// SetPIDFile configures the path used to record and clean up managed orbiq-server PIDs.
func (s *Supervisor) SetPIDFile(path string) {
	s.mu.Lock()
	s.pidFile = path
	s.mu.Unlock()
}

func writePIDFile(path string, rec pidRecord) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func readPIDFile(path string) (pidRecord, bool) {
	if path == "" {
		return pidRecord{}, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return pidRecord{}, false
	}
	var rec pidRecord
	if err := json.Unmarshal(b, &rec); err != nil {
		return pidRecord{}, false
	}
	return rec, rec.PID > 0
}

func removePIDFileIfMatch(path string, pid int) {
	if path == "" {
		return
	}
	if pid > 0 {
		if rec, ok := readPIDFile(path); ok && rec.PID != pid {
			return
		}
	}
	_ = os.Remove(path)
}

func portOpen(port int) bool {
	if port <= 0 {
		return false
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 100*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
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
	client := NewClient("http://127.0.0.1:" + strconv.Itoa(spec.Port))
	pidFile := s.pidFile
	s.mu.Unlock()

	if _, err := os.Stat(spec.Binary); err != nil {
		return fmt.Errorf("engine binary not found: %s", spec.Binary)
	}
	// A previous daemon may have left an engine running on our port: adopt it.
	if h, err := client.Health(context.Background()); err == nil {
		adoptedPID := 0
		if rec, ok := readPIDFile(pidFile); ok && rec.Port == spec.Port && rec.PID > 0 && rec.PID != os.Getpid() {
			adoptedPID = rec.PID
		}
		s.mu.Lock()
		if s.st.State == StateStarting || s.st.State == StateReady {
			s.mu.Unlock()
			return nil
		}
		s.spec = spec
		s.stopping = false
		s.stopCh = nil
		s.runDone = nil
		s.client = client
		s.st = Status{State: StateReady, URL: client.Base, Health: h, StartedAt: time.Now(), ReadyAt: time.Now(), PID: adoptedPID}
		st := s.st
		s.mu.Unlock()
		s.emit(st)
		s.appendLog("adopted engine already listening on " + client.Base)
		return nil
	}

	stopCh := make(chan struct{})
	runDone := make(chan struct{})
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
	s.stopCh = stopCh
	s.runDone = runDone
	s.client = client
	s.st = Status{State: StateStarting, URL: client.Base, StartedAt: time.Now()}
	st := s.st
	s.mu.Unlock()
	s.emit(st)
	go s.run(0, stopCh, runDone)
	return nil
}

func (s *Supervisor) finishRun(runDone chan struct{}, st Status) {
	s.mu.Lock()
	s.cmd = nil
	s.st = st
	if s.runDone == runDone {
		s.runDone = nil
	}
	s.mu.Unlock()
	s.emit(st)
	close(runDone)
}

func (s *Supervisor) run(attempt int, stopCh, runDone chan struct{}) {
	if isClosed(stopCh) {
		s.finishRun(runDone, Status{State: StateStopped})
		return
	}
	s.mu.Lock()
	spec := s.spec
	pidFile := s.pidFile
	client := s.client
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
	if attempt > 0 {
		s.set(func(st *Status) {
			if !isClosed(stopCh) {
				*st = Status{State: StateStarting, URL: client.Base, StartedAt: time.Now()}
			}
		})
	}
	s.appendLog(fmt.Sprintf("$ %s %v", spec.Binary, args))
	if err := cmd.Start(); err != nil {
		pw.Close()
		if isClosed(stopCh) {
			s.finishRun(runDone, Status{State: StateStopped})
			return
		}
		s.finishRun(runDone, Status{State: StateError, Error: err.Error()})
		return
	}
	s.mu.Lock()
	s.cmd = cmd
	s.st.PID = cmd.Process.Pid
	stopped := isClosed(stopCh)
	s.mu.Unlock()
	if stopped {
		_ = cmd.Process.Kill()
	} else if err := writePIDFile(pidFile, pidRecord{PID: cmd.Process.Pid, Port: spec.Port, Binary: spec.Binary}); err != nil {
		s.appendLog("pid file warning: " + err.Error())
	}

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait(); pw.Close() }()

	// Wait for /health; loading ~12 GB from disk can take minutes on a cold cache.
	tick := time.NewTicker(100 * time.Millisecond)
	deadline := time.Now().Add(15 * time.Minute)
	for ready := false; !ready; {
		select {
		case err := <-exited:
			tick.Stop()
			s.handleExit(err, attempt, false, stopCh, runDone)
			return
		case <-tick.C:
			if h, err := client.Health(context.Background()); err == nil {
				s.mu.Lock()
				if !isClosed(stopCh) {
					s.st.State, s.st.Health, s.st.ReadyAt, s.st.Error = StateReady, h, time.Now(), ""
					st := s.st
					s.mu.Unlock()
					s.emit(st)
				} else {
					s.mu.Unlock()
				}
				ready = true
			} else if time.Now().After(deadline) {
				_ = cmd.Process.Kill()
			}
		}
	}
	tick.Stop()

	// Refresh health (VRAM) periodically while running.
	refresh := time.NewTicker(10 * time.Second)
	defer refresh.Stop()
	for {
		select {
		case err := <-exited:
			s.handleExit(err, attempt, true, stopCh, runDone)
			return
		case <-refresh.C:
			if h, err := client.Health(context.Background()); err == nil {
				s.mu.Lock()
				if !isClosed(stopCh) {
					s.st.Health = h
				}
				s.mu.Unlock()
			}
		}
	}
}

func (s *Supervisor) handleExit(err error, attempt int, wasReady bool, stopCh, runDone chan struct{}) {
	s.mu.Lock()
	pid := s.st.PID
	pidFile := s.pidFile
	stopped := isClosed(stopCh)
	if stopped {
		s.cmd = nil
		s.st = Status{State: StateStopped}
		if s.runDone == runDone {
			s.runDone = nil
		}
		st := s.st
		s.mu.Unlock()
		removePIDFileIfMatch(pidFile, pid)
		s.emit(st)
		close(runDone)
		return
	}
	s.cmd = nil
	s.mu.Unlock()
	removePIDFileIfMatch(pidFile, pid)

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
		timer := time.NewTimer(3 * time.Second)
		select {
		case <-stopCh:
			timer.Stop()
			s.finishRun(runDone, Status{State: StateStopped})
			return
		case <-timer.C:
			s.run(attempt+1, stopCh, runDone)
			return
		}
	}
	if isClosed(stopCh) {
		s.finishRun(runDone, Status{State: StateStopped})
		return
	}
	s.finishRun(runDone, Status{State: StateError, Error: msg})
}

// Stop terminates the managed engine.
func (s *Supervisor) Stop() {
	s.mu.Lock()
	s.stopping = true
	closeOnce(s.stopCh)
	cmd := s.cmd
	runDone := s.runDone
	pid := s.st.PID
	pidFile := s.pidFile
	s.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		return
	}
	if runDone != nil {
		return
	}
	if pid > 0 {
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Kill()
		}
		removePIDFileIfMatch(pidFile, pid)
	}
	s.set(func(st *Status) {
		if st.State != StateExternal {
			*st = Status{State: StateStopped}
		}
	})
}

// StopAndWait stops the managed engine and waits up to timeout for its process and port to close.
func (s *Supervisor) StopAndWait(timeout time.Duration) error {
	s.mu.Lock()
	port := s.spec.Port
	external := s.external
	runDone := s.runDone
	s.mu.Unlock()

	s.Stop()
	if external {
		return nil
	}
	deadline := time.Now().Add(timeout)
	if runDone != nil {
		rem := time.Until(deadline)
		if rem < 0 {
			rem = 0
		}
		timer := time.NewTimer(rem)
		select {
		case <-runDone:
			timer.Stop()
		case <-timer.C:
			if port > 0 && portOpen(port) {
				return fmt.Errorf("port %d is still held by an unmanaged orbiq-server; stop it first", port)
			}
			return fmt.Errorf("timed out waiting for engine on port %d to stop", port)
		}
	}
	if port <= 0 {
		return nil
	}
	for {
		if !portOpen(port) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("port %d is still held by an unmanaged orbiq-server; stop it first", port)
		}
		time.Sleep(25 * time.Millisecond)
	}
}
