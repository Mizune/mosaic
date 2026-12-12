package codexio_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Mizune/mosaic/internal/codexio"
)

func TestReadSessionMeta(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rollout.jsonl")
	body := `{"bad":` + "\n" +
		`{"timestamp":"2026-05-22T01:02:03.000Z","type":"session_meta","payload":{"id":"sess-1","cwd":"/repo","cli_version":"0.133.0"}}` + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	meta, ok := codexio.ReadSessionMeta(path)
	if !ok {
		t.Fatal("expected metadata")
	}
	if meta.ID != "sess-1" || meta.CWD != "/repo" || meta.CLIVersion != "0.133.0" || meta.Path != path {
		t.Fatalf("unexpected meta: %+v", meta)
	}
}

func TestFindLatestSession(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".codex", "sessions", "2026", "05", "22")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, ts, cwd, id string) {
		t.Helper()
		body := `{"timestamp":"` + ts + `","type":"session_meta","payload":{"id":"` + id + `","cwd":"` + cwd + `","cli_version":"0.133.0"}}` + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("rollout-old.jsonl", "2026-05-22T01:00:00Z", "/repo", "old")
	write("rollout-new.jsonl", "2026-05-22T02:00:00Z", "/repo/pkg", "new")
	write("rollout-other.jsonl", "2026-05-22T03:00:00Z", "/other", "other")

	earliest, _ := time.Parse(time.RFC3339, "2026-05-22T00:30:00Z")
	meta, ok := codexio.FindLatestSession(home, "/repo", earliest)
	if !ok {
		t.Fatal("expected latest session")
	}
	if meta.ID != "new" {
		t.Fatalf("got %q, want new", meta.ID)
	}
}

func TestFindLatestSessionPicksTheRightRollout(t *testing.T) {
	const worktree = "/repo/wt-1"
	cases := []struct {
		name   string
		cwd    string
		source string
		want   bool
	}{
		{"worktree itself", worktree, `"vscode"`, true},
		{"inside worktree", worktree + "/pkg", `"cli"`, true},
		{"sibling name", "/repo/wt-10", `"cli"`, false},
		{"parent directory", "/repo", `"cli"`, false},
		{"empty cwd", "", `"cli"`, false},
		{"subagent", worktree, `{"subagent":{"other":"guardian"}}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := writeRollouts(t, rollout{"new", "2026-05-22T02:00:00Z", tc.cwd, tc.source})
			// An older, valid rollout shows whether the newer one was skipped.
			writeRolloutFile(t, home, "old", rollout{"old", "2026-05-22T01:00:00Z", worktree, `"cli"`})
			meta, ok := codexio.FindLatestSession(home, worktree, time.Time{})
			if !ok {
				t.Fatal("expected a session")
			}
			want := "old"
			if tc.want {
				want = "new"
			}
			if meta.ID != want {
				t.Fatalf("got %q, want %q", meta.ID, want)
			}
		})
	}
}

func TestFindLatestSessionWindowsPaths(t *testing.T) {
	home := writeRollouts(t,
		rollout{"parent", "2026-05-22T01:00:00Z", `d:\Orca\Workspaces\mosaic\jellyfish\cmd`, `"vscode"`},
		rollout{"guardian", "2026-05-22T01:00:01Z", `D:\orca\workspaces\mosaic\jellyfish`, `{"subagent":{"other":"guardian"}}`},
		rollout{"sibling", "2026-05-22T01:00:02Z", `D:\orca\workspaces\mosaic\jellyfish2`, `"vscode"`},
	)
	meta, ok := codexio.FindLatestSession(home, `D:\orca\workspaces\mosaic\jellyfish`, time.Time{})
	if !ok || meta.ID != "parent" {
		t.Fatalf("got %+v ok=%v, want parent", meta, ok)
	}
}

type rollout struct{ id, ts, cwd, source string }

func writeRollouts(t *testing.T, rs ...rollout) string {
	t.Helper()
	home := t.TempDir()
	for _, r := range rs {
		writeRolloutFile(t, home, r.id, r)
	}
	return home
}

// writeRolloutFile writes r as a rollout. cwd is JSON-escaped; source is
// written verbatim as a JSON value.
func writeRolloutFile(t *testing.T, home, name string, r rollout) {
	t.Helper()
	dir := filepath.Join(home, ".codex", "sessions", "2026", "05", "22")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"timestamp":"` + r.ts + `","type":"session_meta","payload":{"id":"` + r.id +
		`","cwd":"` + strings.ReplaceAll(r.cwd, `\`, `\\`) + `","source":` + r.source + `}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "rollout-"+name+".jsonl"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
