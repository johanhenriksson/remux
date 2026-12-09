package config

import (
	"path/filepath"
	"sort"
	"strings"
)

// agentKinds are the agent CLIs remux knows, and whether each accepts an
// initial prompt as a positional argument. Agents that don't (opencode reads
// its positional argument as a directory) get the prompt typed in instead, or
// through `herdr agent prompt` on herdr.
var agentKinds = map[string]struct{ positionalPrompt bool }{
	"claude":   {positionalPrompt: true},
	"codex":    {positionalPrompt: true},
	"opencode": {positionalPrompt: false},
}

// AgentKind returns the agent kind ("claude", "codex", "opencode") of a
// command line and its remaining arguments, or ok=false if the command isn't a
// known agent.
func AgentKind(cmd string) (kind string, args []string, ok bool) {
	fields := strings.Fields(cmd)
	if len(fields) == 0 {
		return "", nil, false
	}
	kind = filepath.Base(fields[0])
	if _, known := agentKinds[kind]; !known {
		return "", nil, false
	}
	return kind, fields[1:], true
}

// Inline folds the tab's agent extras into its command line, for backends
// that run the agent as a plain shell command: AgentArgs are appended
// shell-quoted, the prompt is appended when the agent accepts a positional
// prompt (see InlinePrompt), and AgentEnv is set through an env(1) prefix,
// which works the same in every shell.
func (t Tab) Inline() Tab {
	t = t.InlineArgs().InlinePrompt()
	if len(t.AgentEnv) > 0 && t.Cmd != "" {
		t.Cmd = "env " + t.EnvAssignments() + " " + t.Cmd
	}
	t.AgentEnv = nil
	return t
}

// InlineArgs appends the tab's AgentArgs to its command line, shell-quoted.
func (t Tab) InlineArgs() Tab {
	for _, arg := range t.AgentArgs {
		t.Cmd += " " + shellQuote(arg)
	}
	t.AgentArgs = nil
	return t
}

// EnvAssignments returns the tab's AgentEnv as shell-quoted 'KEY=value'
// words, sorted and space-separated, for env(1) or export.
func (t Tab) EnvAssignments() string {
	pairs := make([]string, 0, len(t.AgentEnv))
	for k, v := range t.AgentEnv {
		pairs = append(pairs, shellQuote(k+"="+v))
	}
	sort.Strings(pairs)
	return strings.Join(pairs, " ")
}

// InlinePrompt moves the tab's prompt into its command line when the command
// is a known agent that accepts a positional prompt. Returns the tab unchanged
// otherwise, leaving the prompt to be typed in.
func (t Tab) InlinePrompt() Tab {
	prompt := strings.TrimSpace(t.Prompt)
	if prompt == "" {
		return t
	}
	kind, _, ok := AgentKind(t.Cmd)
	if !ok || !agentKinds[kind].positionalPrompt {
		return t
	}
	t.Cmd += " " + shellQuote(prompt)
	t.Prompt = ""
	return t
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
