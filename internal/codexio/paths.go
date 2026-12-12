// Package codexio knows how to discover Codex CLI rollout JSONL files
// under ~/.codex/sessions and extract session metadata from them.
package codexio

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// SessionMeta is the stable metadata Codex writes near the beginning
// of each rollout JSONL file.
type SessionMeta struct {
	ID         string
	CWD        string
	CLIVersion string
	Path       string
	Timestamp  time.Time
	// IsSubagent is true for rollouts Codex spawns for a helper agent
	// (session_meta source is an object with a "subagent" key). They share
	// the parent's cwd but are not the conversation a user would resume.
	IsSubagent bool
}

// SessionsRoot returns ~/.codex/sessions for the supplied home
// override. Passing "" uses the current user's home directory.
func SessionsRoot(home string) string {
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = h
		}
	}
	return filepath.Join(home, ".codex", "sessions")
}

// FindLatestSession returns the newest Codex rollout whose recorded cwd
// is the worktree itself or lies inside it, and whose timestamp is not
// before earliest. Subagent rollouts and rollouts without a cwd are skipped.
func FindLatestSession(home, worktreePath string, earliest time.Time) (SessionMeta, bool) {
	root := SessionsRoot(home)
	var best SessionMeta
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := d.Name()
		if !strings.HasPrefix(name, "rollout-") || !strings.HasSuffix(name, ".jsonl") {
			return nil
		}
		meta, ok := ReadSessionMeta(path)
		if !ok || meta.ID == "" {
			return nil
		}
		if !earliest.IsZero() && meta.Timestamp.Before(earliest) {
			return nil
		}
		if meta.IsSubagent || meta.CWD == "" || !withinTree(meta.CWD, worktreePath) {
			return nil
		}
		if best.ID == "" || meta.Timestamp.After(best.Timestamp) {
			best = meta
		}
		return nil
	})
	if err != nil || best.ID == "" {
		return SessionMeta{}, false
	}
	return best, true
}

// ReadSessionMeta scans the start of a Codex rollout JSONL file for the
// session_meta row. It tolerates malformed leading lines.
func ReadSessionMeta(path string) (SessionMeta, bool) {
	f, err := os.Open(path)
	if err != nil {
		return SessionMeta{}, false
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 4096), 1024*1024)
	for scanner.Scan() {
		var row struct {
			Timestamp string `json:"timestamp"`
			Type      string `json:"type"`
			Payload   struct {
				ID         string          `json:"id"`
				CWD        string          `json:"cwd"`
				CLIVersion string          `json:"cli_version"`
				Source     json.RawMessage `json:"source"`
			} `json:"payload"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			continue
		}
		if row.Type != "session_meta" {
			continue
		}
		ts, _ := time.Parse(time.RFC3339Nano, row.Timestamp)
		return SessionMeta{
			ID:         row.Payload.ID,
			CWD:        row.Payload.CWD,
			CLIVersion: row.Payload.CLIVersion,
			IsSubagent: isSubagentSource(row.Payload.Source),
			Path:       path,
			Timestamp:  ts,
		}, true
	}
	return SessionMeta{}, false
}

// isSubagentSource reports whether a session_meta source is the object form
// {"subagent": ...}. Interactive sources are plain strings such as "vscode".
func isSubagentSource(raw json.RawMessage) bool {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return false
	}
	_, ok := obj["subagent"]
	return ok
}

// withinTree reports whether child equals root or is located inside it,
// comparing whole path elements so "/repo-other" is not inside "/repo".
// A path that cannot be resolved reliably never matches.
func withinTree(child, root string) bool {
	c, ok := normalizePath(child)
	if !ok {
		return false
	}
	r, ok := normalizePath(root)
	if !ok {
		return false
	}
	// UNC paths ("//server/share/...") live in their own namespace and never
	// match a rooted path, so "/" does not contain "//srv/share".
	if strings.HasPrefix(c, "//") != strings.HasPrefix(r, "//") {
		return false
	}
	if c == r {
		return true
	}
	if !strings.HasSuffix(r, "/") {
		r += "/"
	}
	return strings.HasPrefix(c, r)
}

// normalizePath resolves symlinks and junctions in the raw path (before any
// cleaning, so "link/.." means the link target's parent), then folds it into
// a slash-separated comparison form. ok is false when the path is empty or
// cannot be resolved reliably: a symlink that does not resolve, or an error
// other than "does not exist". A plain missing path is compared lexically.
//
// Windows-style paths (drive letter or UNC) and every path on Windows are
// lower-cased with backslashes converted; those are not resolved on other
// hosts, where they do not name local files.
func normalizePath(p string) (string, bool) {
	if p == "" {
		return "", false
	}
	winStyle := isWindowsPath(p)
	if runtime.GOOS == "windows" || !winStyle {
		resolved, err := filepath.EvalSymlinks(p)
		switch {
		case err == nil:
			p = resolved
		case errors.Is(err, fs.ErrNotExist) && !hasDotDot(p) && !hasLinkElement(p):
			// Not on disk: compare the cleaned text. A ".." element is never
			// cleaned lexically here, since it may follow a link.
		default:
			return "", false
		}
	}
	if runtime.GOOS != "windows" && !winStyle {
		return path.Clean(p), true
	}
	s := strings.ReplaceAll(p, `\`, "/")
	// Extended-length and device prefixes name the same volume as the plain
	// form: //?/C:/x is C:/x and //?/UNC/srv/share/x is //srv/share/x.
	unc := false
	switch {
	case hasPrefixFold(s, "//?/UNC/"), hasPrefixFold(s, "//./UNC/"):
		s, unc = s[len("//?/UNC/"):], true
	case hasPrefixFold(s, "//?/"), hasPrefixFold(s, "//./"):
		s = s[len("//?/"):]
	case strings.HasPrefix(s, "//"):
		s, unc = s[2:], true
	}
	s = strings.ToLower(path.Clean(s))
	if unc {
		// path.Clean would have collapsed the leading double slash.
		return "//" + s, true
	}
	return s, true
}

// hasDotDot reports whether p has a ".." path element.
func hasDotDot(p string) bool {
	for _, e := range strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }) {
		if e == ".." {
			return true
		}
	}
	return false
}

// hasLinkElement reports whether p or any of its ancestors is a symlink or
// junction, which makes a "does not exist" answer unreliable (dangling link).
func hasLinkElement(p string) bool {
	for cur := p; ; {
		if fi, err := os.Lstat(cur); err == nil && fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return false
		}
		cur = parent
	}
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

func isWindowsPath(p string) bool {
	if strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//") {
		return true
	}
	return len(p) >= 2 && p[1] == ':' &&
		(p[0] >= 'a' && p[0] <= 'z' || p[0] >= 'A' && p[0] <= 'Z')
}
