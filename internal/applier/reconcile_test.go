package applier

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func entryWithPR(id, prURL string) string {
	return "# " + id + "\n\n" +
		"**Artifact:** /repo/CLAUDE.md  \n" +
		"**Signal:** tool_error  \n" +
		"**Fix type:** add  **Confidence:** high  **Date:** 2026-06-07\n\n" +
		"## Diagnosis\n\nd\n\n**PR:** " + prURL + "\n\n<!-- outcome: open -->\n"
}

func TestReconcileUpdatesMatchingEntry(t *testing.T) {
	dir := t.TempDir()
	merged := filepath.Join(dir, "a.md")
	closed := filepath.Join(dir, "b.md")
	untouched := filepath.Join(dir, "c.md")
	if err := os.WriteFile(merged, []byte(entryWithPR("a", "https://github.com/x/y/pull/1")), 0o644); err != nil { // test fixture
		t.Fatal(err)
	}
	if err := os.WriteFile(closed, []byte(entryWithPR("b", "https://github.com/x/y/pull/2")), 0o644); err != nil { // test fixture
		t.Fatal(err)
	}
	// No matching status → stays open.
	if err := os.WriteFile(untouched, []byte(entryWithPR("c", "https://github.com/x/y/pull/3")), 0o644); err != nil { // test fixture
		t.Fatal(err)
	}

	statuses := []PRStatus{
		{URL: "https://github.com/x/y/pull/1", State: "MERGED"},
		{URL: "https://github.com/x/y/pull/2", State: "CLOSED"},
	}
	n, err := Reconcile(dir, statuses)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("expected 2 updates, got %d", n)
	}

	assertOutcome(t, merged, "merged")
	assertOutcome(t, closed, "closed")
	assertOutcome(t, untouched, "open")

	// Idempotent: a second pass changes nothing.
	if n, _ := Reconcile(dir, statuses); n != 0 {
		t.Errorf("expected idempotent reconcile, got %d updates", n)
	}
}

func assertOutcome(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path) // path is under the test temp dir
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "<!-- outcome: "+want+" -->") {
		t.Errorf("%s: expected outcome %q in:\n%s", filepath.Base(path), want, data)
	}
}

func TestEntryPRURLsDistinct(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte(entryWithPR("a", "https://github.com/noamsto/lazytmux/pull/1")), 0o644); err != nil { // test fixture
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.md"), []byte(entryWithPR("b", "https://github.com/noamsto/lazytmux/pull/2")), 0o644); err != nil { // test fixture
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "c.md"), []byte(entryWithPR("c", "https://github.com/noamsto/agent-smith/pull/9")), 0o644); err != nil { // test fixture
		t.Fatal(err)
	}
	// An entry with no PR yet must not contribute a URL.
	if err := os.WriteFile(filepath.Join(dir, "d.md"), []byte("# d\n\n<!-- outcome: open -->\n"), 0o644); err != nil { // test fixture
		t.Fatal(err)
	}
	// A duplicate URL must collapse.
	if err := os.WriteFile(filepath.Join(dir, "e.md"), []byte(entryWithPR("e", "https://github.com/noamsto/lazytmux/pull/1")), 0o644); err != nil { // test fixture
		t.Fatal(err)
	}

	urls, err := EntryPRURLs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(urls) != 3 {
		t.Fatalf("expected 3 distinct PR URLs, got %v", urls)
	}
}

func TestFetchPRStatusReadBinary(t *testing.T) {
	const prURL = "https://github.com/noamsto/app-a/pull/7"
	tests := []struct {
		name     string
		present  []string
		wantArgv []string
	}{
		{
			name:     "forged on PATH",
			present:  []string{"forged", "gh"},
			wantArgv: []string{"forged", "pr", "view", prURL, "--json", "url,state"},
		},
		{
			name:     "forged absent falls back to gh",
			present:  []string{"gh"},
			wantArgv: []string{"gh", "pr", "view", prURL, "--json", "url,state"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &recordRunner{out: []byte(`{"url":"` + prURL + `","state":"MERGED"}`)}
			status, err := FetchPRStatus(r.run, lookPathFor(tt.present...), prURL)
			if err != nil {
				t.Fatal(err)
			}
			if status.State != "MERGED" {
				t.Errorf("state = %q, want MERGED", status.State)
			}
			if len(r.calls) != 1 || !slices.Equal(r.calls[0], tt.wantArgv) {
				t.Errorf("argv = %v, want %v", r.calls, tt.wantArgv)
			}
		})
	}
}
