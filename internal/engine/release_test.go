package engine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareSemverAndLegacy(t *testing.T) {
	if got := CompareSemver("v0.2.0", "v0.1.1"); got <= 0 {
		t.Fatalf("CompareSemver(v0.2.0, v0.1.1) = %d, want > 0", got)
	}
	if got := CompareSemver("v0.1.1", "v0.1.0"); got <= 0 {
		t.Fatalf("CompareSemver(v0.1.1, v0.1.0) = %d, want > 0", got)
	}
	if got := CompareSemver("v0.2.0", "v0.2.0"); got != 0 {
		t.Fatalf("CompareSemver(v0.2.0, v0.2.0) = %d, want 0", got)
	}
	if got := CompareSemver("v0.2.0", "0.2.0"); got != 0 {
		t.Fatalf("CompareSemver(v0.2.0, 0.2.0) = %d, want 0", got)
	}
	if got := CompareSemver("v0.1.0", "v0.2.0"); got >= 0 {
		t.Fatalf("CompareSemver(v0.1.0, v0.2.0) = %d, want < 0", got)
	}
	if got := CompareSemver("v0.2.0", "v0.2.0-rc1"); got <= 0 {
		t.Fatalf("CompareSemver(v0.2.0, v0.2.0-rc1) = %d, want > 0", got)
	}
	if got := CompareSemver("v0.1.0", "custom"); got <= 0 {
		t.Fatalf("CompareSemver(v0.1.0, custom) = %d, want > 0", got)
	}
	if got := CompareSemver("custom", "v0.1.0"); got >= 0 {
		t.Fatalf("CompareSemver(custom, v0.1.0) = %d, want < 0", got)
	}
	if got := CompareSemver("custom-a", "custom-b"); got != 0 {
		t.Fatalf("CompareSemver(custom-a, custom-b) = %d, want 0", got)
	}

	cases := []struct {
		tag  string
		want bool
	}{
		{"v0.1.0", true},
		{"v0.1.1", true},
		{"0.1.9", true},
		{"v0.2.0", false},
		{"v0.2.1", false},
		{"v1.0.0", false},
		{"", false},
		{"custom", false},
	}
	for _, tc := range cases {
		if got := IsLegacyEngineTag(tc.tag); got != tc.want {
			t.Errorf("IsLegacyEngineTag(%q) = %v, want %v", tc.tag, got, tc.want)
		}
	}
}

func TestLatestReleaseTag(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/OrbiqLabs/orbiq-engine/releases" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"tag_name": "v0.3.0-draft", "draft": true, "assets": []},
			{"tag_name": "v0.2.0", "draft": false, "assets": []}
		]`))
	}))
	defer srv.Close()

	orig := githubAPIBase
	githubAPIBase = srv.URL
	t.Cleanup(func() { githubAPIBase = orig })

	got, err := LatestReleaseTag(context.Background(), "OrbiqLabs/orbiq-engine")
	if err != nil {
		t.Fatalf("LatestReleaseTag: %v", err)
	}
	if got != "v0.2.0" {
		t.Fatalf("LatestReleaseTag = %q, want %q", got, "v0.2.0")
	}
}
