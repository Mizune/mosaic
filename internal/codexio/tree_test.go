package codexio

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWithinTree(t *testing.T) {
	cases := []struct {
		name        string
		child, root string
		want        bool
	}{
		{"same", "/repo", "/repo", true},
		{"inside", "/repo/pkg", "/repo", true},
		{"trailing slash", "/repo/pkg/", "/repo/", true},
		{"sibling name", "/repo-other", "/repo", false},
		{"parent", "/repo", "/repo/wt-1", false},
		{"empty child", "", "/repo", false},
		{"unix is case sensitive", "/Repo", "/repo", false},
		{"windows same", `D:\orca\wt`, `D:\orca\wt`, true},
		{"windows inside", `D:\orca\wt\pkg`, `D:\orca\wt`, true},
		{"windows drive letter case", `d:\Orca\WT\pkg`, `D:\orca\wt`, true},
		{"windows mixed separators", `D:/orca/wt/pkg`, `D:\orca\wt`, true},
		{"windows sibling name", `D:\orca\wt-2`, `D:\orca\wt`, false},
		{"windows parent", `D:\orca`, `D:\orca\wt`, false},
		{"windows extended-length child", `\\?\D:\orca\wt\pkg`, `D:\orca\wt`, true},
		{"windows extended-length root", `D:\orca\wt\pkg`, `\\?\d:\ORCA\wt`, true},
		{"windows extended-length sibling", `\\?\D:\orca\wt-2`, `D:\orca\wt`, false},
		{"unc inside", `\\srv\share\wt\pkg`, `\\srv\share\wt`, true},
		{"unc extended-length equals unc", `\\?\UNC\SRV\share\wt\pkg`, `\\srv\share\wt`, true},
		{"unc different server", `\\other\share\wt`, `\\srv\share\wt`, false},
		{"unc different share", `\\srv\other\wt`, `\\srv\share\wt`, false},
		{"unc is not a drive path", `\\srv\share\wt`, `/srv/share/wt`, false},
		{"extended-length other drive", `\\?\c:\orca\wt\pkg`, `D:\orca\wt`, false},
		{"extended-length drive, lower case", `\\?\d:\orca\wt\pkg`, `D:\orca\wt`, true},
		{"extended-length unc, mixed-case marker", `\\?\unc\SRV\share\wt\pkg`, `\\srv\share\wt`, true},
		{"slash unc keeps its double slash", `//srv/share/wt/pkg`, `\\srv\share\wt`, true},
		{"slash unc is not a rooted path", `//srv/share/wt`, `/srv/share/wt`, false},
		{"unc never inside a rooted path", `//srv/share/pkg`, `/`, false},
		{"rooted path never inside unc", `/srv/share/pkg`, `//srv/share`, false},
		{"windows other drive", `E:\orca\wt`, `D:\orca\wt`, false},
	}
	for _, tc := range cases {
		if tc.name == "unix is case sensitive" && runtime.GOOS == "windows" {
			continue // Windows paths are compared case-insensitively
		}
		if got := withinTree(tc.child, tc.root); got != tc.want {
			t.Errorf("%s: withinTree(%q, %q) = %v, want %v", tc.name, tc.child, tc.root, got, tc.want)
		}
	}
}

func TestWithinTreeResolvesSymlinks(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "real")
	outside := filepath.Join(base, "outside")
	for _, d := range []string{filepath.Join(real, "pkg"), outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	alias := filepath.Join(base, "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	escape := filepath.Join(real, "escape")
	if err := os.Symlink(outside, escape); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}

	cases := []struct {
		name        string
		child, root string
		want        bool
	}{
		{"worktree reached via alias", filepath.Join(real, "pkg"), alias, true},
		{"rollout cwd reached via alias", filepath.Join(alias, "pkg"), real, true},
		{"missing dir under a link is not trusted", filepath.Join(alias, "gone", "x"), real, false},
		{"link inside worktree pointing outside", filepath.Join(escape, "x"), real, false},
		{"link inside worktree pointing outside, exists", escape, real, false},
	}
	for _, tc := range cases {
		if got := withinTree(tc.child, tc.root); got != tc.want {
			t.Errorf("%s: withinTree(%q, %q) = %v, want %v", tc.name, tc.child, tc.root, got, tc.want)
		}
	}
}
