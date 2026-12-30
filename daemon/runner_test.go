package daemon

import (
	"bytes"
	"log"
	"reflect"
	"strings"
	"testing"
)

func TestBuildAgentInvocationClaude(t *testing.T) {
	issue := Issue{
		Identifier: "ABC-123",
		Labels:     []string{"max"},
	}

	got, err := buildAgentInvocation("claude --dangerously-skip-permissions", issue, "do work", "session-1", "ABC-123 Ready")
	if err != nil {
		t.Fatal(err)
	}
	if got.kind != agentKindClaude {
		t.Fatalf("kind = %q, want %q", got.kind, agentKindClaude)
	}

	want := []string{
		"claude", "--dangerously-skip-permissions",
		"--output-format", "stream-json",
		"--verbose",
		"--remote-control", "ABC-123",
		"--session-id", "session-1",
		"--name", "ABC-123 Ready",
		"--effort", "max",
		"-p", "do work",
	}
	if !reflect.DeepEqual(got.parts, want) {
		t.Fatalf("parts = %#v, want %#v", got.parts, want)
	}
}

func TestBuildAgentInvocationCodexDefaults(t *testing.T) {
	got, err := buildAgentInvocation("codex", Issue{}, "do work", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if got.kind != agentKindCodex {
		t.Fatalf("kind = %q, want %q", got.kind, agentKindCodex)
	}

	want := []string{"codex", "exec", "--json", "--", "do work"}
	if !reflect.DeepEqual(got.parts, want) {
		t.Fatalf("parts = %#v, want %#v", got.parts, want)
	}
}

func TestBuildAgentInvocationCodexPreservesExecJSONAndQuotedConfig(t *testing.T) {
	command := `codex exec --json --model gpt-5 -c 'sandbox_permissions=["workspace-write"]'`
	got, err := buildAgentInvocation(command, Issue{}, "do work", "", "")
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"codex", "exec", "--json",
		"--model", "gpt-5",
		"-c", `sandbox_permissions=["workspace-write"]`,
		"--", "do work",
	}
	if !reflect.DeepEqual(got.parts, want) {
		t.Fatalf("parts = %#v, want %#v", got.parts, want)
	}
}

func TestBuildAgentInvocationCodexWithGlobalOptions(t *testing.T) {
	got, err := buildAgentInvocation("codex --profile work", Issue{}, "do work", "", "")
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"codex", "--profile", "work", "exec", "--json", "--", "do work"}
	if !reflect.DeepEqual(got.parts, want) {
		t.Fatalf("parts = %#v, want %#v", got.parts, want)
	}
}

func TestSplitCommandLineRejectsUnterminatedQuote(t *testing.T) {
	if _, err := splitCommandLine("codex exec 'unterminated"); err == nil {
		t.Fatal("expected unterminated quote error")
	}
}

func TestCodexEventTexts(t *testing.T) {
	event := map[string]any{
		"type": "item.completed",
		"item": map[string]any{
			"type": "message",
			"role": "assistant",
			"content": []any{
				map[string]any{"type": "output_text", "text": "done"},
			},
		},
	}

	got := codexEventTexts(event)
	want := []string{"done"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("texts = %#v, want %#v", got, want)
	}
}

func TestCodexEventTextsAgentMessage(t *testing.T) {
	event := map[string]any{
		"type":    "agent_message",
		"message": "done",
	}

	got := codexEventTexts(event)
	want := []string{"done"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("texts = %#v, want %#v", got, want)
	}
}

func TestCodexEventTextsSkipsUserMessages(t *testing.T) {
	event := map[string]any{
		"type": "item.completed",
		"item": map[string]any{
			"type": "message",
			"role": "user",
			"content": []any{
				map[string]any{"type": "input_text", "text": "prompt"},
			},
		},
	}

	if got := codexEventTexts(event); len(got) != 0 {
		t.Fatalf("texts = %#v, want empty", got)
	}
}

func TestCodexEventToolName(t *testing.T) {
	event := map[string]any{
		"type":       "exec_command_begin",
		"parsed_cmd": "go test ./...",
	}

	if got := codexEventToolName(event); got != "go test ./..." {
		t.Fatalf("tool = %q, want command", got)
	}
}

func TestBuildAgentInvocationAgyDefaults(t *testing.T) {
	issue := Issue{
		Identifier: "ABC-123",
		Labels:     []string{"max"},
	}

	got, err := buildAgentInvocation("agy --dangerously-skip-permissions", issue, "do work", "session-1", "ABC-123 Ready")
	if err != nil {
		t.Fatal(err)
	}
	if got.kind != agentKindAgy {
		t.Fatalf("kind = %q, want %q", got.kind, agentKindAgy)
	}

	want := []string{
		"agy", "--dangerously-skip-permissions",
		"--output-format", "stream-json",
		"--effort", "max",
		"-p", "do work",
	}
	if !reflect.DeepEqual(got.parts, want) {
		t.Fatalf("parts = %#v, want %#v", got.parts, want)
	}
}

func TestBuildAgentInvocationAgyPreservesExplicitFlags(t *testing.T) {
	issue := Issue{Labels: []string{"max"}}
	got, err := buildAgentInvocation("agy --output-format=stream-json --effort=high --model gemini-4-neon-high", issue, "do work", "", "")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"agy", "--output-format=stream-json", "--effort=high", "--model", "gemini-4-neon-high",
		"-p", "do work",
	}
	if !reflect.DeepEqual(got.parts, want) {
		t.Fatalf("parts = %#v, want %#v", got.parts, want)
	}
}

func TestAgyStreamParser(t *testing.T) {
	var logs bytes.Buffer
	origOut := log.Writer()
	origFlags := log.Flags()
	log.SetOutput(&logs)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(origOut)
		log.SetFlags(origFlags)
	})

	logger := NewCommentLogger(nil, "", "header")
	t.Cleanup(func() {
		logger.mu.Lock()
		if logger.timer != nil {
			logger.timer.Stop()
		}
		logger.mu.Unlock()
	})

	lines := []string{
		`{"event":"init","conversation_id":"c1","init":{"cwd":"/repo"}}`,
		`{"event":"step_update","step_update":{"step_index":0,"state":"DONE","step_type":"user_input"}}`,
		`{"event":"step_update","step_update":{"step_index":1,"state":"ACTIVE","step_type":"tool","tool_name":"run_command"}}`,
		`{"event":"step_update","step_update":{"step_index":1,"state":"DONE","step_type":"tool","tool_name":"run_command"}}`,
		`{"event":"step_update","step_update":{"step_index":2,"state":"ACTIVE","step_type":"agent_response","text_delta":"Hello "}}`,
		`{"event":"step_update","step_update":{"step_index":2,"state":"DONE","step_type":"agent_response","text_delta":"world!\n"}}`,
		`{"event":"result","result":{"status":"SUCCESS","response":"Hello world!\n","duration_seconds":2.5,"num_turns":1}}`,
	}

	var p agyStreamParser
	for _, line := range lines {
		p.processLine("[ABC-1]", []byte(line), logger)
	}
	p.flush("[ABC-1]", logger)

	wantLines := []string{"Hello world!\n"}
	if !reflect.DeepEqual(logger.lines, wantLines) {
		t.Fatalf("logger.lines = %#v, want %#v", logger.lines, wantLines)
	}

	gotLog := logs.String()
	for _, want := range []string{
		"[ABC-1] tool: run_command",
		"[ABC-1] text: Hello world!",
		"[ABC-1] result: SUCCESS after 1 turns (2.5s)",
	} {
		if !strings.Contains(gotLog, want) {
			t.Errorf("log missing %q:\n%s", want, gotLog)
		}
	}
	if strings.Count(gotLog, "[ABC-1] tool: run_command") != 1 {
		t.Errorf("tool logged more than once:\n%s", gotLog)
	}
}
