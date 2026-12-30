package config

import "testing"

func TestInlinePrompt(t *testing.T) {
	cases := []struct {
		name    string
		tab     Tab
		wantCmd string
		wantPro string
	}{
		{"claude", Tab{Cmd: "claude", Prompt: "create mything"}, "claude 'create mything'", ""},
		{"claude with flags", Tab{Cmd: "claude --model opus", Prompt: "go"}, "claude --model opus 'go'", ""},
		{"codex", Tab{Cmd: "codex", Prompt: "go"}, "codex 'go'", ""},
		{"opencode keeps prompt", Tab{Cmd: "opencode --auto", Prompt: "go"}, "opencode --auto", "go"},
		{"agy uses prompt-interactive", Tab{Cmd: "agy --mode auto", Prompt: "go"}, "agy --mode auto --prompt-interactive 'go'", ""},
		{"agy with quotes escaped", Tab{Cmd: "agy --model gemini-4-neon-high", Prompt: "it's fine"}, `agy --model gemini-4-neon-high --prompt-interactive 'it'\''s fine'`, ""},
		{"quotes escaped", Tab{Cmd: "claude", Prompt: "it's fine"}, `claude 'it'\''s fine'`, ""},
		{"non-agent untouched", Tab{Cmd: "nvim .", Prompt: "typed"}, "nvim .", "typed"},
		{"no prompt", Tab{Cmd: "claude"}, "claude", ""},
		{"no cmd", Tab{Prompt: "typed"}, "", "typed"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.tab.InlinePrompt()
			if got.Cmd != tc.wantCmd {
				t.Errorf("cmd: got %q, want %q", got.Cmd, tc.wantCmd)
			}
			if got.Prompt != tc.wantPro {
				t.Errorf("prompt: got %q, want %q", got.Prompt, tc.wantPro)
			}
		})
	}
}

func TestAgentKind(t *testing.T) {
	kind, args, ok := AgentKind("/usr/local/bin/claude --permission-mode auto")
	if !ok || kind != "claude" || len(args) != 2 || args[1] != "auto" {
		t.Fatalf("got %q %q %v", kind, args, ok)
	}
	if kind, _, ok := AgentKind("opencode --auto"); !ok || kind != "opencode" {
		t.Fatalf("opencode: got %q %v", kind, ok)
	}
	if kind, args, ok := AgentKind("/Users/u/.local/bin/agy --mode auto"); !ok || kind != "agy" || len(args) != 2 || args[1] != "auto" {
		t.Fatalf("agy: got %q %q %v", kind, args, ok)
	}
	if _, _, ok := AgentKind("nvim ."); ok {
		t.Fatal("nvim is not an agent")
	}
}

func TestInlineArgs(t *testing.T) {
	tab := Tab{Cmd: "claude --permission-mode auto", Prompt: "go", AgentArgs: []string{"--append-system-prompt-file", "/a dir/it's.md"}}
	got := tab.InlineArgs().InlinePrompt()
	want := `claude --permission-mode auto '--append-system-prompt-file' '/a dir/it'\''s.md' 'go'`
	if got.Cmd != want {
		t.Errorf("cmd: got %q, want %q", got.Cmd, want)
	}
	if got.AgentArgs != nil {
		t.Errorf("args left on tab: %q", got.AgentArgs)
	}
	if plain := (Tab{Cmd: "nvim"}).InlineArgs(); plain.Cmd != "nvim" {
		t.Errorf("no args: got %q", plain.Cmd)
	}
}

func TestInline(t *testing.T) {
	tab := Tab{
		Cmd: "opencode --auto", Prompt: "go",
		AgentArgs: []string{"--standalone"},
		AgentEnv:  map[string]string{"OPENCODE_CONFIG_CONTENT": `{"instructions":["/a dir/it's.md"]}`, "A": "1"},
	}
	got := tab.Inline()
	want := `env 'A=1' 'OPENCODE_CONFIG_CONTENT={"instructions":["/a dir/it'\''s.md"]}' opencode --auto '--standalone'`
	if got.Cmd != want {
		t.Errorf("cmd: got %q, want %q", got.Cmd, want)
	}
	if got.Prompt != "go" {
		t.Errorf("opencode prompt must be left to type: got %q", got.Prompt)
	}
	if got.AgentArgs != nil || got.AgentEnv != nil {
		t.Errorf("extras left on tab: %+v", got)
	}

	claude := Tab{Cmd: "claude", Prompt: "go"}.Inline()
	if claude.Cmd != "claude 'go'" || claude.Prompt != "" {
		t.Errorf("claude: got %+v", claude)
	}

	agy := Tab{
		Cmd:       "agy --mode auto",
		Prompt:    "go",
		AgentArgs: []string{"--add-dir", "/tmp/.instructions/repo-feat"},
	}.Inline()
	wantAgy := `agy --mode auto '--add-dir' '/tmp/.instructions/repo-feat' --prompt-interactive 'go'`
	if agy.Cmd != wantAgy || agy.Prompt != "" {
		t.Errorf("agy: got %+v, want cmd %q", agy, wantAgy)
	}
}
