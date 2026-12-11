package service

import (
	"os"
	"strings"

	"github.com/Mizune/mosaic/internal/claudeio"
	"github.com/Mizune/mosaic/internal/config"
	"github.com/Mizune/mosaic/internal/store"
)

// LaunchCommandForTool returns the shell command mosaic should run
// in the initial tmux pane so the requested agent starts
// automatically. Returning an empty string means "do not run
// anything" — tmux then spawns the user's login shell and the user
// can launch the agent by hand.
//
// The mapping is deliberately minimal: mosaic assumes the agent's
// CLI is already on $PATH. Users who want a custom invocation
// (e.g. `claude --dangerously-skip-permissions --resume`) can
// override it via `mosaic new --cmd "..."` or by setting
// [config.MosaicSection.ToolCommand] overrides in a future polish
// pass.
func LaunchCommandForTool(tool store.SessionTool) string {
	switch tool {
	case store.ToolClaude:
		return "claude"
	case store.ToolCodex:
		return "codex"
	case store.ToolGemini:
		return "gemini"
	case store.ToolAgy:
		return "agy"
	case store.ToolShell, "":
		return ""
	default:
		// Unknown tools fall back to running the tool name as the
		// command, so a user who adds `tool = "aider"` to their
		// config still gets a reasonable default.
		return string(tool)
	}
}

// LaunchCommandForSession returns the launch command for the tool,
// specialised for a specific worktree. When the tool is Claude
// Code AND the worktree already has at least one historical
// transcript under ~/.claude/projects/<sanitized>/, the command
// adds `--continue` so the agent resumes the most recent session
// instead of spawning a fresh one.
//
// This is the right behaviour for mosaic sessions that were
// killed and re-attached to, because the user's expectation
// is "pick up where I left off", not "start over".
//
// For tools other than Claude Code — or when there is no
// existing transcript for this worktree — the call is identical
// to [LaunchCommandForTool].
//
// User-supplied flags from config.toml's [mosaic.tools.<name>]
// table are appended after the standard ones; mosaic never
// silently activates --dangerously-skip-permissions, so the
// user must opt in via that table.
// LaunchCommandForSession builds the tool's launch command line.
//
// The `respawn` parameter distinguishes the two call sites:
//
//   - respawn=false (Create path): a brand-new mosaic session.
//     `--continue` is ONLY added when the user opted in via
//     config `auto_continue = true`. Default is a fresh start.
//   - respawn=true  (AttachCommand path): re-attaching to a
//     session whose tmux pane died. `--continue` is ALWAYS
//     added (when a transcript exists) because the user's
//     intent is "pick up where I left off".
func LaunchCommandForSession(tool store.SessionTool, worktreePath string, flags config.ToolLaunchFlags, respawn bool) string {
	argv := LaunchArgvForSession(tool, worktreePath, flags, respawn)
	return strings.Join(argv, " ")
}

// LaunchArgvForSession is the argv equivalent of
// [LaunchCommandForSession]. Call this (instead of the string
// variant) when the resulting argv is going to be wrapped by
// another command — e.g. `docker run … claude --continue`. Emitting
// a pre-split argv avoids a needless shell re-parse that would
// mangle binds and quoted args later in the pipeline.
//
// Returns an empty slice for the shell tool, matching the string
// variant's empty-string contract.
func LaunchArgvForSession(tool store.SessionTool, worktreePath string, flags config.ToolLaunchFlags, respawn bool) []string {
	base := LaunchCommandForTool(tool)
	if base == "" {
		return nil
	}

	parts := []string{base}
	if tool == store.ToolClaude && worktreePath != "" && worktreeHasClaudeTranscript(worktreePath) {
		// Respawn always continues; Create only if configured.
		if respawn || flags.AutoContinue {
			parts = append(parts, "--continue")
		}
	}
	if tool == store.ToolCodex && (respawn || flags.AutoContinue) {
		parts = append(parts, "resume", "--last")
	}
	if tool == store.ToolAgy && (respawn || flags.AutoContinue) {
		// agy scopes `--continue` to conversations started in the
		// current directory, so no transcript probe is needed.
		parts = append(parts, "--continue")
	}
	parts = append(parts, claudeFlagArgs(tool, flags)...)
	parts = append(parts, codexFlagArgs(tool, flags)...)
	parts = append(parts, agyFlagArgs(tool, flags)...)
	if len(flags.ExtraArgs) > 0 {
		parts = append(parts, flags.ExtraArgs...)
	}
	return parts
}

// LaunchArgvForCodexResume builds a Codex resume command for an
// already-bound Codex session. Empty sessionID falls back to --last.
func LaunchArgvForCodexResume(sessionID string, flags config.ToolLaunchFlags) []string {
	parts := []string{"codex", "resume"}
	parts = append(parts, codexFlagArgs(store.ToolCodex, flags)...)
	if sessionID != "" {
		parts = append(parts, sessionID)
	} else {
		parts = append(parts, "--last")
	}
	if len(flags.ExtraArgs) > 0 {
		parts = append(parts, flags.ExtraArgs...)
	}
	return parts
}

// claudeFlagArgs maps the typed config knobs to actual Claude
// Code CLI flags. Other tools currently expose no flag mapping
// — their entries in [mosaic.tools] still flow through
// ExtraArgs but the typed booleans are Claude-specific.
func claudeFlagArgs(tool store.SessionTool, flags config.ToolLaunchFlags) []string {
	if tool != store.ToolClaude {
		return nil
	}
	var out []string
	if flags.BypassPermissions {
		out = append(out, "--dangerously-skip-permissions")
	}
	if flags.AutoMode {
		// Claude Code's autonomous flag (`--auto`) keeps the
		// agent running without pausing for the user between
		// turns. The exact flag name varies between releases;
		// users on older Claude builds can swap to the right
		// one via ExtraArgs.
		out = append(out, "--auto")
	}
	return out
}

func codexFlagArgs(tool store.SessionTool, flags config.ToolLaunchFlags) []string {
	if tool != store.ToolCodex {
		return nil
	}
	var out []string
	if flags.Model != "" {
		out = append(out, "--model", flags.Model)
	}
	if flags.Profile != "" {
		out = append(out, "--profile", flags.Profile)
	}
	if flags.ProfileV2 != "" {
		out = append(out, "--profile-v2", flags.ProfileV2)
	}
	if flags.Sandbox != "" {
		out = append(out, "--sandbox", flags.Sandbox)
	}
	if flags.ApprovalPolicy != "" {
		out = append(out, "--ask-for-approval", flags.ApprovalPolicy)
	}
	if flags.OSS {
		out = append(out, "--oss")
	}
	if flags.LocalProvider != "" {
		out = append(out, "--local-provider", flags.LocalProvider)
	}
	if flags.WebSearch {
		out = append(out, "--search")
	}
	if flags.NoAltScreen {
		out = append(out, "--no-alt-screen")
	}
	if flags.BypassCodexSandbox {
		out = append(out, "--dangerously-bypass-approvals-and-sandbox")
	}
	return out
}

// agyFlagArgs maps the typed config knobs that the Antigravity CLI
// documents (https://antigravity.google/docs/cli/reference).
func agyFlagArgs(tool store.SessionTool, flags config.ToolLaunchFlags) []string {
	if tool != store.ToolAgy {
		return nil
	}
	var out []string
	if flags.BypassPermissions {
		out = append(out, "--dangerously-skip-permissions")
	}
	if flags.Model != "" {
		out = append(out, "--model", flags.Model)
	}
	return out
}

func mergeLaunchFlags(base, override config.ToolLaunchFlags) config.ToolLaunchFlags {
	out := base
	if override.BypassPermissions {
		out.BypassPermissions = true
	}
	if override.AutoMode {
		out.AutoMode = true
	}
	if override.AutoContinue {
		out.AutoContinue = true
	}
	if len(override.ExtraArgs) > 0 {
		out.ExtraArgs = append(append([]string(nil), out.ExtraArgs...), override.ExtraArgs...)
	}
	if override.Model != "" {
		out.Model = override.Model
	}
	if override.Profile != "" {
		out.Profile = override.Profile
	}
	if override.ProfileV2 != "" {
		out.ProfileV2 = override.ProfileV2
	}
	if override.Sandbox != "" {
		out.Sandbox = override.Sandbox
	}
	if override.ApprovalPolicy != "" {
		out.ApprovalPolicy = override.ApprovalPolicy
	}
	if override.LocalProvider != "" {
		out.LocalProvider = override.LocalProvider
	}
	if override.WebSearch {
		out.WebSearch = true
	}
	if override.OSS {
		out.OSS = true
	}
	if override.NoAltScreen {
		out.NoAltScreen = true
	}
	if override.BypassCodexSandbox {
		out.BypassCodexSandbox = true
	}
	return out
}

// worktreeHasClaudeTranscript reports whether the Claude Code
// projects directory for this worktree contains at least one
// .jsonl file. We do not parse the files — the presence of any
// transcript is enough to assume `claude --continue` will find
// something to resume.
func worktreeHasClaudeTranscript(worktreePath string) bool {
	dir := claudeio.ProjectDir("", worktreePath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".jsonl") {
			return true
		}
	}
	return false
}
