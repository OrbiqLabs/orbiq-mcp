// Command mcpcheck is a smoke test for orbiq-mcp over both transports.
//
//	go run ./tools/mcpcheck -http http://127.0.0.1:7788/mcp
//	go run ./tools/mcpcheck -stdio bin/orbiq-mcp.exe [-gen]
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	httpURL := flag.String("http", "", "streamable HTTP endpoint")
	stdio := flag.String("stdio", "", "path to orbiq-mcp binary (stdio transport)")
	gen := flag.Bool("gen", false, "also call text_to_dialogue and get_audio_clip")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	var t mcp.Transport
	switch {
	case *httpURL != "":
		t = &mcp.StreamableClientTransport{Endpoint: *httpURL}
	case *stdio != "":
		t = &mcp.CommandTransport{Command: exec.Command(*stdio)}
	default:
		flag.Usage()
		os.Exit(2)
	}
	c := mcp.NewClient(&mcp.Implementation{Name: "mcpcheck", Version: "0"}, nil)
	s, err := c.Connect(ctx, t, nil)
	must(err)
	defer s.Close()
	fmt.Printf("server: %s %s\n", s.InitializeResult().ServerInfo.Name, s.InitializeResult().ServerInfo.Version)

	tools, err := s.ListTools(ctx, nil)
	must(err)
	toolMeta := make(map[string]map[string]any, len(tools.Tools))
	for _, tl := range tools.Tools {
		ui := ""
		if m, ok := tl.Meta["ui"].(map[string]any); ok {
			ui = fmt.Sprint(m)
			toolMeta[tl.Name] = m
		}
		fmt.Printf("  tool %-18s %s\n", tl.Name, ui)
	}
	wantToolUI := map[string]string{
		"text_to_speech":   "ui://orbiq/player.html",
		"text_to_dialogue": "ui://orbiq/player.html",
		"open_studio":      "ui://orbiq/composer.html",
		"search_voices":    "ui://orbiq/voices.html",
		"open_voice_lab":   "ui://orbiq/clone.html",
	}
	for name, wantURI := range wantToolUI {
		m := toolMeta[name]
		if m == nil || m["resourceUri"] != wantURI {
			must(fmt.Errorf("tool %s expected resourceUri %s, got %v", name, wantURI, m))
		}
	}
	for _, name := range []string{"get_voice", "voice_clone", "list_models", "check_status", "setup_engine", "get_history", "play_audio"} {
		if m := toolMeta[name]; m != nil && m["resourceUri"] != nil {
			must(fmt.Errorf("headless tool %s must not have ui.resourceUri, got %v", name, m["resourceUri"]))
		}
	}
	for _, name := range []string{"get_audio_clip", "get_voice_sample", "create_voice"} {
		m := toolMeta[name]
		if m == nil || m["resourceUri"] != nil {
			must(fmt.Errorf("app-only tool %s must have ui metadata without resourceUri, got %v", name, m))
		}
		vis, _ := m["visibility"].([]any)
		if len(vis) != 1 || vis[0] != "app" {
			must(fmt.Errorf("app-only tool %s expected visibility [app], got %v", name, m["visibility"]))
		}
	}

	res, err := s.ListResources(ctx, nil)
	must(err)
	seenRes := make(map[string]bool, len(res.Resources))
	for _, r := range res.Resources {
		seenRes[r.URI] = true
		fmt.Printf("  resource %s (%s)\n", r.URI, r.MIMEType)
	}
	const maxWidgetBytes = 450 * 1024
	wantURIs := []string{
		"ui://orbiq/player.html",
		"ui://orbiq/composer.html",
		"ui://orbiq/voices.html",
		"ui://orbiq/clone.html",
	}
	for _, uri := range wantURIs {
		if !seenRes[uri] {
			must(fmt.Errorf("missing resource %s", uri))
		}
		rr, err := s.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
		must(err)
		if len(rr.Contents) == 0 {
			must(fmt.Errorf("empty contents for %s", uri))
		}
		for _, c := range rr.Contents {
			if c.MIMEType != "text/html;profile=mcp-app" {
				must(fmt.Errorf("resource %s unexpected MIME %q", uri, c.MIMEType))
			}
			if len(c.Text) == 0 || len(c.Text) >= maxWidgetBytes {
				must(fmt.Errorf("resource %s size %d out of bounds (1..%d)", uri, len(c.Text), maxWidgetBytes-1))
			}
			meta, _ := json.Marshal(c.Meta)
			fmt.Printf("  ui resource %s: %s %d bytes meta=%s\n", uri, c.MIMEType, len(c.Text), meta)
		}
	}

	st, err := s.CallTool(ctx, &mcp.CallToolParams{Name: "check_status"})
	must(err)
	fmt.Println("  check_status:", firstText(st))

	if !*gen {
		return
	}
	start := time.Now()
	r, err := s.CallTool(ctx, &mcp.CallToolParams{Name: "text_to_dialogue", Arguments: map[string]any{
		"inputs": []map[string]any{
			{"voice_name": "Sunny", "text": "[excited] We shipped it! The playground, the MCP server, all of it."},
			{"voice_name": "Bảo", "text": "[cười] Nhanh vậy sao? Để anh nghe thử xem nào."},
			{"voice_name": "Sunny", "text": "<whisper>Go on, press play.</whisper>"},
		},
	}})
	must(err)
	fmt.Printf("  text_to_dialogue (%s): error=%v %s\n", time.Since(start).Round(time.Millisecond), r.IsError, firstText(r))
	var gr struct {
		HistoryID string  `json:"history_id"`
		Duration  float64 `json:"duration_s"`
		Turns     []any   `json:"turns"`
	}
	b, _ := json.Marshal(r.StructuredContent)
	_ = json.Unmarshal(b, &gr)
	fmt.Printf("  structured: history=%s duration=%.2fs turns=%d\n", gr.HistoryID, gr.Duration, len(gr.Turns))
	clip, err := s.CallTool(ctx, &mcp.CallToolParams{Name: "get_audio_clip", Arguments: map[string]any{"history_id": gr.HistoryID}})
	must(err)
	var cl struct {
		MIME string `json:"mime_type"`
		Data string `json:"data"`
	}
	b, _ = json.Marshal(clip.StructuredContent)
	_ = json.Unmarshal(b, &cl)
	fmt.Printf("  get_audio_clip: %s, %d base64 chars\n", cl.MIME, len(cl.Data))
}

func firstText(r *mcp.CallToolResult) string {
	for _, c := range r.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			s := strings.ReplaceAll(t.Text, "\n", " ")
			if len(s) > 220 {
				s = s[:220] + "…"
			}
			return s
		}
	}
	return ""
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "mcpcheck:", err)
		os.Exit(1)
	}
}
