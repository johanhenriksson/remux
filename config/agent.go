package config

import (
	"path/filepath"
	"sort"
	"strings"
)

// agentSpec describes how a known agent CLI receives an initial interactive
// prompt on command-line backends (tmux). On herdr, known agents are started
// with `herdr agent start` and prompted via `herdr agent prompt`.
type agentSpec struct {
	positionalPrompt bool
	promptFlag       string // when set, passed before the prompt (e.g. "--prompt-interactive")
}

// agentKinds are the agent CLIs remux knows. Agents without positionalPrompt or
// promptFlag (opencode reads its positional argument as a directory) get the
// prompt typed in instead on tmux.
var agentKinds = map[string]agentSpec{
	"claude":   {positionalPrompt: true},
	"codex":    {positionalPrompt: true},
	"opencode": {},
	"agy":      {promptFlag: "--prompt-interactive"},
}

// AgentKind returns the agent kind ("claude", "codex", "opencode", "agy") of a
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
// is a known agent that accepts an interactive prompt on the command line
// (positionally or via a flag). Returns the tab unchanged otherwise, leaving
// the prompt to be typed in.
func (t Tab) InlinePrompt() Tab {
	prompt := strings.TrimSpace(t.Prompt)
	if prompt == "" {
		return t
	}
	kind, _, ok := AgentKind(t.Cmd)
	if !ok {
		return t
	}
	spec := agentKinds[kind]
	switch {
	case spec.promptFlag != "":
		t.Cmd += " " + spec.promptFlag + " " + shellQuote(prompt)
	case spec.positionalPrompt:
		t.Cmd += " " + shellQuote(prompt)
	default:
		return t
	}
	t.Prompt = ""
	return t
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
