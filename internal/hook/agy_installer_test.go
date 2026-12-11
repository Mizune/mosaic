package hook_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Mizune/mosaic/internal/hook"
)

// readAgyHooks parses an agy hooks.json into
// hookName → eventName → flat handler list.
func readAgyHooks(t *testing.T, path string) map[string]map[string]any {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var doc map[string]map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("parse %s: %v\n%s", path, err, body)
	}
	return doc
}

func agyCommands(t *testing.T, group map[string]any, event string) []string {
	t.Helper()
	list, ok := group[event].([]any)
	if !ok {
		t.Fatalf("event %s: want a flat handler list, got %#v", event, group[event])
	}
	var out []string
	for _, h := range list {
		obj := h.(map[string]any)
		if obj["type"] != "command" {
			t.Fatalf("event %s: handler type = %v, want command", event, obj["type"])
		}
		out = append(out, obj["command"].(string))
	}
	return out
}

func TestAgyInstall_WritesNamedHookWithFlatEventLists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "hooks.json")
	inst := hook.NewAgyInstaller(path)
	if err := inst.Install(); err != nil {
		t.Fatalf("install: %v", err)
	}

	doc := readAgyHooks(t, path)
	group, ok := doc["mosaic"]
	if !ok {
		t.Fatalf("want a top-level \"mosaic\" hook, got keys %v", doc)
	}
	busy := agyCommands(t, group, "PreInvocation")
	idle := agyCommands(t, group, "Stop")
	if len(busy) != 1 || busy[0] != hook.BusyCommand(true) {
		t.Errorf("PreInvocation = %v, want busy command", busy)
	}
	if len(idle) != 1 || idle[0] != hook.BusyCommand(false) {
		t.Errorf("Stop = %v, want idle command", idle)
	}
	if ok, err := inst.IsInstalled(); err != nil || !ok {
		t.Fatalf("IsInstalled = %v, %v; want true", ok, err)
	}
}

func TestAgyInstall_IdempotentAndPreservesUserHooks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hooks.json")
	user := `{"my-linter-hook": {"PostToolUse": [{"matcher": "run_command", "hooks": [{"type": "command", "command": "./lint.sh"}]}]}}`
	if err := os.WriteFile(path, []byte(user), 0o644); err != nil {
		t.Fatal(err)
	}
	inst := hook.NewAgyInstaller(path)
	for i := 0; i < 3; i++ {
		if err := inst.Install(); err != nil {
			t.Fatalf("install %d: %v", i, err)
		}
	}

	doc := readAgyHooks(t, path)
	if _, ok := doc["my-linter-hook"]; !ok {
		t.Fatalf("user hook lost: %v", doc)
	}
	if got := agyCommands(t, doc["mosaic"], "Stop"); len(got) != 1 {
		t.Fatalf("Stop handlers after repeated install = %d, want 1", len(got))
	}
}

func TestAgyUninstall_RemovesOnlyMosaic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hooks.json")
	user := `{"session-init": {"SessionStart": [{"type": "command", "command": "./init.sh"}]}}`
	if err := os.WriteFile(path, []byte(user), 0o644); err != nil {
		t.Fatal(err)
	}
	inst := hook.NewAgyInstaller(path)
	if err := inst.Install(); err != nil {
		t.Fatalf("install: %v", err)
	}
	if err := inst.Uninstall(); err != nil {
		t.Fatalf("uninstall: %v", err)
	}

	body, _ := os.ReadFile(path)
	if strings.Contains(string(body), hook.MarkerEnvVar) {
		t.Fatalf("mosaic command left behind:\n%s", body)
	}
	if !strings.Contains(string(body), "./init.sh") {
		t.Fatalf("user hook lost:\n%s", body)
	}
	if ok, err := inst.IsInstalled(); err != nil || ok {
		t.Fatalf("IsInstalled = %v, %v; want false", ok, err)
	}
}

func TestAgyIsInstalled_MissingFile(t *testing.T) {
	inst := hook.NewAgyInstaller(filepath.Join(t.TempDir(), "nope.json"))
	if ok, err := inst.IsInstalled(); err != nil || ok {
		t.Fatalf("IsInstalled = %v, %v; want false, nil", ok, err)
	}
	if err := inst.Uninstall(); err != nil {
		t.Fatalf("uninstall on missing file: %v", err)
	}
}
