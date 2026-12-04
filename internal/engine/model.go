package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
)

// Manifest mirrors manifest.sha256.json in the HF bundle.
type Manifest struct {
	DefaultQuant string `json:"default_quant"`
	Quants       map[string]struct {
		File   string `json:"file"`
		Bytes  int64  `json:"bytes"`
		SHA256 string `json:"sha256"`
	} `json:"quants"`
	Files map[string]struct {
		Bytes  int64  `json:"bytes"`
		SHA256 string `json:"sha256"`
	} `json:"files"`
}

// ModelFile is one file the engine needs from the bundle.
type ModelFile struct {
	Name   string
	Bytes  int64
	SHA256 string
}

func hfURL(repo, name string) string {
	return "https://huggingface.co/" + repo + "/resolve/main/" + name
}

func fetchManifest(ctx context.Context, repo string) (*Manifest, []byte, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, hfURL(repo, "manifest.sha256.json"), nil)
	req.Header.Set("User-Agent", "orbiq-mcp")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("model manifest: %s", resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, nil, err
	}
	var m Manifest
	return &m, raw, json.Unmarshal(raw, &m)
}

// ModelFiles lists the shared companions plus the chosen quant's .omoe, smallest first.
func (m *Manifest) ModelFiles(quant string) ([]ModelFile, error) {
	q, ok := m.Quants[quant]
	if !ok {
		return nil, fmt.Errorf("quant %s not in model manifest", quant)
	}
	var out []ModelFile
	for name, f := range m.Files {
		if filepath.Ext(name) == ".omoe" && name != q.File {
			continue
		}
		out = append(out, ModelFile{Name: name, Bytes: f.Bytes, SHA256: f.SHA256})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Bytes < out[j].Bytes })
	return out, nil
}

// ModelReady reports whether dir holds the quant's .omoe plus codec and tokenizer.
func ModelReady(dir, quant string) bool {
	for _, f := range []string{"drama-3-" + quant + ".omoe", "codec.pth", "tokenizer.json", "config.json"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			return false
		}
	}
	return true
}

// FileProgress reports per-file progress during InstallModel.
type FileProgress func(file string, index, count int, done, total int64)

// InstallModel downloads every missing file of the quant into dir.
func InstallModel(ctx context.Context, repo, quant, dir string, progress FileProgress) error {
	m, raw, err := fetchManifest(ctx, repo)
	if err != nil {
		return err
	}
	files, err := m.ModelFiles(quant)
	if err != nil {
		return err
	}
	for i, f := range files {
		cb := func(done, total int64) {
			if progress != nil {
				progress(f.Name, i, len(files), done, total)
			}
		}
		if err := download(ctx, hfURL(repo, f.Name), filepath.Join(dir, f.Name), f.Bytes, f.SHA256, cb); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	return os.WriteFile(filepath.Join(dir, "manifest.sha256.json"), raw, 0o644)
}

// DownloadSample fetches a sample file (e.g. samples/ref/en_jett.wav) from the bundle repo.
func DownloadSample(ctx context.Context, repo, name, dst string) error {
	return download(ctx, hfURL(repo, name), dst, 0, "", nil)
}
