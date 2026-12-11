package service_test

import (
	"testing"

	"github.com/Mizune/mosaic/internal/config"
	"github.com/Mizune/mosaic/internal/service"
	"github.com/Mizune/mosaic/internal/store"
)

func TestLaunchCommandForTool(t *testing.T) {
	cases := []struct {
		in   store.SessionTool
		want string
	}{
		{store.ToolClaude, "claude"},
		{store.ToolCodex, "codex"},
		{store.ToolGemini, "gemini"},
		{store.ToolAgy, "agy"},
		{store.ToolShell, ""},
		{"", ""},
		{"aider", "aider"}, // unknown falls through to tool name
	}
	for _, c := range cases {
		if got := service.LaunchCommandForTool(c.in); got != c.want {
			t.Errorf("LaunchCommandForTool(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestLaunchCommandForSession_AppendsConfiguredFlags(t *testing.T) {
	flags := config.ToolLaunchFlags{
		BypassPermissions: true,
		AutoMode:          true,
		ExtraArgs:         []string{"--model", "opus-4"},
	}
	got := service.LaunchCommandForSession(store.ToolClaude, "", flags, false)
	want := "claude --dangerously-skip-permissions --auto --model opus-4"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLaunchCommandForSession_ClaudeFlagsDoNotAffectCodex(t *testing.T) {
	flags := config.ToolLaunchFlags{BypassPermissions: true, AutoMode: true}
	if got := service.LaunchCommandForSession(store.ToolCodex, "", flags, false); got != "codex" {
		t.Errorf("got %q, want codex (bypass/auto are claude-only)", got)
	}
}

func TestLaunchCommandForSession_CodexFlags(t *testing.T) {
	flags := config.ToolLaunchFlags{
		Model:          "gpt-5-codex",
		Sandbox:        "workspace-write",
		ApprovalPolicy: "on-request",
		WebSearch:      true,
		NoAltScreen:    true,
		ExtraArgs:      []string{"--strict-config"},
	}
	got := service.LaunchCommandForSession(store.ToolCodex, "", flags, false)
	want := "codex --model gpt-5-codex --sandbox workspace-write --ask-for-approval on-request --search --no-alt-screen --strict-config"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLaunchArgvForCodexResume_UsesBoundSessionID(t *testing.T) {
	got := service.LaunchArgvForCodexResume("sess-123", config.ToolLaunchFlags{Model: "gpt-5-codex"})
	want := []string{"codex", "resume", "--model", "gpt-5-codex", "sess-123"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestLaunchCommandForSession_ShellStaysEmpty(t *testing.T) {
	flags := config.ToolLaunchFlags{ExtraArgs: []string{"--anything"}}
	if got := service.LaunchCommandForSession(store.ToolShell, "", flags, false); got != "" {
		t.Errorf("shell launch should stay empty even with flags, got %q", got)
	}
}

func TestLaunchCommandForSession_Agy(t *testing.T) {
	cases := []struct {
		name    string
		flags   config.ToolLaunchFlags
		respawn bool
		want    string
	}{
		{"fresh", config.ToolLaunchFlags{}, false, "agy"},
		{"respawn continues", config.ToolLaunchFlags{}, true, "agy --continue"},
		{"auto continue", config.ToolLaunchFlags{AutoContinue: true}, false, "agy --continue"},
		{
			"typed flags",
			config.ToolLaunchFlags{BypassPermissions: true, Model: "gemini-3-pro", ExtraArgs: []string{"--effort", "high"}},
			false,
			"agy --dangerously-skip-permissions --model gemini-3-pro --effort high",
		},
		{"claude-only auto mode ignored", config.ToolLaunchFlags{AutoMode: true}, false, "agy"},
		{"codex-only sandbox ignored", config.ToolLaunchFlags{Sandbox: "workspace-write"}, false, "agy"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := service.LaunchCommandForSession(store.ToolAgy, "", c.flags, c.respawn); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
