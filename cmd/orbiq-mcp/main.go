// Command orbiq-mcp: local text-to-speech (orbiq-engine models) as an MCP server, MCP App and web playground.
//
//	orbiq-mcp            MCP over stdio (for Claude Desktop, Cursor, ...); starts the daemon if needed
//	orbiq-mcp serve      run the daemon: playground UI, REST API, MCP over HTTP at /mcp
//	orbiq-mcp setup      download engine + model + sample voices
//	orbiq-mcp status     print daemon status
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/OrbiqLabs/orbiq-mcp/internal/api"
	"github.com/OrbiqLabs/orbiq-mcp/internal/app"
	"github.com/OrbiqLabs/orbiq-mcp/internal/config"
	"github.com/OrbiqLabs/orbiq-mcp/internal/mcpserver"
	"github.com/OrbiqLabs/orbiq-mcp/internal/webui"
)

func main() {
	cmd := "stdio"
	args := os.Args[1:]
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "stdio":
		err = runStdio()
	case "serve":
		err = runServe(args)
	case "setup":
		err = runSetup()
	case "status":
		err = runStatus()
	case "version", "--version":
		fmt.Println("orbiq-mcp", app.Version)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		err = fmt.Errorf("unknown command %q\n\n%s", cmd, usage)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "orbiq-mcp:", err)
		os.Exit(1)
	}
}

const usage = `Usage:
  orbiq-mcp                 MCP server over stdio (starts the background daemon if needed)
  orbiq-mcp serve [--open]  daemon: playground UI + REST API + MCP over HTTP (/mcp)
  orbiq-mcp setup           download engine, model and sample voices, then exit
  orbiq-mcp status          print daemon status as JSON
  orbiq-mcp version

Environment:
  ORBIQ_HOME             data directory (default ~/.orbiq)
  ORBIQ_LISTEN           daemon address (default 127.0.0.1:7788)
  ORBIQ_URL              use an existing orbiq-server instead of a managed one
  ORBIQ_MODEL            model id from the catalog (default drama-3)
  ORBIQ_QUANT            model quant (default: the model's own)
  ORBIQ_MODEL_DIR        existing model bundle directory
  ORBIQ_ENGINE_DIR       existing engine directory (contains bin/orbiq-server)
  ORBIQ_MCP_BASE_PATH    where generated files are saved (default ~/Desktop)
  ORBIQ_MCP_OUTPUT_MODE  files | resources | both (default files)
`

// ---------------------------------------------------------------- serve

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	open := fs.Bool("open", false, "open the playground in the browser")
	background := fs.Bool("background", false, "log to <data>/daemon.log (used when auto-started)")
	_ = fs.Parse(args)

	a, err := app.New()
	if err != nil {
		return err
	}
	if *background {
		f, err := os.OpenFile(filepath.Join(a.Cfg.DataDir(), "daemon.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err == nil {
			slog.SetDefault(slog.New(slog.NewTextHandler(f, nil)))
			defer f.Close()
		}
	}
	listen := a.Cfg.Get().Listen
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return fmt.Errorf("listen %s: %w (is another orbiq-mcp daemon running?)", listen, err)
	}

	apiSrv := &api.Server{A: a}
	mux := http.NewServeMux()
	apiSrv.Routes(mux)
	mcpSrv := mcpserver.New(&mcpserver.LocalBackend{A: a, API: apiSrv}, mcpserver.Options{PlayerHTML: webui.PlayerHTML()})
	mux.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return mcpSrv }, nil))
	mux.Handle("/", webui.Handler())

	srv := &http.Server{Handler: api.LocalOnly(mux), ReadHeaderTimeout: 10 * time.Second}
	a.Boot()
	url := "http://" + ln.Addr().String()
	slog.Info("orbiq-mcp daemon", "url", url, "data", a.Cfg.DataDir())
	if !*background {
		fmt.Printf("orbiq-mcp %s\n  playground  %s\n  mcp (http)  %s/mcp\n  data        %s\n", app.Version, url, url, a.Cfg.DataDir())
	}
	if *open {
		go openBrowser(url)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()
	select {
	case <-ctx.Done():
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			a.Sup.Stop()
			return err
		}
	}
	slog.Info("shutting down")
	a.Sup.Stop()
	sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = srv.Shutdown(sctx)
	return nil
}

func openBrowser(url string) {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		c = exec.Command("open", url)
	default:
		c = exec.Command("xdg-open", url)
	}
	_ = c.Start()
}

// ---------------------------------------------------------------- stdio

func daemonURL() (string, *config.Store, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", nil, err
	}
	return "http://" + cfg.Get().Listen, cfg, nil
}

// ensureDaemon starts `orbiq-mcp serve --background` detached so the model stays warm across chats.
func ensureDaemon(base string) error {
	if mcpserver.Ping(base) {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	c := exec.Command(exe, "serve", "--background")
	c.Stdin, c.Stdout, c.Stderr = nil, nil, nil
	if err := startDetached(c); err != nil {
		return err
	}
	_ = c.Process.Release()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if mcpserver.Ping(base) {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("daemon did not come up at %s (see ~/.orbiq/daemon.log)", base)
}

func runStdio() error {
	// stdout belongs to the protocol; keep logs on stderr.
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	base, cfg, err := daemonURL()
	if err != nil {
		return err
	}
	if err := ensureDaemon(base); err != nil {
		slog.Warn("daemon unavailable; tools will report errors until it starts", "err", err)
	}
	c := cfg.Get()
	b := mcpserver.NewRemote(base, c.OutputDir, c.OutputMode)
	srv := mcpserver.New(b, mcpserver.Options{PlayerHTML: webui.PlayerHTML()})
	return srv.Run(context.Background(), &mcp.StdioTransport{})
}

// ---------------------------------------------------------------- setup / status

func runSetup() error {
	a, err := app.New()
	if err != nil {
		return err
	}
	ch, unsub := a.Bus.Subscribe()
	defer unsub()
	if err := a.RunSetup(); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	last := ""
	for {
		select {
		case <-ctx.Done():
			a.CancelSetup()
			a.Sup.Stop()
			return errors.New("cancelled")
		case ev := <-ch:
			switch ev.Type {
			case "setup":
				st := ev.Data.(app.SetupState)
				line := st.Phase
				if st.File != "" {
					line += " · " + st.File
				}
				if st.Total > 0 {
					line += fmt.Sprintf(" · %.1f / %.1f MB · %.1f MB/s", float64(st.Done)/1e6, float64(st.Total)/1e6, st.BytesPerS/1e6)
				}
				if line != last {
					fmt.Fprintf(os.Stderr, "\r\033[K%s", line)
					last = line
				}
				if !st.Running {
					fmt.Fprintln(os.Stderr)
					if st.Error != "" {
						a.Sup.Stop()
						return errors.New(st.Error)
					}
				}
			case "engine":
				st := ev.Data.(engineStatus)
				if st.State == "ready" {
					fmt.Fprintln(os.Stderr, "\nengine ready — run `orbiq-mcp serve --open` to use the playground")
					a.Sup.Stop()
					return nil
				}
				if st.State == "error" {
					a.Sup.Stop()
					return errors.New(st.Error)
				}
			}
		}
	}
}

func runStatus() error {
	base, _, err := daemonURL()
	if err != nil {
		return err
	}
	resp, err := http.Get(base + "/api/status")
	if err != nil {
		return fmt.Errorf("daemon not running at %s", base)
	}
	defer resp.Body.Close()
	var v any
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		return err
	}
	out, _ := json.MarshalIndent(v, "", "  ")
	_, err = io.WriteString(os.Stdout, string(out)+"\n")
	return err
}
