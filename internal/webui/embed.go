// Package webui embeds the built Vue playground (dist/) and the modular MCP Apps (widget/).
// Build them with `npm run build` in web/ before `go build`; without a build the daemon
// serves a short notice instead of the UI.
package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var dist embed.FS

//go:embed all:widget
var widget embed.FS

var widgetNames = []string{"player", "composer", "voices", "clone"}

// WidgetHTML returns the built single-file MCP App bundle for name
// ("player", "composer", "voices", "clone"), or nil when not built.
func WidgetHTML(name string) []byte {
	for _, k := range widgetNames {
		if k == name {
			b, err := widget.ReadFile("widget/" + name + ".html")
			if err != nil {
				return nil
			}
			return b
		}
	}
	return nil
}

// Widgets returns the built single-file MCP App bundles keyed by widget name.
func Widgets() map[string][]byte {
	out := make(map[string][]byte, len(widgetNames))
	for _, k := range widgetNames {
		if b := WidgetHTML(k); len(b) > 0 {
			out[k] = b
		}
	}
	return out
}

// PlayerHTML is the single-file MCP App player bundle (nil when not built).
func PlayerHTML() []byte {
	return WidgetHTML("player")
}

// Handler serves the SPA: hashed assets are immutable, everything else falls back to index.html.
func Handler() http.Handler {
	sub, _ := fs.Sub(dist, "dist")
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(sub, p); err != nil {
			p = "index.html"
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		if _, err := fs.Stat(sub, "index.html"); err != nil {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte("orbiq-mcp: the web UI was not built into this binary (run `npm run build` in web/ and rebuild).\nThe API is available under /api and MCP under /mcp.\n"))
			return
		}
		if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}
