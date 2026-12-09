package engine

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestHelperDummyServer(t *testing.T) {
	portStr := os.Getenv("ORBIQ_TEST_HELPER_PORT")
	if portStr == "" {
		return
	}
	ln, err := net.Listen("tcp", "127.0.0.1:"+portStr)
	if err != nil {
		os.Exit(2)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","abi_version":1}`))
	})
	_ = http.Serve(ln, mux)
	os.Exit(0)
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("freePort: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestSupervisorPIDFileAndUnmanagedPortError(t *testing.T) {
	t.Run("pid file write read and adopted stop cleanup", func(t *testing.T) {
		tmp := t.TempDir()
		pidFile := filepath.Join(tmp, "engine.pid")
		dummyBin := filepath.Join(tmp, "orbiq-server")
		if err := os.WriteFile(dummyBin, []byte("bin"), 0o755); err != nil {
			t.Fatal(err)
		}

		port := freePort(t)
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperDummyServer$")
		cmd.Env = append(os.Environ(), "ORBIQ_TEST_HELPER_PORT="+strconv.Itoa(port))
		if err := cmd.Start(); err != nil {
			t.Fatalf("start helper server: %v", err)
		}
		t.Cleanup(func() {
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
				_, _ = cmd.Process.Wait()
			}
		})

		// Wait for helper /health to be reachable.
		hc := NewClient("http://127.0.0.1:" + strconv.Itoa(port))
		deadline := time.Now().Add(5 * time.Second)
		for {
			if _, err := hc.Health(t.Context()); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("helper server did not become healthy in time")
			}
			time.Sleep(25 * time.Millisecond)
		}

		if err := writePIDFile(pidFile, pidRecord{PID: cmd.Process.Pid, Port: port, Binary: dummyBin}); err != nil {
			t.Fatalf("writePIDFile: %v", err)
		}
		rec, ok := readPIDFile(pidFile)
		if !ok || rec.PID != cmd.Process.Pid || rec.Port != port || rec.Binary != dummyBin {
			t.Fatalf("readPIDFile = (%+v, %v), want PID=%d Port=%d", rec, ok, cmd.Process.Pid, port)
		}

		sup := NewSupervisor(nil)
		sup.SetPIDFile(pidFile)
		if err := sup.Start(LaunchSpec{Binary: dummyBin, Port: port}); err != nil {
			t.Fatalf("Supervisor.Start: %v", err)
		}
		if st := sup.Status(); st.State != StateReady || st.PID != cmd.Process.Pid {
			t.Fatalf("adopted status = %+v, want StateReady and PID=%d", st, cmd.Process.Pid)
		}

		if err := sup.StopAndWait(5 * time.Second); err != nil {
			t.Fatalf("StopAndWait: %v", err)
		}
		_, _ = cmd.Process.Wait()

		if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
			t.Fatalf("expected pidFile %s to be removed on Stop, stat err=%v", pidFile, err)
		}
		if st := sup.Status(); st.State != StateStopped {
			t.Fatalf("status after StopAndWait = %+v, want StateStopped", st)
		}
	})

	t.Run("unmanaged listener triggers clear error", func(t *testing.T) {
		tmp := t.TempDir()
		pidFile := filepath.Join(tmp, "engine.pid")
		dummyBin := filepath.Join(tmp, "orbiq-server")
		if err := os.WriteFile(dummyBin, []byte("bin"), 0o755); err != nil {
			t.Fatal(err)
		}

		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		port := ln.Addr().(*net.TCPAddr).Port

		mux := http.NewServeMux()
		mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"status":"ok","abi_version":1}`))
		})
		srv := &http.Server{Handler: mux}
		go func() { _ = srv.Serve(ln) }()
		defer srv.Close()

		sup := NewSupervisor(nil)
		sup.SetPIDFile(pidFile)
		if err := sup.Start(LaunchSpec{Binary: dummyBin, Port: port}); err != nil {
			t.Fatalf("Supervisor.Start: %v", err)
		}
		if st := sup.Status(); st.State != StateReady || st.PID != 0 {
			t.Fatalf("unmanaged adopted status = %+v, want StateReady and PID=0", st)
		}

		err = sup.StopAndWait(250 * time.Millisecond)
		if err == nil {
			t.Fatal("expected StopAndWait error when port is held by unmanaged listener")
		}
		if !strings.Contains(err.Error(), "unmanaged") || !strings.Contains(err.Error(), fmt.Sprintf("%d", port)) {
			t.Fatalf("unexpected error %q, want mention of unmanaged and port %d", err.Error(), port)
		}
	})
}

func buildDummyEngineBinary(t *testing.T, dir, arch string) string {
	t.Helper()
	srcDir := filepath.Join(dir, "src_"+arch)
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := fmt.Sprintf(`package main
import (
	"flag"
	"net/http"
)
func main() {
	port := flag.String("port", "0", "")
	flag.String("model", "", "")
	flag.String("quant", "", "")
	flag.String("host", "", "")
	flag.Int("cuda-device", 0, "")
	flag.Int("vram-budget-mb", 0, "")
	flag.Parse()
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`+"`"+`{"status":"ok","abi_version":1,"architecture":%q}`+"`"+`))
	})
	_ = http.ListenAndServe("127.0.0.1:"+*port, mux)
}
`, arch)
	srcFile := filepath.Join(srcDir, "main.go")
	if err := os.WriteFile(srcFile, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "orbiq-server-"+arch)
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, srcFile)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build dummy server %s: %v\n%s", arch, err, out)
	}
	return bin
}

func waitSupervisorReadyArch(t *testing.T, sup *Supervisor, wantArch string) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for {
		st := sup.Status()
		if st.State == StateReady && st.Health != nil && st.Health.Architecture == wantArch {
			return
		}
		if st.State == StateError {
			t.Fatalf("supervisor entered error state: %s", st.Error)
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for StateReady arch=%s (got %+v)", wantArch, st)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestSupervisorStartStopAndWaitImmediateRestart(t *testing.T) {
	tmp := t.TempDir()
	v1Bin := buildDummyEngineBinary(t, tmp, "v1")
	v2Bin := buildDummyEngineBinary(t, tmp, "v2")
	pidFile := filepath.Join(tmp, "engine.pid")
	port := freePort(t)

	sup := NewSupervisor(nil)
	sup.SetPIDFile(pidFile)
	t.Cleanup(func() { _ = sup.StopAndWait(3 * time.Second) })

	if err := sup.Start(LaunchSpec{Binary: v1Bin, ModelDir: "m", Quant: "q", Port: port}); err != nil {
		t.Fatalf("Start v1: %v", err)
	}
	waitSupervisorReadyArch(t, sup, "v1")

	if rec, ok := readPIDFile(pidFile); !ok || rec.Binary != v1Bin || rec.Port != port {
		t.Fatalf("pidFile after v1 start = (%+v, %v), want binary %s", rec, ok, v1Bin)
	}

	if err := sup.StopAndWait(5 * time.Second); err != nil {
		t.Fatalf("StopAndWait after v1: %v", err)
	}
	if st := sup.Status(); st.State != StateStopped {
		t.Fatalf("status immediately after StopAndWait = %+v, want StateStopped", st)
	}
	if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
		t.Fatalf("expected pidFile removed after StopAndWait, err=%v", err)
	}

	// Immediately start v2 on the same port; must not be skipped or clobbered by old handleExit.
	if err := sup.Start(LaunchSpec{Binary: v2Bin, ModelDir: "m", Quant: "q", Port: port}); err != nil {
		t.Fatalf("Start v2: %v", err)
	}
	waitSupervisorReadyArch(t, sup, "v2")

	// Rapid pre-start cancel followed by immediate restart must also launch cleanly.
	if err := sup.StopAndWait(5 * time.Second); err != nil {
		t.Fatalf("StopAndWait after v2: %v", err)
	}
	for i := 0; i < 5; i++ {
		if err := sup.Start(LaunchSpec{Binary: v1Bin, ModelDir: "m", Quant: "q", Port: port}); err != nil {
			t.Fatalf("rapid Start #%d: %v", i, err)
		}
		if err := sup.StopAndWait(5 * time.Second); err != nil {
			t.Fatalf("rapid StopAndWait #%d: %v", i, err)
		}
		if st := sup.Status(); st.State != StateStopped {
			t.Fatalf("rapid #%d status = %+v, want StateStopped", i, st)
		}
	}
	if err := sup.Start(LaunchSpec{Binary: v2Bin, ModelDir: "m", Quant: "q", Port: port}); err != nil {
		t.Fatalf("final Start v2: %v", err)
	}
	waitSupervisorReadyArch(t, sup, "v2")
}
