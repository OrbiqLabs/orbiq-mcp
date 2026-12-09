package engine

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

var githubAPIBase = "https://api.github.com"

type semver struct {
	major, minor, patch int
	pre                 string
}

func parseSemver(s string) (semver, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return semver{}, false
	}
	if s[0] == 'v' || s[0] == 'V' {
		s = s[1:]
	}
	if core, _, ok := strings.Cut(s, "+"); ok {
		s = core
	}
	core, pre, hasPre := strings.Cut(s, "-")
	if hasPre && pre == "" {
		return semver{}, false
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return semver{}, false
	}
	var nums [3]int
	for i, p := range parts {
		if p == "" {
			return semver{}, false
		}
		for j := 0; j < len(p); j++ {
			if p[j] < '0' || p[j] > '9' {
				return semver{}, false
			}
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			return semver{}, false
		}
		nums[i] = n
	}
	return semver{major: nums[0], minor: nums[1], patch: nums[2], pre: pre}, true
}

// CompareSemver compares two version tags (optional "v" prefix + major.minor.patch).
// Non-semver tags compare below valid semver and equal to each other so callers can fall back to mtime.
func CompareSemver(a, b string) int {
	va, okA := parseSemver(a)
	vb, okB := parseSemver(b)
	if !okA && !okB {
		return 0
	}
	if okA != okB {
		if okA {
			return 1
		}
		return -1
	}
	if va.major != vb.major {
		return cmp.Compare(va.major, vb.major)
	}
	if va.minor != vb.minor {
		return cmp.Compare(va.minor, vb.minor)
	}
	if va.patch != vb.patch {
		return cmp.Compare(va.patch, vb.patch)
	}
	if va.pre == vb.pre {
		return 0
	}
	if va.pre == "" {
		return 1
	}
	if vb.pre == "" {
		return -1
	}
	return strings.Compare(va.pre, vb.pre)
}

// IsLegacyEngineTag reports whether tag parses as valid semver strictly below v0.2.0.
func IsLegacyEngineTag(tag string) bool {
	if _, ok := parseSemver(tag); !ok {
		return false
	}
	return CompareSemver(tag, "v0.2.0") < 0
}

type ghAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

type ghRelease struct {
	Tag        string    `json:"tag_name"`
	Draft      bool      `json:"draft"`
	Prerelease bool      `json:"prerelease"`
	Assets     []ghAsset `json:"assets"`
}

func platformSuffix() (string, error) {
	if runtime.GOARCH != "amd64" {
		return "", fmt.Errorf("no prebuilt engine for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	switch runtime.GOOS {
	case "windows":
		return "windows-x64.zip", nil
	case "linux":
		return "linux-x64.tar.gz", nil
	}
	return "", fmt.Errorf("no prebuilt engine for %s (NVIDIA CUDA on Windows or Linux only)", runtime.GOOS)
}

// LatestReleaseTag returns the tag name of the newest non-draft release for repo.
func LatestReleaseTag(ctx context.Context, repo string) (string, error) {
	rel, err := findRelease(ctx, repo, "")
	if err != nil {
		return "", err
	}
	return rel.Tag, nil
}

// findRelease returns the requested tag, or the newest non-draft release (prereleases included).
func findRelease(ctx context.Context, repo, tag string) (*ghRelease, error) {
	base := strings.TrimRight(githubAPIBase, "/")
	url := base + "/repos/" + repo + "/releases?per_page=10"
	if tag != "" {
		url = base + "/repos/" + repo + "/releases/tags/" + tag
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "orbiq-mcp")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub releases: %s", resp.Status)
	}
	if tag != "" {
		var r ghRelease
		return &r, json.NewDecoder(resp.Body).Decode(&r)
	}
	var list []ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, err
	}
	for i := range list {
		if !list[i].Draft {
			return &list[i], nil
		}
	}
	return nil, errors.New("no engine release published yet")
}

// InstallEngine downloads and unpacks the engine release into root/<tag>, returning that directory.
func InstallEngine(ctx context.Context, repo, tag, root string, progress ProgressFunc) (string, string, error) {
	suffix, err := platformSuffix()
	if err != nil {
		return "", "", err
	}
	rel, err := findRelease(ctx, repo, tag)
	if err != nil {
		return "", "", err
	}
	dir := filepath.Join(root, rel.Tag)
	if _, err := os.Stat(ServerBinary(dir)); err == nil {
		return dir, rel.Tag, nil
	}
	var pkg, sums *ghAsset
	for i := range rel.Assets {
		a := &rel.Assets[i]
		switch {
		case strings.HasSuffix(a.Name, suffix):
			pkg = a
		case a.Name == "SHA256SUMS.txt":
			sums = a
		}
	}
	if pkg == nil {
		return "", "", fmt.Errorf("release %s has no %s asset", rel.Tag, suffix)
	}
	want := ""
	if sums != nil {
		want, err = checksumFor(ctx, sums.URL, pkg.Name)
		if err != nil {
			return "", "", err
		}
	}
	archive := filepath.Join(root, pkg.Name)
	if err := download(ctx, pkg.URL, archive, pkg.Size, want, progress); err != nil {
		return "", "", err
	}
	tmp := dir + ".tmp"
	_ = os.RemoveAll(tmp)
	if strings.HasSuffix(pkg.Name, ".zip") {
		err = unzip(archive, tmp)
	} else {
		err = untar(archive, tmp)
	}
	if err != nil {
		_ = os.RemoveAll(tmp)
		return "", "", err
	}
	_ = os.RemoveAll(dir)
	if err := os.Rename(tmp, dir); err != nil {
		return "", "", err
	}
	_ = os.Remove(archive)
	return dir, rel.Tag, nil
}

func checksumFor(ctx context.Context, url, name string) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("User-Agent", "orbiq-mcp")
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", fmt.Errorf("SHA256SUMS.txt has no entry for %s", name)
}

// ServerBinary is the orbiq-server path inside an engine directory.
func ServerBinary(dir string) string {
	name := "orbiq-server"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(dir, "bin", name)
}

// safeJoin strips the archive's top-level folder and rejects path traversal.
func safeJoin(root, name string) (string, bool) {
	name = filepath.ToSlash(name)
	if i := strings.IndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	} else {
		return "", false
	}
	if name == "" {
		return "", false
	}
	p := filepath.Join(root, filepath.FromSlash(name))
	if !strings.HasPrefix(p, filepath.Clean(root)+string(os.PathSeparator)) {
		return "", false
	}
	return p, true
}

func unzip(src, dst string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		p, ok := safeJoin(dst, f.Name)
		if !ok || f.FileInfo().IsDir() {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = writeFile(p, rc, 0o755)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func untar(src, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		p, ok := safeJoin(dst, h.Name)
		if !ok {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := writeFile(p, tr, os.FileMode(h.Mode)&0o777|0o600); err != nil {
			return err
		}
	}
}

func writeFile(p string, r io.Reader, mode os.FileMode) error {
	out, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, r); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
