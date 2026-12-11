package hook

import (
	"errors"
	"os"
	"strings"
)

// AgyHookName is the top-level key mosaic owns in the Antigravity
// CLI's hooks.json. agy groups handlers under a user-chosen hook name
// (https://antigravity.google/docs/hooks):
//
//	{
//	  "<hookName>": {
//	    "PreInvocation": [ { "type": "command", "command": "..." } ],
//	    "Stop":          [ { "type": "command", "command": "..." } ]
//	  }
//	}
//
// PreInvocation and Stop take a flat handler list, unlike the
// matcher groups Claude Code and Codex use.
const AgyHookName = "mosaic"

// AgyHookSet is the canonical hook set for the Antigravity CLI. agy
// has no notification or permission-request event, so it only
// reports busy/idle; approval prompts are not visible through hooks.
func AgyHookSet() map[EventName]string {
	return map[EventName]string{
		EventPreInvocation: BusyCommand(true),
		EventStop:          BusyCommand(false),
	}
}

// AgyInstaller manages mosaic's entry in ~/.gemini/config/hooks.json.
type AgyInstaller struct {
	Path string
}

// NewAgyInstaller returns an AgyInstaller that targets the given path.
func NewAgyInstaller(path string) *AgyInstaller {
	return &AgyInstaller{Path: path}
}

func (a *AgyInstaller) file() *Installer { return &Installer{Path: a.Path} }

// IsInstalled reports whether the mosaic hook carries a mosaic-owned
// command. Returns false (no error) when the file does not exist.
func (a *AgyInstaller) IsInstalled() (bool, error) {
	d, err := a.file().load()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	group, ok := d.raw[AgyHookName].(map[string]any)
	if !ok {
		return false, nil
	}
	for _, val := range group {
		list, _ := val.([]any)
		for _, h := range list {
			if obj, ok := h.(map[string]any); ok {
				if c, _ := obj["command"].(string); strings.Contains(c, MarkerEnvVar) {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

// Install writes (or rewrites) the mosaic hook. Other hook names in
// the file are left untouched, so repeated installs are idempotent.
func (a *AgyInstaller) Install() error {
	f := a.file()
	d, err := f.load()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if d == nil {
		d = newDoc()
	}
	group := map[string]any{}
	for event, command := range AgyHookSet() {
		group[string(event)] = []any{map[string]any{"type": "command", "command": command}}
	}
	d.raw[AgyHookName] = group
	return f.save(d)
}

// Uninstall removes the mosaic hook and nothing else.
func (a *AgyInstaller) Uninstall() error {
	f := a.file()
	d, err := f.load()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	delete(d.raw, AgyHookName)
	return f.save(d)
}
