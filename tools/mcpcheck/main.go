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
	for _, tl := range tools.Tools {
		ui := ""
		if m, ok := tl.Meta["ui"].(map[string]any); ok {
			ui = fmt.Sprint(m)
		}
		fmt.Printf("  tool %-18s %s\n", tl.Name, ui)
	}
	res, err := s.ListResources(ctx, nil)
	must(err)
	for _, r := range res.Resources {
		fmt.Printf("  resource %s (%s)\n", r.URI, r.MIMEType)
	}
	rr, err := s.ReadResource(ctx, &mcp.ReadResourceParams{URI: "ui://orbiq/player.html"})
	must(err)
	for _, c := range rr.Contents {
		meta, _ := json.Marshal(c.Meta)
		fmt.Printf("  ui resource: %s %d bytes meta=%s\n", c.MIMEType, len(c.Text), meta)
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
