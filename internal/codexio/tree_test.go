package codexio

import (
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
